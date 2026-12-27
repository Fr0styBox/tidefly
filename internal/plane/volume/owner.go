package volume

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
)

type ownerInput struct {
	ID   string `path:"id"`
	Body struct {
		ProjectID string `json:"project_id" doc:"Project that gets the volume; empty forgets the owner"`
	}
}

// setOwner assigns a volume without touching its data, for volumes left over
// from before owners were recorded.
func (h *Handler) setOwner(ctx context.Context, input *ownerInput) (*struct{}, error) {
	id := input.Body.ProjectID
	named, err := h.access.VolumeNamedElsewhere(ctx, input.ID, id)
	if err != nil {
		return nil, err
	}
	if named {
		return nil, huma.Error409Conflict("a service outside that project uses this volume; delete it first")
	}
	if id == "" {
		err = h.access.ReleaseVolume(ctx, input.ID)
	} else {
		if h.db.WithContext(ctx).First(&models.Project{}, "id = ?", id).Error != nil {
			return nil, huma.Error404NotFound("project not found")
		}
		err = h.access.SetVolumeOwner(ctx, input.ID, id)
	}
	h.log.Audit(ctx, logger.AuditEntry{
		Action: logger.AuditVolumeOwner, ResourceID: input.ID, Success: err == nil, Details: "project=" + id,
	})
	return nil, err
}
