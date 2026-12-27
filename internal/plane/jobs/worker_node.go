package jobs

import (
	"context"
	"errors"
	"fmt"

	agentpb "github.com/codifystudios/tidefly/internal/proto"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// NodeContainers is what removing a service needs from its worker node.
type NodeContainers interface {
	ListContainers(ctx context.Context, workerID string) ([]*agentpb.Container, error)
	RemoveContainer(ctx context.Context, workerID, containerID string, force bool) error
}

// RemoveFromNode removes every container of the service from the worker.
func RemoveFromNode(ctx context.Context, node NodeContainers, workerID, serviceID string) error {
	containers, err := node.ListContainers(ctx, workerID)
	if err != nil {
		return fmt.Errorf("list containers of worker %s: %w", workerID, err)
	}
	for _, c := range containers {
		if c.Labels["tidefly.service-id"] != serviceID {
			continue
		}
		if err := node.RemoveContainer(ctx, workerID, c.Id, true); err != nil {
			return fmt.Errorf("remove container %s on worker %s: %w", c.Id, workerID, err)
		}
	}
	return nil
}

// removeFromWorker removes a service that runs on a worker. A worker that was
// revoked or deleted cannot be reached anymore and is skipped.
func (h *ServiceWorkers) removeFromWorker(ctx context.Context, svc *models.Service) error {
	var active int64
	if err := h.db.WithContext(ctx).Model(&models.WorkerNode{}).
		Where("id = ? AND status <> ?", svc.WorkerID, models.WorkerStatusRevoked).
		Count(&active).Error; err != nil {
		return fmt.Errorf("load worker: %w", err)
	}
	if active == 0 {
		h.log.Warn("jobs", fmt.Sprintf("worker %s is gone, containers of %q stay on it", svc.WorkerID, svc.Name))
		return nil
	}
	if h.agentClient == nil || !h.agentClient.IsConnected(svc.WorkerID) {
		return fmt.Errorf("worker %s is offline", svc.WorkerID)
	}
	return RemoveFromNode(ctx, h.agentClient, svc.WorkerID, svc.ID.String())
}

// deployOnWorker replaces the containers of a service on its worker node.
func (h *ServiceWorkers) deployOnWorker(
	ctx context.Context, svc *models.Service, resolved *manifest.ResolvedManifest,
) error {
	if resolved.Build != nil {
		return errors.New("images are built on the plane and cannot be sent to a worker yet")
	}
	if h.agentClient == nil || !h.agentClient.IsConnected(svc.WorkerID) {
		return fmt.Errorf("worker %s is offline", svc.WorkerID)
	}
	if resolved.Scaling.Strategy == "blue-green" {
		return deployBlueGreen(ctx, h, svc, resolved)
	}
	res, err := h.agentClient.Deploy(ctx, svc.WorkerID, manifest.ToCmdDeploy(svc, resolved, 0))
	if err != nil {
		return fmt.Errorf("worker deploy: %w", err)
	}
	if res.AssignedPort > 0 {
		h.db.Model(svc).Update("assigned_port", res.AssignedPort)
	}
	return nil
}
