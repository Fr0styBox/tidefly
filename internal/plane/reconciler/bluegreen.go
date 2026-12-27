package reconciler

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// blueGreen performs a zero-downtime blue-green deploy:
// 1. Start new slot container
// 2. Wait for it to be healthy
// 3. Switch Traefik traffic to new slot
// 4. Remove old slot
// On any failure after step 1, the new slot is removed and old slot remains active.
func (r *Reconciler) blueGreen(ctx context.Context, svc *models.Service, resolved *manifest.ResolvedManifest) error {
	currentSlot := svc.ActiveSlotName
	newSlot := nextSlot(currentSlot)

	newName := fmt.Sprintf("%s-%s", svc.Name, newSlot)

	r.log.Info("reconciler", fmt.Sprintf("blue-green: %q starting new slot=%s", svc.Name, newSlot))

	network, err := manifest.Network(ctx, r.db, r.rt, svc.ProjectID)
	if err != nil {
		return fmt.Errorf("blue-green: %w", err)
	}
	if err := manifest.Free(ctx, r.db, r.rt, svc, newName); err != nil {
		return fmt.Errorf("blue-green: %w", err)
	}
	spec := manifest.Container(svc, resolved, newName, network, r.rt.Type() == runtime.RuntimePodman)
	spec.Labels["tidefly.slot"] = newSlot

	if err := r.rt.CreateContainer(ctx, spec); err != nil {
		return fmt.Errorf("blue-green: create %s container: %w", newSlot, err)
	}

	if err := waitHealthy(ctx, r.rt, newName, healthTimeout); err != nil {
		_ = r.rt.StopContainer(ctx, newName, runtime.StopOptions{})
		_ = r.rt.DeleteContainer(ctx, newName, true)
		return fmt.Errorf("blue-green: new slot %q unhealthy, rolled back: %w", newName, err)
	}

	r.log.Info("reconciler", fmt.Sprintf("blue-green: %q slot=%s healthy — switching traffic", svc.Name, newSlot))

	if resolved.Expose.Domain != "" {
		route := ingress.Route{
			ServiceName: svc.Name,
			Domain:      resolved.Expose.Domain,
			Upstream:    fmt.Sprintf("%s:%d", svc.Name, resolved.Expose.Port),
			TLS:         resolved.Expose.TLS,
			WWW:         resolved.Expose.WWW,
		}
		if err := r.ingress.UpdateRoute(ctx, route); err != nil {
			_ = r.rt.StopContainer(ctx, newName, runtime.StopOptions{})
			_ = r.rt.DeleteContainer(ctx, newName, true)
			return fmt.Errorf("blue-green: traefik route switch failed, rolled back: %w", err)
		}
	}

	// Everything else of the service goes, also what a heal left under its plain name.
	if containers, err := r.rt.ListContainers(ctx, true); err == nil {
		for _, ct := range manifest.Others(containers, svc.ID.String(), newName) {
			_ = r.rt.StopContainer(ctx, ct.ID, runtime.StopOptions{})
			_ = r.rt.DeleteContainer(ctx, ct.ID, true)
			r.log.Info("reconciler", fmt.Sprintf("blue-green: removed old container %q", ct.Name))
		}
	}

	r.db.Model(svc).Update("active_slot", newSlot)
	r.log.Info("reconciler", fmt.Sprintf("blue-green: %q complete — active slot=%s", svc.Name, newSlot))
	return nil
}

func nextSlot(current string) string {
	if current == "green" {
		return "blue"
	}
	return "green"
}
