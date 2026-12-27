package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestOnlyStuckDeploysFail(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	old := time.Now().Add(-time.Hour)
	for name, c := range map[string]struct {
		status   models.ServiceStatus
		updated  time.Time
		finished bool // the deploy ends after the record was read
		want     models.ServiceStatus
	}{
		"first deploy under way": {
			status: models.ServiceStatusDeploying, updated: time.Now(), want: models.ServiceStatusDeploying,
		},
		"stuck": {status: models.ServiceStatusDeploying, updated: old, want: models.ServiceStatusFailed},
		"ended meanwhile": {
			status: models.ServiceStatusDeploying, updated: old, finished: true, want: models.ServiceStatusRunning,
		},
		"failed":  {status: models.ServiceStatusFailed, updated: old, want: models.ServiceStatusFailed},
		"running": {status: models.ServiceStatusRunning, updated: old, want: models.ServiceStatusRunning},
	} {
		id := uuid.New()
		create(t, db, &models.Service{ID: id, Name: "s" + id.String(), Status: c.status, UpdatedAt: c.updated})
		t.Cleanup(func() { db.Unscoped().Delete(&models.Service{}, "id = ?", id) })
		var read, after models.Service
		if err := db.First(&read, "id = ?", id).Error; err != nil {
			t.Fatal(err)
		}
		if c.finished {
			db.Model(&models.Service{}).Where("id = ?", id).Update("status", models.ServiceStatusRunning)
		}
		if err := jobs.ExpireDeploy(ctx, db, &read); err != nil {
			t.Fatal(err)
		}
		if err := db.First(&after, "id = ?", id).Error; err != nil {
			t.Fatalf("%s: the record is gone: %v", name, err)
		}
		if after.Status != c.want {
			t.Errorf("%s: status = %s", name, after.Status)
		}
	}
}
