package jobs

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/scheduler"
)

// ProjectNode returns the server of a project. The first deploy chooses it for
// good; of two at the same time, both get the one that was saved first.
func ProjectNode(
	ctx context.Context, db *gorm.DB, projectID string, choose func() (string, error),
) (string, error) {
	var project models.Project
	load := func() error {
		if err := db.WithContext(ctx).First(&project, "id = ?", projectID).Error; err != nil {
			return fmt.Errorf("project %q: %w", projectID, err)
		}
		return nil
	}
	if err := load(); err != nil {
		return "", err
	}
	if project.WorkerID != nil {
		return *project.WorkerID, nil
	}
	chosen, err := choose()
	if err != nil {
		return "", err
	}
	if err := db.WithContext(ctx).Model(&models.Project{}).Where("id = ? AND worker_id IS NULL", projectID).
		UpdateColumn("worker_id", chosen).Error; err != nil {
		return "", fmt.Errorf("place project %q: %w", projectID, err)
	}
	if err := load(); err != nil {
		return "", err
	}
	return *project.WorkerID, nil
}

// place returns the server of a deploy: all of its services, and those of its
// project, run there.
func (w *DeployWorker) place(ctx context.Context, svc *models.Service, result *converter.Result) (string, error) {
	if svc.Placed {
		return svc.WorkerID, nil
	}
	choose := func() (string, error) { return w.chooseNode(ctx, svc.ProjectID, result) }
	if svc.ProjectID == "" {
		return choose()
	}
	return ProjectNode(ctx, w.h.db, svc.ProjectID, choose)
}

// chooseNode picks a worker with room for all services, the plane if none has.
func (w *DeployWorker) chooseNode(ctx context.Context, projectID string, result *converter.Result) (string, error) {
	// An image is built on the plane, and workers cannot get it from there.
	if w.h.scheduler == nil || result.BuildRequired {
		return "", nil
	}
	var request scheduler.ResourceRequest
	for _, m := range result.Manifests {
		resolved, err := manifest.Resolve(m)
		if err != nil {
			return "", fmt.Errorf("resolve manifest: %w", err)
		}
		// Outside a project, what belongs together is looked for on the plane.
		if projectID == "" && (resolved.Link != nil || len(resolved.DependsOn) > 0) {
			return "", nil
		}
		cpu, memory := manifest.RequestFromResources(resolved.Container.Resources)
		request.CPUCores += cpu
		request.MemMB += memory
	}
	workerID, err := w.h.scheduler.SelectWorker(ctx, request)
	// Only a lack of room leads to the plane: the choice is for good.
	if errors.Is(err, scheduler.ErrNoCapacity) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	// A worker that only looks connected must not get the project.
	if _, err := w.h.nodes.Runtime(ctx, workerID); err != nil {
		return "", err
	}
	return workerID, nil
}

// target places a deploy and returns the runtime of its server.
func (w *DeployWorker) target(
	ctx context.Context, svc *models.Service, result *converter.Result,
) (string, runtime.Runtime, error) {
	node, err := w.place(ctx, svc, result)
	if err != nil {
		return "", nil, err
	}
	rt, err := w.h.nodes.Runtime(ctx, node)
	if err != nil {
		return "", nil, err
	}
	if node != "" && result.BuildContext != nil {
		return "", nil, river.JobCancel(errors.New(
			"the project runs on a worker, which cannot build from a repository or an upload yet"))
	}
	return node, rt, nil
}

// assign records the server on the services of a deploy.
func (w *DeployWorker) assign(ctx context.Context, services []models.Service, node string) error {
	ids := make([]uuid.UUID, len(services))
	for i := range services {
		ids[i] = services[i].ID
		services[i].WorkerID, services[i].Placed = node, true
	}
	err := w.h.db.WithContext(ctx).Model(&models.Service{}).Where("id IN ?", ids).
		UpdateColumns(map[string]any{"worker_id": node, "placed": true}).Error
	if err != nil {
		return fmt.Errorf("place services: %w", err)
	}
	return nil
}
