package converter_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

func convert(t *testing.T, yaml string) (*manifest.ServiceManifest, error) {
	t.Helper()
	res, err := converter.New().Convert(context.Background(), converter.ConvertInput{
		ComposeYAML: yaml, StackName: "s", Expose: true,
	})
	if err != nil {
		return nil, err
	}
	return res.Manifests[0], nil
}

func TestComposeLongSyntax(t *testing.T) {
	m, err := convert(t, `
services:
  a:
    image: nginx
    command: ["nginx", "-g", "daemon off;"]
    labels:
      - "k=v"
    ports:
      - target: 8080
        published: "80"
    volumes:
      - type: volume
        source: conf
        target: /etc/conf
        read_only: true
      - data:/data:ro
    healthcheck:
      test: curl -f http://localhost
      start_period: 5s
`)
	if err != nil {
		t.Fatal(err)
	}
	c := m.Spec.Container
	if !slices.Equal(c.Command, []string{"nginx", "-g", "daemon off;"}) {
		t.Errorf("command = %q", c.Command)
	}
	want := []manifest.VolumeSpec{
		{Name: "s_conf", MountPath: "/etc/conf", ReadOnly: true},
		{Name: "s_data", MountPath: "/data", ReadOnly: true},
	}
	if !slices.Equal(c.Volumes, want) {
		t.Errorf("volumes = %+v", c.Volumes)
	}
	if m.Spec.Expose.Port != 8080 {
		t.Errorf("port = %d", m.Spec.Expose.Port)
	}
	if h := m.Spec.Health; !slices.Equal(h.Test, []string{"CMD-SHELL", "curl -f http://localhost"}) || h.StartPeriod != "5s" {
		t.Errorf("health = %+v", h)
	}
}

func TestComposeCommandString(t *testing.T) {
	m, err := convert(t, "services:\n  a:\n    image: redis\n    command: redis-server --requirepass 'a b'\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Spec.Container.Command; !slices.Equal(got, []string{"redis-server", "--requirepass", "a b"}) {
		t.Errorf("command = %q", got)
	}
}

func TestComposeRefused(t *testing.T) {
	for yaml, want := range map[string]string{
		"services:\n  web:\n    build: .\n":                                      `"web" has no image`,
		"services:\n  web:\n    image: nginx\n    volumes: [\"./html:/html\"]\n": "host path",
		"services:\n  web:\n    image: nginx\n    volumes: [\"/etc:/host\"]\n":   "host path",
	} {
		if _, err := convert(t, yaml); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error = %v, want %q", yaml, err, want)
		}
	}
}
