package jobs_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestServicesThatNeverRestartAreLeftDown(t *testing.T) {
	db := open(t)
	for _, c := range []struct {
		restart      string
		status, want models.ServiceStatus
		container    runtime.ContainerStatus
		down         bool
	}{
		{restart: "never", status: "running", container: runtime.StatusExited, down: true, want: "stopped"},
		{restart: "never", status: "running", down: true, want: "stopped"},
		{restart: "never", status: "running", container: runtime.StatusRunning, down: true, want: "running"},
		{restart: "never", status: "failed", down: true, want: "failed"},
		{restart: "always", status: "running", container: runtime.StatusExited, want: "running"},
		{restart: "on-failure", status: "running", container: runtime.StatusExited, want: "running"},
	} {
		name := uuid.NewString()
		svc := models.Service{
			ID: uuid.New(), Name: name, Status: c.status,
			ManifestJSON: `{"spec":{"scaling":{"restart":"` + c.restart + `"}}}`,
		}
		create(t, db, &svc)
		var list []runtime.Container
		if c.container != "" {
			list = []runtime.Container{{Status: c.container, Labels: map[string]string{"tidefly.service": name}}}
		}
		down, err := manifest.LeftDown(context.Background(), db, &svc, manifest.Up(list, name), false)
		if err != nil {
			t.Fatal(err)
		}
		var got models.Service
		if err := db.First(&got, "id = ?", svc.ID).Error; err != nil {
			t.Fatal(err)
		}
		if down != c.down || got.Status != c.want {
			t.Errorf("%+v: down = %v, status = %q", c, down, got.Status)
		}
	}
}
