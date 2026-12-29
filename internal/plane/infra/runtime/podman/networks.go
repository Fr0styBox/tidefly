package podman

import (
	"context"
	"fmt"

	"github.com/codifystudios/podkit/api/types/network"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

const (
	labelManaged  = "tidefly-plane.managed"
	labelInternal = "tidefly-plane.internal"
)

func (p *Runtime) ListNetworks(ctx context.Context) ([]runtime.Network, error) {
	list, err := p.c.NetworkList(ctx, network.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("podman list networks: %w", err)
	}
	result := make([]runtime.Network, 0, len(list))
	for _, n := range list {
		if n.Labels[labelInternal] == "true" || n.Labels[labelManaged] != "true" {
			continue
		}
		result = append(result, mapNetwork(n))
	}
	return result, nil
}

func (p *Runtime) GetNetwork(ctx context.Context, id string) (*runtime.Network, error) {
	n, err := p.c.NetworkInspect(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("podman inspect network %q: %w", id, err)
	}
	return new(mapNetwork(n.Network)), nil
}

// CreateNetwork creates the network unless it is there already. It is closed to
// all other networks, also by address, as a Docker network is.
func (p *Runtime) CreateNetwork(ctx context.Context, name string) error {
	_, err := p.c.NetworkCreate(ctx, network.CreateOptions{
		Name: name, Driver: "bridge", Labels: map[string]string{labelManaged: "true"}, IgnoreIfExists: true,
		Options: map[string]string{"isolate": "strict"},
	})
	if err != nil {
		return fmt.Errorf("podman create network %q: %w", name, err)
	}
	return nil
}

func (p *Runtime) DeleteNetwork(ctx context.Context, id string) error {
	if err := p.c.NetworkRemove(ctx, id, network.RemoveOptions{}); err != nil {
		return fmt.Errorf("podman delete network %q: %w", id, err)
	}
	return nil
}

func (p *Runtime) ConnectNetwork(ctx context.Context, containerID, networkName string) error {
	if err := p.c.NetworkConnect(ctx, networkName, containerID, network.ConnectOptions{}); err != nil {
		return fmt.Errorf("podman connect network %q: %w", networkName, err)
	}
	return nil
}

func (p *Runtime) DisconnectNetwork(ctx context.Context, containerID, networkName string) error {
	err := p.c.NetworkDisconnect(ctx, networkName, containerID, network.DisconnectOptions{Force: true})
	if err != nil {
		return fmt.Errorf("podman disconnect network %q: %w", networkName, err)
	}
	return nil
}

// JoinNetwork connects a container under an alias, creating the network first.
// Podman has no priority between networks.
func (p *Runtime) JoinNetwork(ctx context.Context, containerID string, l runtime.NetworkLink, _ int) error {
	if err := p.CreateNetwork(ctx, l.Network); err != nil {
		return err
	}
	opts := network.ConnectOptions{Aliases: aliases(l.Alias).Aliases}
	if err := p.c.NetworkConnect(ctx, l.Network, containerID, opts); err != nil {
		return fmt.Errorf("podman connect network %q: %w", l.Network, err)
	}
	return nil
}

func mapNetwork(n network.Network) runtime.Network {
	subnets := make([]runtime.NetworkSubnet, 0, len(n.Subnets))
	for _, s := range n.Subnets {
		subnets = append(subnets, runtime.NetworkSubnet{Subnet: s.Subnet, Gateway: s.Gateway})
	}
	labels := n.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	return runtime.Network{
		ID: shortID(n.ID), Name: n.Name, Driver: n.Driver, Scope: "local", IPAM: subnets, Labels: labels,
	}
}
