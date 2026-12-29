package nodes_test

import (
	"context"
	"errors"
	"maps"
	"strconv"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
)

// host fails to start a container on a port something else holds.
type host struct {
	runtime.Runtime
	taken      int   // how many starts fail
	failure    error // why, a taken port by default
	tried      []string
	containers []runtime.Container
}

func (h *host) CreateContainer(_ context.Context, spec runtime.ContainerSpec) error {
	h.tried = append(h.tried, spec.Ports[0].HostPort)
	c := runtime.Container{Name: spec.Name, Labels: maps.Clone(spec.Labels)}
	if len(h.tried) <= h.taken {
		// As the runtimes do: nothing is left.
		if h.failure != nil {
			return h.failure
		}
		return errors.New("address already in use")
	}
	h.containers = append(h.containers, c)
	return nil
}

func (h *host) ListAllContainers(context.Context) ([]runtime.Container, error) {
	return h.containers, nil
}

func spec(name string) runtime.ContainerSpec {
	return runtime.ContainerSpec{
		Name:   name,
		Labels: map[string]string{runtime.LabelServiceID: "s"},
		Ports:  []runtime.PortBinding{{ContainerPort: 80}},
	}
}

func TestContainersGetAPortOfTheirOwn(t *testing.T) {
	h := &host{taken: 2}
	rt := nodes.FixedPorts(h)
	if err := rt.CreateContainer(t.Context(), spec("web")); err != nil {
		t.Fatal(err)
	}
	if len(h.tried) != 3 || len(h.containers) != 1 {
		t.Fatalf("tried %v, containers %d", h.tried, len(h.containers))
	}
	got := h.containers[0].Labels[nodes.LabelHostPort]
	if port, _ := strconv.Atoi(got); got != h.tried[2] || port < nodes.FirstPort || port > nodes.LastPort {
		t.Errorf("label = %q, started on %q", got, h.tried[2])
	}
	for range 50 {
		if err := rt.CreateContainer(t.Context(), spec("web-"+strconv.Itoa(len(h.containers)))); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	for _, c := range h.containers {
		if port := c.Labels[nodes.LabelHostPort]; seen[port] {
			t.Fatalf("port %s twice", port)
		} else {
			seen[port] = true
		}
	}
}

func TestAContainerThatNeverStartsGivesUp(t *testing.T) {
	h := &host{taken: 100}
	if err := nodes.FixedPorts(h).CreateContainer(t.Context(), spec("web")); err == nil {
		t.Fatal("no error")
	}
	if len(h.tried) != 5 {
		t.Errorf("tried %v", h.tried)
	}
}

func TestOtherFailuresAreNotRetried(t *testing.T) {
	h := &host{taken: 1, failure: errors.New("no such image")}
	if err := nodes.FixedPorts(h).CreateContainer(t.Context(), spec("web")); err == nil || len(h.tried) != 1 {
		t.Errorf("error = %v, tried %v", err, h.tried)
	}
}
