package jobs

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// StackServices returns one service per manifest. The first is svc; the others
// get IDs derived from it, so a retried job finds them again.
func StackServices(
	ctx context.Context, db *gorm.DB, svc models.Service, manifests []*manifest.ServiceManifest,
) ([]models.Service, error) {
	services := []models.Service{svc}
	for _, m := range manifests[1:] {
		name := m.Metadata.Name
		id := uuid.NewSHA1(svc.ID, []byte(name))
		var taken int64
		if err := db.WithContext(ctx).Model(&models.Service{}).
			Where("name = ? AND id <> ?", name, id).Count(&taken).Error; err != nil {
			return nil, fmt.Errorf("check name: %w", err)
		}
		if taken > 0 {
			return nil, river.JobCancel(fmt.Errorf("a service named %q already exists", name))
		}
		next := models.Service{ID: id}
		if err := db.WithContext(ctx).Attrs(models.Service{
			Name: name, ProjectID: svc.ProjectID, ManifestService: true,
			Status: models.ServiceStatusDeploying,
		}).FirstOrCreate(&next, "id = ?", id).Error; err != nil {
			return nil, fmt.Errorf("create service %q: %w", name, err)
		}
		services = append(services, next)
	}
	return services, nil
}

// removeStackNetwork drops the network of a stack. The runtime refuses while
// another service of the stack is still on it.
func (h *ServiceWorkers) removeStackNetwork(ctx context.Context, svc *models.Service) {
	var m manifest.ServiceManifest
	if json.Unmarshal([]byte(svc.ManifestJSON), &m) == nil && m.Spec.Link != nil {
		_ = h.rt.DeleteNetwork(ctx, m.Spec.Link.Network)
	}
}
