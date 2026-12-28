package jobs

import (
	"context"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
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
