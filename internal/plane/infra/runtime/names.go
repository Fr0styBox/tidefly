package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrNameTaken marks a container name that something else holds.
var ErrNameTaken = errors.New("container name is taken")

// Replaceable reports whether a container with the labels have may give way to
// one with the labels want, which takes both to belong to the same service.
func Replaceable(have, want map[string]string) bool {
	id := want[LabelServiceID]
	return id != "" && have[LabelServiceID] == id
}

// MakeRoom removes the container that holds the name of spec, provided it is an
// earlier one of the same service. Any other keeps its name and stays.
func MakeRoom(ctx context.Context, rt Runtime, spec ContainerSpec) error {
	list, err := rt.ListAllContainers(ctx)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	for _, c := range list {
		if c.Name != spec.Name {
			continue
		}
		if !Replaceable(c.Labels, spec.Labels) {
			return fmt.Errorf("%w: %q belongs to something else", ErrNameTaken, spec.Name)
		}
		if err := rt.DeleteContainer(ctx, c.ID, true); err != nil {
			return fmt.Errorf("replace container %q: %w", spec.Name, err)
		}
	}
	return nil
}

// PortTaken reports whether a create failed because something else has a host
// port. The runtimes only say so in words, and they leave no container behind.
func PortTaken(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	return strings.Contains(text, "port is already allocated") || // Docker
		strings.Contains(text, "address already in use")
}
