package agent

import (
	"context"
	"fmt"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
)

// makeRoom removes the container that holds the name, provided it is an earlier
// one of the service the labels name.
func (r *RuntimeClient) makeRoom(ctx context.Context, name string, labels map[string]string) error {
	existing, err := r.docker.ContainerInspect(ctx, name)
	switch {
	case cerrdefs.IsNotFound(err):
		return nil
	case err != nil:
		return fmt.Errorf("inspect %q: %w", name, err)
	case strings.TrimPrefix(existing.Name, "/") != name: // inspect also matches ID prefixes
		return nil
	}
	id := labels["tidefly.service-id"]
	if id == "" || existing.Config.Labels["tidefly.service-id"] != id {
		return fmt.Errorf("container %q belongs to something else", name)
	}
	return r.docker.ContainerRemove(ctx, existing.ID, container.RemoveOptions{Force: true})
}
