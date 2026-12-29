package project

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// reserved names would give a project one of the networks of Tidefly itself,
// and the prefix that of a Compose stack.
var reserved = []string{"proxy", "internal", "crowdsec"}

func (h *Handler) checkNew(ctx context.Context, name string, workerID *string) error {
	if slices.ContainsFunc(reserved, func(r string) bool { return strings.EqualFold(r, name) }) ||
		strings.HasPrefix(strings.ToLower(name), "stack_") {
		return huma.Error422UnprocessableEntity(fmt.Sprintf("the name %q is reserved", name))
	}
	if workerID == nil {
		return nil
	}
	return h.checkWorker(ctx, *workerID)
}

func (h *Handler) checkWorker(ctx context.Context, workerID string) error {
	if workerID == "" {
		return nil
	}
	known, err := h.svc.HasWorker(ctx, workerID)
	if err != nil {
		return err
	}
	if !known {
		return huma.Error422UnprocessableEntity("no such worker")
	}
	return nil
}

// move puts a project without services on another server.
func (h *Handler) move(ctx context.Context, p *models.Project, workerID string) error {
	if p.WorkerID != nil && *p.WorkerID == workerID {
		return nil
	}
	if err := h.checkWorker(ctx, workerID); err != nil {
		return err
	}
	moved, err := h.svc.Move(ctx, p.ID, workerID)
	if err != nil {
		return err
	}
	if !moved {
		return huma.Error409Conflict("the server can only change while the project has no services")
	}
	h.dropNetwork(ctx, p)
	p.WorkerID = &workerID
	return nil
}

// dropNetwork removes the network of a project from the plane and from its
// worker. One that cannot be reached keeps it.
func (h *Handler) dropNetwork(ctx context.Context, p *models.Project) {
	nodes := []string{""}
	if p.WorkerID != nil && *p.WorkerID != "" {
		nodes = append(nodes, *p.WorkerID)
	}
	for _, node := range nodes {
		rt, err := h.nodes.Runtime(ctx, node)
		if err == nil {
			err = rt.DeleteNetwork(ctx, p.NetworkName)
		}
		// Most projects only ever had one on their own server.
		if err != nil && !strings.Contains(err.Error(), "not found") {
			h.log.Warn("project", fmt.Sprintf("could not delete network %q: %v", p.NetworkName, err))
		}
	}
}
