package manifest_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

func TestResolveDropsReservedLabels(t *testing.T) {
	m := &manifest.ServiceManifest{}
	m.APIVersion, m.Kind = "tidefly/v1", "Service"
	m.Metadata.Name = "web"
	m.Metadata.Labels = map[string]string{"tidefly.project": "other", "tidefly-plane.internal": "true", "team": "a"}
	m.Spec.Container.Image = "nginx"

	r, err := manifest.Resolve(m)
	if err != nil {
		t.Fatal(err)
	}
	if r.Labels["tidefly.project"] != "" || r.Labels["tidefly-plane.internal"] != "" || r.Labels["team"] != "a" {
		t.Errorf("labels = %v", r.Labels)
	}
}
