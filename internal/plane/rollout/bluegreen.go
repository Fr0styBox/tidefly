package rollout

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// BlueGreen starts the next slot beside the serving one, moves the traffic once
// it is ready and removes the rest. Until the switch the old slot stays.
func BlueGreen(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, routes ingress.Adapter,
	svc *models.Service, resolved *manifest.ResolvedManifest,
) error {
	slot := "green"
	if svc.ActiveSlotName == slot {
		slot = "blue"
	}
	name := svc.Name + "-" + slot

	network, err := manifest.Network(ctx, db, rt, svc.ProjectID)
	if err != nil {
		return err
	}
	if err := manifest.Free(ctx, db, rt, svc, name); err != nil {
		return err
	}
	spec := manifest.Container(svc, resolved, name, network, rt.Type() == runtime.RuntimePodman)
	spec.Labels[manifest.LabelSlot] = slot
	if err := manifest.StartSlot(ctx, rt, spec); err != nil {
		return fmt.Errorf("start %s slot, the old one stays: %w", slot, err)
	}

	if svc.WorkerID == "" && resolved.Expose.Domain != "" {
		route := ingress.Route{
			ServiceName: svc.Name,
			Domain:      resolved.Expose.Domain,
			Upstream:    fmt.Sprintf("%s:%d", svc.Name, resolved.Expose.Port),
			TLS:         resolved.Expose.TLS,
			WWW:         resolved.Expose.WWW,
		}
		if err := routes.UpdateRoute(ctx, route); err != nil {
			_ = discard(context.WithoutCancel(ctx), rt, name)
			return fmt.Errorf("switch the route to %q failed, rolled back: %w", name, err)
		}
	}
	// Traefik finds the new slot of a worker by its port.
	if err := manifest.SwitchSlot(ctx, db, rt, svc, slot, name); err != nil {
		_ = rt.DeleteContainer(context.WithoutCancel(ctx), name, true)
		return fmt.Errorf("switch to %q, the old one stays: %w", name, err)
	}

	// Everything else of the service goes, also what a heal left under its plain
	// name. What cannot be removed now is stale and goes with the next round.
	if containers, err := rt.ListContainers(ctx, true); err == nil {
		for _, c := range manifest.Others(containers, svc.ID.String(), name) {
			_ = discard(ctx, rt, c.ID)
		}
	}
	return nil
}
