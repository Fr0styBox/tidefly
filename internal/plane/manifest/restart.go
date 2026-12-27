package manifest

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// Up counts the containers of a service that did not exit.
func Up(containers []runtime.Container, service string) int {
	n := 0
	for _, c := range containers {
		if c.Labels["tidefly.service"] == service && !runtime.NeedsRestart(c.Status) {
			n++
		}
	}
	return n
}

// LeftDown reports whether the restart policy of the service forbids replacing
// containers that exited. A running service of which nothing is up has then
// finished and is marked stopped, so that a pruned container is no crash.
func LeftDown(ctx context.Context, db *gorm.DB, svc *models.Service, up int) (bool, error) {
	var m ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &m); err != nil {
		return false, fmt.Errorf("manifest of %q: %w", svc.Name, err)
	}
	if m.Spec.Scaling == nil || m.Spec.Scaling.Restart != "never" {
		return false, nil
	}
	if up > 0 {
		return true, nil
	}
	err := db.WithContext(ctx).Model(&models.Service{}).
		Where("id = ? AND status = ?", svc.ID, models.ServiceStatusRunning).
		Update("status", models.ServiceStatusStopped).Error
	if err != nil {
		return true, fmt.Errorf("mark %q finished: %w", svc.Name, err)
	}
	return true, nil
}
