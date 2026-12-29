package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
)

// Load returns the usage that the metric of an autoscaled service stands for.
// Requests are not measured, so nothing scales by them.
func Load(metric string, cpu, memory float64) (float64, bool) {
	switch metric {
	case "cpu":
		return cpu, true
	case "memory":
		return memory, true
	}
	return 0, false
}

// Unchanged reports whether a service is still running what was read, so that a
// replica is not added beside a deploy.
func Unchanged(ctx context.Context, db *gorm.DB, svc *models.Service) (bool, error) {
	var n int64
	err := db.WithContext(ctx).Model(&models.Service{}).
		Where("id = ? AND status = ? AND manifest_json = ?", svc.ID, models.ServiceStatusRunning, svc.ManifestJSON).
		Count(&n).Error
	return n > 0, err
}

const (
	scaleUpCooldown   = 30 * time.Second
	scaleDownCooldown = 3 * time.Minute
)

type scaleEntry struct {
	lastScaleUp         time.Time
	lastScaleDown       time.Time
	belowThresholdSince time.Time
}

type scaleTracker struct {
	mu sync.Mutex
	m  map[string]scaleEntry
}

func (t *scaleTracker) get(name string) scaleEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[name]
}

func (t *scaleTracker) set(name string, e scaleEntry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.m[name] = e
}

type AutoscaleWorker struct {
	river.WorkerDefaults[AutoscaleArgs]
	h *ServiceWorkers
}

// Timeout leaves time to measure many containers, a second or two each.
func (w *AutoscaleWorker) Timeout(*river.Job[AutoscaleArgs]) time.Duration { return buildTimeout }

func (w *AutoscaleWorker) Work(ctx context.Context, _ *river.Job[AutoscaleArgs]) error {
	var services []models.Service
	if err := w.h.db.Where("manifest_service = ? AND status = ?", true, models.ServiceStatusRunning).
		Find(&services).Error; err != nil {
		return fmt.Errorf("autoscale: list manifest: %w", err)
	}
	for i := range services {
		if err := w.processAutoscale(ctx, &services[i]); err != nil {
			w.h.log.Warn("jobs", fmt.Sprintf("autoscale failed for %q: %v", services[i].Name, err))
		}
	}
	return nil
}

func (w *AutoscaleWorker) processAutoscale(ctx context.Context, svc *models.Service) error {
	if svc.ManifestJSON == "" {
		return nil
	}
	var raw manifest.ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &raw); err != nil {
		return nil
	}
	resolved, err := manifest.Resolve(&raw)
	if err != nil {
		return nil
	}
	as := resolved.Scaling.Autoscaling
	if !as.Enabled {
		return nil
	}

	now := time.Now()
	entry := w.h.scaleHistory.get(svc.Name)

	rt, err := w.h.runtimeOf(ctx, svc)
	if errors.Is(err, nodes.ErrOffline) || errors.Is(err, nodes.ErrGone) {
		return nil
	}
	if err != nil {
		return err
	}
	containers, err := rt.ListContainers(ctx, false)
	if err != nil {
		return err
	}
	var svcContainers []runtime.Container
	for _, ct := range containers {
		if ct.Labels["tidefly.service"] == svc.Name {
			svcContainers = append(svcContainers, ct)
		}
	}
	// A slot on its way in or out is not scaled.
	svcContainers, _ = manifest.Slots(svc, svcContainers)
	if len(svcContainers) == 0 {
		return nil
	}

	var totalCPU, totalMem float64
	var measured int
	for _, ct := range svcContainers {
		m, err := readContainerStats(ctx, rt, ct.ID)
		if err != nil {
			continue
		}
		totalCPU += m.cpuPercent
		totalMem += m.memPercent
		measured++
	}
	if measured == 0 {
		return nil
	}

	load, ok := Load(as.Metric, totalCPU/float64(measured), totalMem/float64(measured))
	if !ok {
		return nil
	}
	target := float64(as.Target)
	current := len(svcContainers)
	// Measuring took a while.
	if same, err := Unchanged(ctx, w.h.db, svc); err != nil || !same {
		return err
	}

	switch {
	case load >= target && current < as.Max:
		if now.Sub(entry.lastScaleUp) < scaleUpCooldown {
			return nil
		}
		if err := w.scaleUp(ctx, rt, svc, resolved, current); err != nil {
			return err
		}
		entry.lastScaleUp = now
		entry.belowThresholdSince = time.Time{}
		w.h.scaleHistory.set(svc.Name, entry)

	case load < target*0.5 && current > as.Min:
		if entry.belowThresholdSince.IsZero() {
			entry.belowThresholdSince = now
			w.h.scaleHistory.set(svc.Name, entry)
			return nil
		}
		if now.Sub(entry.belowThresholdSince) < scaleDownCooldown {
			return nil
		}
		if err := w.scaleDown(ctx, rt, svc, svcContainers, current); err != nil {
			return err
		}
		entry.lastScaleDown = now
		entry.belowThresholdSince = time.Time{}
		w.h.scaleHistory.set(svc.Name, entry)

	default:
		if !entry.belowThresholdSince.IsZero() && load >= target*0.5 {
			entry.belowThresholdSince = time.Time{}
			w.h.scaleHistory.set(svc.Name, entry)
		}
	}
	return nil
}

func (w *AutoscaleWorker) scaleUp(
	ctx context.Context, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest, current int,
) error {
	network, err := manifest.Network(ctx, w.h.db, rt, svc.ProjectID)
	if err != nil {
		return err
	}
	name, err := manifest.NextReplica(ctx, w.h.db, rt, svc)
	if err != nil {
		return err
	}
	spec := manifest.Container(svc, resolved, name, network, rt.Type() == runtime.RuntimePodman)
	w.h.log.Info("jobs", fmt.Sprintf("autoscale UP: %s %d→%d", svc.Name, current, current+1))
	if err := rt.CreateContainer(ctx, spec); err != nil {
		return err
	}
	return manifest.RefreshPorts(ctx, w.h.db, rt, svc)
}

func (w *AutoscaleWorker) scaleDown(
	ctx context.Context, rt runtime.Runtime, svc *models.Service, containers []runtime.Container, current int,
) error {
	var toRemove *runtime.Container
	for i := range containers {
		ct := &containers[i]
		if ct.Name == svc.Name {
			continue
		}
		if toRemove == nil || ct.Name > toRemove.Name {
			toRemove = ct
		}
	}
	if toRemove == nil {
		return nil
	}
	w.h.log.Info("jobs", fmt.Sprintf("autoscale DOWN: %s %d→%d (removing %s)", svc.Name, current, current-1, toRemove.Name))
	if err := manifest.Reroute(ctx, w.h.db, rt, svc, func(c runtime.Container) bool { return c.ID != toRemove.ID }); err != nil {
		return err
	}
	_ = rt.StopContainer(ctx, toRemove.ID, runtime.StopOptions{})
	return rt.DeleteContainer(ctx, toRemove.ID, true)
}
