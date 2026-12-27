package runtime

import (
	"context"
	"fmt"
)

// VolumeUsers inspects every container, internal ones included. The lists of the
// runtimes leave out mounts or networks, so ownership cannot be read from them.
func VolumeUsers(ctx context.Context, rt Runtime) ([]*ContainerDetails, error) {
	list, err := rt.ListAllContainers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	users := make([]*ContainerDetails, 0, len(list))
	for _, c := range list {
		details, err := rt.GetContainer(ctx, c.ID)
		if err != nil {
			return nil, fmt.Errorf("inspect container %q: %w", c.Name, err)
		}
		users = append(users, details)
	}
	return users, nil
}

// MountsVolume reports whether the container mounts the volume.
func (d *ContainerDetails) MountsVolume(name string) bool {
	for _, m := range d.Mounts {
		if m.Volume == name {
			return true
		}
	}
	return false
}
