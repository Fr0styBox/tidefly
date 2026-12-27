package jobs

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// claimName renames a service to the name its manifest gives it. Containers and
// routes are addressed by name, so it must not belong to another service.
func (h *ServiceWorkers) claimName(ctx context.Context, svc *models.Service, name string) error {
	var taken int64
	if err := h.db.WithContext(ctx).Model(&models.Service{}).
		Where("name = ? AND id <> ?", name, svc.ID).Count(&taken).Error; err != nil {
		return fmt.Errorf("check name: %w", err)
	}
	if taken > 0 {
		return fmt.Errorf("a service named %q already exists", name)
	}
	if err := h.db.WithContext(ctx).Model(svc).Update("name", name).Error; err != nil {
		return fmt.Errorf("rename service: %w", err)
	}
	svc.Name = name
	return nil
}
