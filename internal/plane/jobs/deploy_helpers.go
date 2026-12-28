package jobs

import (
	"context"
	"fmt"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// deployBlueGreen is a standalone function (not a method) so both
// RedeployWorker and future ReconcilerWorker can call it without
// coupling to a specific handler struct.
func deployBlueGreen(
	ctx context.Context, h *ServiceWorkers, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest,
) error {
	currentSlot := svc.ActiveSlotName
	newSlot := nextSlot(currentSlot)

	newName := fmt.Sprintf("%s-%s", svc.Name, newSlot)

	h.log.Info("jobs", fmt.Sprintf("blue-green: starting %q slot=%s", newName, newSlot))

	network, err := manifest.Network(ctx, h.db, rt, svc.ProjectID)
	if err != nil {
		return err
	}
	if err := manifest.Free(ctx, h.db, rt, svc, newName); err != nil {
		return err
	}
	spec := manifest.Container(svc, resolved, newName, network, rt.Type() == runtime.RuntimePodman)
	spec.Labels["tidefly.slot"] = newSlot

	if err := manifest.StartSlot(ctx, rt, spec); err != nil {
		return fmt.Errorf("start %s slot, the old one stays: %w", newSlot, err)
	}

	// Traefik finds the new slot of a worker by its port.
	if err := manifest.Reroute(ctx, h.db, rt, svc, func(c runtime.Container) bool { return c.Name == newName }); err != nil {
		_ = rt.DeleteContainer(context.WithoutCancel(ctx), newName, true)
		return fmt.Errorf("switch route to %q, the old one stays: %w", newName, err)
	}

	if svc.WorkerID == "" && resolved.Expose.Domain != "" {
		route := ingress.Route{
			ServiceName: svc.Name,
			Domain:      resolved.Expose.Domain,
			Upstream:    fmt.Sprintf("%s:%d", svc.Name, resolved.Expose.Port),
			TLS:         resolved.Expose.TLS,
			WWW:         resolved.Expose.WWW,
		}
		if err := h.ingress.UpdateRoute(ctx, route); err != nil {
			_ = rt.StopContainer(ctx, newName, runtime.StopOptions{})
			_ = rt.DeleteContainer(ctx, newName, true)
			return fmt.Errorf("switch traefik route to %q failed, rolled back: %w", newName, err)
		}
		h.log.Info("jobs", fmt.Sprintf("blue-green: traffic switched to %q", newName))
	}

	// Everything else of the service goes, also what a heal left under its plain name.
	if containers, err := rt.ListContainers(ctx, true); err == nil {
		for _, ct := range manifest.Others(containers, svc.ID.String(), newName) {
			_ = rt.StopContainer(ctx, ct.ID, runtime.StopOptions{})
			_ = rt.DeleteContainer(ctx, ct.ID, true)
			h.log.Info("jobs", fmt.Sprintf("blue-green: removed old container %q", ct.Name))
		}
	}

	h.db.Model(svc).Update("active_slot", newSlot)
	h.log.Info("jobs", fmt.Sprintf("blue-green: deploy complete — active slot is now %q", newSlot))
	return nil
}

func nextSlot(current string) string {
	if current == "green" {
		return "blue"
	}
	return "green"
}

// ── Container Stats ───────────────────────────────────────────────────────────

type containerMetrics struct {
	cpuPercent float64
	memPercent float64
}

// A read that hangs would hold up the autoscaling of all services.
func readContainerStats(ctx context.Context, rt runtime.Runtime, id string) (*containerMetrics, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	stats, err := rt.ContainerStats(ctx, id)
	if err != nil {
		return nil, err
	}
	cpu := stats.CPUPercent
	// With a limit, full load is the limit and not one core.
	limits, err := rt.GetResources(ctx, id)
	if err != nil {
		return nil, err
	}
	if limits.CPUCores > 0 {
		cpu /= limits.CPUCores
	}
	return &containerMetrics{cpuPercent: cpu, memPercent: stats.MemPercent}, nil
}
