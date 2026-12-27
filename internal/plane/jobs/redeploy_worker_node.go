package jobs

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
)

// redeployOnWorker replaces the containers of a service on its worker node.
func (w *RedeployWorker) redeployOnWorker(
	ctx context.Context, svc *models.Service, raw *manifest.ServiceManifest, resolved *manifest.ResolvedManifest,
) error {
	if err := w.h.deployOnWorker(ctx, svc, resolved); err != nil {
		w.h.markFailed(svc, err)
		return err
	}
	w.finish(svc, raw, resolved.Scaling.Strategy)
	return nil
}

// finish records a successful redeploy and announces it.
func (w *RedeployWorker) finish(svc *models.Service, raw *manifest.ServiceManifest, strategy string) {
	updated, _ := json.Marshal(raw)
	w.h.db.Model(svc).Updates(map[string]any{
		"status":        models.ServiceStatusRunning,
		"public_url":    raw.Spec.Expose.URL(),
		"manifest_json": string(updated),
	})

	id := svc.ID.String()
	if w.h.bus != nil {
		w.h.bus.Publish(eventbus.Event{
			Type:    eventbus.EventDeployDone,
			Topic:   eventbus.TopicDeploy,
			Payload: eventbus.DeployDonePayload{DeployID: id, ServiceID: id},
		})
		w.h.bus.Publish(eventbus.Event{
			Type:    eventbus.EventServiceUpdated,
			Topic:   eventbus.TopicServices,
			Payload: eventbus.ServicePayload{ID: id, Name: svc.Name},
		})
	}
	w.h.log.Info("jobs", fmt.Sprintf("service redeploy complete: %s (strategy=%s)", svc.Name, strategy))
}
