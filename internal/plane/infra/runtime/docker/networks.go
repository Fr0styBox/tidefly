package docker

import (
	"context"
	"fmt"

	cerrdefs "github.com/containerd/errdefs"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	dockernetwork "github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

func (d *Runtime) ListNetworks(ctx context.Context) ([]runtime.Network, error) {
	list, err := d.client.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		return nil, fmt.Errorf("docker list networks: %w", err)
	}
	result := make([]runtime.Network, 0, len(list.Items))
	for _, n := range list.Items {
		if n.Labels["tidefly-plane.internal"] == "true" || n.Labels["tidefly-plane.managed"] != "true" {
			continue
		}
		result = append(result, mapNetwork(n.Network))
	}
	return result, nil
}

func (d *Runtime) GetNetwork(ctx context.Context, id string) (*runtime.Network, error) {
	n, err := d.client.NetworkInspect(ctx, id, client.NetworkInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("docker inspect network: %w", err)
	}
	return new(mapNetwork(n.Network.Network)), nil
}

func (d *Runtime) CreateNetwork(ctx context.Context, name string) error {
	_, err := d.client.NetworkCreate(
		ctx, name, client.NetworkCreateOptions{
			Driver: "bridge",
			Labels: map[string]string{"tidefly-plane.managed": "true"},
		},
	)
	return err
}

func (d *Runtime) DeleteNetwork(ctx context.Context, id string) error {
	_, err := d.client.NetworkRemove(ctx, id, client.NetworkRemoveOptions{})
	return err
}

func (d *Runtime) ConnectNetwork(ctx context.Context, containerID, networkName string) error {
	_, err := d.client.NetworkConnect(ctx, networkName, client.NetworkConnectOptions{
		Container: containerID, EndpointConfig: &dockernetwork.EndpointSettings{},
	})
	if err != nil {
		return fmt.Errorf("connect network %q to container %q: %w", networkName, containerID, err)
	}
	return nil
}

func (d *Runtime) DisconnectNetwork(ctx context.Context, containerID, networkName string) error {
	_, err := d.client.NetworkDisconnect(ctx, networkName, client.NetworkDisconnectOptions{Container: containerID, Force: true})
	if err != nil {
		return fmt.Errorf("disconnect network %q from container %q: %w", networkName, containerID, err)
	}
	return nil
}

// JoinNetwork connects a container under an alias, creating the network first.
func (d *Runtime) JoinNetwork(ctx context.Context, containerID string, l runtime.NetworkLink, priority int) error {
	if err := d.CreateNetwork(ctx, l.Network); err != nil && !cerrdefs.IsConflict(err) {
		return fmt.Errorf("create network %q: %w", l.Network, err)
	}
	_, err := d.client.NetworkConnect(ctx, l.Network, client.NetworkConnectOptions{
		Container:      containerID,
		EndpointConfig: &dockernetwork.EndpointSettings{Aliases: aliases(l.Alias), GwPriority: priority},
	})
	if err != nil {
		return fmt.Errorf("connect network %q: %w", l.Network, err)
	}
	return nil
}

func aliases(name string) []string {
	if name == "" {
		return nil
	}
	return []string{name}
}
