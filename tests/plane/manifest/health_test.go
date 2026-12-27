package manifest_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestHealthchecksAreOnlyAddedOnRequest(t *testing.T) {
	for name, c := range map[string]struct {
		health *manifest.HealthSpec
		added  bool
	}{
		"nothing":      {},
		"timings only": {health: &manifest.HealthSpec{Interval: "10s"}},
		"tcp":          {health: &manifest.HealthSpec{TCP: true}, added: true},
		"http":         {health: &manifest.HealthSpec{HTTP: "/health"}, added: true},
		"command":      {health: &manifest.HealthSpec{Test: []string{"CMD", "true"}}, added: true},
	} {
		m := &manifest.ServiceManifest{
			APIVersion: "tidefly/v1", Kind: "service", Metadata: manifest.Metadata{Name: "web"},
			Spec: manifest.ServiceSpec{Container: manifest.ContainerSpec{Image: "alpine"}, Health: c.health},
		}
		resolved, err := manifest.Resolve(m)
		if err != nil {
			t.Fatal(err)
		}
		if got := manifest.Container(&models.Service{Name: "web"}, resolved, "web", "net", false).Healthcheck != nil; got != c.added {
			t.Errorf("%s: healthcheck added = %v, want %v", name, got, c.added)
		}
	}
}
