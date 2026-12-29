package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/notification"
)

type HealWorker struct {
	river.WorkerDefaults[HealArgs]
	h *ServiceWorkers
}

func (w *HealWorker) Work(ctx context.Context, job *river.Job[HealArgs]) error {
	p := job.Args
	var svc models.Service
	if err := w.h.db.Where("name = ? AND manifest_service = ?", p.ServiceName, true).First(&svc).Error; err != nil {
		return nil
	}
	w.h.log.Info("jobs", fmt.Sprintf("self-heal: triggered for %q (reason=%s)", p.ServiceName, p.Reason))

	if svc.ManifestJSON == "" ||
		svc.Status == models.ServiceStatusDeploying ||
		svc.Status == models.ServiceStatusStopped ||
		svc.Status == models.ServiceStatusRestarting {
		w.h.log.Info("jobs", fmt.Sprintf("self-heal: skipping %q (status=%s)", p.ServiceName, svc.Status))
		return nil
	}

	time.Sleep(2 * time.Second)

	rt, err := w.h.runtimeOf(ctx, &svc)
	if errors.Is(err, nodes.ErrOffline) || errors.Is(err, nodes.ErrGone) {
		w.h.log.Info("jobs", fmt.Sprintf("self-heal: skipping %q: %v", p.ServiceName, err))
		return nil
	}
	if err != nil {
		return err
	}
	list, err := rt.ListContainers(ctx, true)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	up := manifest.Up(list, svc.Name)
	if down, err := manifest.LeftDown(ctx, w.h.db, &svc, up, false); down || err != nil {
		return err
	}

	if containers, err := rt.ListContainers(ctx, true); err == nil {
		for _, ct := range containers {
			if ct.Labels["tidefly.service"] == p.ServiceName && !runtime.NeedsRestart(ct.Status) {
				w.h.log.Info("jobs", fmt.Sprintf("self-heal: %q already recovered", p.ServiceName))
				return nil
			}
		}
	}

	if err := w.h.restartService(ctx, &svc); err != nil {
		w.h.db.Model(&svc).Update("status", models.ServiceStatusFailed)
		w.h.notifyHealFailed(ctx, svc.Name, err)
		return fmt.Errorf("self-heal %q: %w", p.ServiceName, err)
	}
	w.h.db.Model(&svc).Update("status", models.ServiceStatusRunning)
	w.h.notifyHealRecovered(ctx, svc.Name)
	return nil
}

func (h *ServiceWorkers) notifyHealFailed(ctx context.Context, serviceName string, err error) {
	if h.notifSvc == nil {
		return
	}
	msg := fmt.Sprintf("self-heal FAILED for %q: %s — manual intervention required", serviceName, err.Error())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = h.notifSvc.Upsert(ctx, "heal:failed:"+serviceName, serviceName, models.SeverityError, msg)
		if h.notifier != nil {
			h.notifier.Send(ctx, notification.Event{Title: fmt.Sprintf("[ERROR] %s is down", serviceName), Message: msg, Level: "error"})
		}
	}()
}

func (h *ServiceWorkers) notifyHealRecovered(ctx context.Context, serviceName string) {
	if h.notifSvc == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = h.notifSvc.Upsert(ctx, "heal:recovered:"+serviceName, serviceName, models.SeverityInfo,
			fmt.Sprintf("service %q recovered automatically", serviceName))
	}()
}

func (h *ServiceWorkers) restartService(ctx context.Context, svc *models.Service) error {
	if svc.ManifestJSON == "" {
		return fmt.Errorf("no manifest stored")
	}
	var raw manifest.ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &raw); err != nil {
		return fmt.Errorf("unmarshal manifest: %w", err)
	}
	resolved, err := manifest.Resolve(&raw)
	if err != nil {
		return fmt.Errorf("resolve: %w", err)
	}
	rt, err := h.runtimeOf(ctx, svc)
	if err != nil {
		return err
	}
	primaryNet, err := manifest.Network(ctx, h.db, rt, svc.ProjectID)
	if err != nil {
		return err
	}
	if err := manifest.Free(ctx, h.db, rt, svc, svc.Name); err != nil {
		return err
	}
	isPodman := rt.Type() == runtime.RuntimePodman
	spec := manifest.Container(svc, resolved, svc.Name, primaryNet, isPodman)
	if err := rt.PullImage(ctx, spec.Image); err != nil {
		return err
	}
	if err := h.removeContainers(ctx, rt, svc); err != nil {
		return err
	}

	time.Sleep(2 * time.Second)
	if err := rt.CreateContainer(ctx, spec); err != nil {
		return err
	}
	return manifest.RefreshPorts(ctx, h.db, rt, svc)
}
