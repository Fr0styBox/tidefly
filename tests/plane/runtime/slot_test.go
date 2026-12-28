package runtime_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

// slot records what is asked of the runtime for one new container.
type slot struct {
	runtime.Runtime
	details runtime.ContainerDetails
	created runtime.ContainerSpec
	joined  []string
	removed bool
}

func (s *slot) CreateContainer(_ context.Context, spec runtime.ContainerSpec) error {
	s.created = spec
	return nil
}

func (s *slot) GetContainer(context.Context, string) (*runtime.ContainerDetails, error) {
	return &s.details, nil
}

func (s *slot) DeleteContainer(context.Context, string, bool) error {
	s.removed = true
	return nil
}

func (s *slot) DisconnectNetwork(context.Context, string, string) error { return nil }

func (s *slot) JoinNetwork(_ context.Context, _ string, l runtime.NetworkLink, _ int) error {
	s.joined = append(s.joined, l.Network+"="+l.Alias)
	return nil
}

func TestNewSlotGetsTheNameOnlyWhenHealthy(t *testing.T) {
	spec := runtime.ContainerSpec{
		Name: "web-green", Network: "p", Alias: "web",
		Link:   &runtime.NetworkLink{Network: "s", Alias: "app"},
		Expose: &runtime.NetworkLink{Network: "proxy", Alias: "web"},
	}
	for health, names := range map[string][]string{
		"healthy":   {"p=web", "s=app", "proxy=web"},
		"unhealthy": nil,
	} {
		rt := &slot{}
		rt.details.Status, rt.details.Health = runtime.StatusRunning, health
		err := manifest.StartSlot(context.Background(), rt, spec)
		if (names == nil) != errors.Is(err, manifest.ErrUnhealthy) || rt.removed != (names == nil) {
			t.Errorf("%s: err = %v, removed = %v", health, err, rt.removed)
		}
		if !slices.Equal(rt.joined, names) {
			t.Errorf("%s: joined %v", health, rt.joined)
		}
		if rt.created.Alias != "" || rt.created.Expose != nil || rt.created.Link.Alias != "" {
			t.Errorf("%s: named at start: %+v", health, rt.created)
		}
	}
}
