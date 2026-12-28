package podman

import (
	"context"
	"fmt"

	"github.com/codifystudios/podkit/api/types/volume"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func (p *Runtime) ListVolumes(ctx context.Context) ([]runtime.Volume, error) {
	list, err := p.c.VolumeList(ctx, volume.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("podman list volumes: %w", err)
	}
	result := make([]runtime.Volume, 0, len(list))
	for _, v := range list {
		if v.Labels[runtime.LabelInternal] == runtime.LabelTrue {
			continue
		}
		labels := v.Labels
		if labels == nil {
			labels = map[string]string{}
		}
		result = append(result, runtime.Volume{
			Name: v.Name, Driver: v.Driver, Mountpath: v.Mountpoint, Labels: labels, CreatedAt: v.CreatedAt,
		})
	}
	return result, nil
}

func (p *Runtime) CreateVolume(ctx context.Context, name string) error {
	_, err := p.c.VolumeCreate(ctx, volume.CreateOptions{
		Name: name, Driver: "local", Labels: map[string]string{labelManaged: "true"}, IgnoreIfExists: true,
	})
	if err != nil {
		return fmt.Errorf("podman create volume %q: %w", name, err)
	}
	return nil
}

func (p *Runtime) DeleteVolume(ctx context.Context, name string) error {
	if err := p.c.VolumeRemove(ctx, name, volume.RemoveOptions{}); err != nil {
		return fmt.Errorf("podman delete volume %q: %w", name, err)
	}
	return nil
}
