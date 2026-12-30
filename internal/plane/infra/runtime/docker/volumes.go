package docker

import (
	"context"
	"fmt"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/moby/moby/client"
)

func (d *Runtime) ListVolumes(ctx context.Context) ([]runtime.Volume, error) {
	resp, err := d.client.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		return nil, fmt.Errorf("docker list volumes: %w", err)
	}
	result := make([]runtime.Volume, 0, len(resp.Items))
	for _, v := range resp.Items {
		if v.Labels[runtime.LabelInternal] == runtime.LabelTrue {
			continue
		}
		created, _ := time.Parse(time.RFC3339, v.CreatedAt)
		result = append(
			result, runtime.Volume{
				Name:      v.Name,
				Driver:    v.Driver,
				Mountpath: v.Mountpoint,
				Labels:    v.Labels,
				CreatedAt: created,
			},
		)
	}
	return result, nil
}

func (d *Runtime) CreateVolume(ctx context.Context, name string) error {
	_, err := d.client.VolumeCreate(
		ctx, client.VolumeCreateOptions{
			Name:   name,
			Labels: map[string]string{runtime.LabelManaged: runtime.LabelTrue},
		},
	)
	return err
}

func (d *Runtime) DeleteVolume(ctx context.Context, name string) error {
	_, err := d.client.VolumeRemove(ctx, name, client.VolumeRemoveOptions{})
	return err
}
