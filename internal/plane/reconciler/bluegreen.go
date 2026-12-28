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
func (r *Reconciler) blueGreen(ctx context.Context, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest) error {
	currentSlot := svc.ActiveSlotName
	newSlot := nextSlot(currentSlot)

	newName := fmt.Sprintf("%s-%s", svc.Name, newSlot)

	r.log.Info("reconciler", fmt.Sprintf("blue-green: %q starting new slot=%s", svc.Name, newSlot))

	network, err := manifest.Network(ctx, r.db, rt, svc.ProjectID)
	if err != nil {
		return fmt.Errorf("blue-green: %w", err)
	}
	if err := manifest.Free(ctx, r.db, rt, svc, newName); err != nil {
		return fmt.Errorf("blue-green: %w", err)
	}
	spec := manifest.Container(svc, resolved, newName, network, rt.Type() == runtime.RuntimePodman)
	spec.Labels["tidefly.slot"] = newSlot

	if err := manifest.StartSlot(ctx, rt, spec); err != nil {
		return fmt.Errorf("blue-green: start %s slot, the old one stays: %w", newSlot, err)
	}

	r.log.Info("reconciler", fmt.Sprintf("blue-green: %q slot=%s healthy — switching traffic", svc.Name, newSlot))

	// Traefik finds the new slot of a worker by its port.
	if err := manifest.Reroute(ctx, r.db, rt, svc, func(c runtime.Container) bool { return c.Name == newName }); err != nil {
		_ = rt.DeleteContainer(context.WithoutCancel(ctx), newName, true)
		return fmt.Errorf("blue-green: switch route, the old slot stays: %w", err)
	}

	if svc.WorkerID == "" && resolved.Expose.Domain != "" {
		route := ingress.Route{
			ServiceName: svc.Name,
			Domain:      resolved.Expose.Domain,
			Upstream:    fmt.Sprintf("%s:%d", svc.Name, resolved.Expose.Port),
			TLS:         resolved.Expose.TLS,
			WWW:         resolved.Expose.WWW,
		}
		if err := r.ingress.UpdateRoute(ctx, route); err != nil {
			_ = rt.StopContainer(ctx, newName, runtime.StopOptions{})
			_ = rt.DeleteContainer(ctx, newName, true)
			return fmt.Errorf("blue-green: traefik route switch failed, rolled back: %w", err)
		}
	}

	// Everything else of the service goes, also what a heal left under its plain name.
	if containers, err := rt.ListContainers(ctx, true); err == nil {
		for _, ct := range manifest.Others(containers, svc.ID.String(), newName) {
			_ = rt.StopContainer(ctx, ct.ID, runtime.StopOptions{})
			_ = rt.DeleteContainer(ctx, ct.ID, true)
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
