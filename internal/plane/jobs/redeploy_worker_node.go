package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
)

// redeployOnWorker replaces the containers of a service on its worker node.
func (w *RedeployWorker) redeployOnWorker(
	ctx context.Context, svc *models.Service, raw *manifest.ServiceManifest, resolved *manifest.ResolvedManifest,
) error {
	if err := w.sendToWorker(ctx, svc, resolved); err != nil {
		w.h.markFailed(svc, err)
		return err
	}
	w.finish(svc, raw, resolved.Scaling.Strategy)
	return nil
}

func (w *RedeployWorker) sendToWorker(
	ctx context.Context, svc *models.Service, resolved *manifest.ResolvedManifest,
) error {
	if resolved.Build != nil {
		return errors.New("images are built on the plane and cannot be sent to a worker yet")
	}
	if w.h.agentClient == nil || !w.h.agentClient.IsConnected(svc.WorkerID) {
		return fmt.Errorf("worker %s is offline", svc.WorkerID)
	}
	if resolved.Scaling.Strategy == "blue-green" {
		return deployBlueGreen(ctx, w.h, svc, resolved)
	}
	res, err := w.h.agentClient.Deploy(ctx, svc.WorkerID, manifest.ToCmdDeploy(svc, resolved, 0))
	if err != nil {
		return fmt.Errorf("worker redeploy: %w", err)
	}
	if res.AssignedPort > 0 {
		w.h.db.Model(svc).Update("assigned_port", res.AssignedPort)
	}
	return nil
}

// finish records a successful redeploy and announces it.
func (w *RedeployWorker) finish(svc *models.Service, raw *manifest.ServiceManifest, strategy string) {
	updated, _ := json.Marshal(raw)
	w.h.db.Model(svc).Updates(map[string]any{
		"status":        models.ServiceStatusRunning,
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
