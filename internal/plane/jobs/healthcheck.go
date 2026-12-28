package jobs

import (
	"context"
	"fmt"

	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// HealthCheckWorker keeps the status of services true. It leaves containers
// alone: the reconciler heals them.
type HealthCheckWorker struct {
	river.WorkerDefaults[HealthCheckArgs]
	h *ServiceWorkers
}

func (w *HealthCheckWorker) Work(ctx context.Context, _ *river.Job[HealthCheckArgs]) error {
	offline, err := CheckServices(ctx, w.h.db, w.h.rt)
	if err != nil {
		return err
	}
	for _, svc := range offline {
		if w.h.agentClient != nil && !w.h.agentClient.IsConnected(svc.WorkerID) {
			w.h.log.Warn("jobs", fmt.Sprintf("worker %s offline for service %q", svc.WorkerID, svc.Name))
		}
	}
	return nil
}

// CheckServices fails the deploys that are stuck and marks services with a
// running container as running. It returns the services on workers, whose
// containers it cannot see.
func CheckServices(ctx context.Context, db *gorm.DB, rt runtime.Runtime) ([]models.Service, error) {
	var services []models.Service
	if err := db.WithContext(ctx).Where("manifest_service = ? AND status NOT IN ?", true, []models.ServiceStatus{
		models.ServiceStatusStopped,
		models.ServiceStatusRestarting,
	}).Find(&services).Error; err != nil {
		return nil, fmt.Errorf("list manifest: %w", err)
	}
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	var remote []models.Service
	for i := range services {
		svc := &services[i]
		switch {
		case svc.Status == models.ServiceStatusDeploying:
			err = ExpireDeploy(ctx, db, svc)
		case svc.ManifestJSON == "": // never deployed
		case svc.WorkerID != "":
			remote = append(remote, *svc)
		case svc.Status != models.ServiceStatusRunning && manifest.Up(containers, svc.Name) > 0:
			// The error stays: it may tell of an update that failed.
			err = db.WithContext(ctx).Model(&models.Service{}).
				Where("id = ? AND status = ?", svc.ID, svc.Status).
				Update("status", models.ServiceStatusRunning).Error
		}
		if err != nil {
			return remote, fmt.Errorf("check %q: %w", svc.Name, err)
		}
	}
	return remote, nil
}
