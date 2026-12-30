package docker

import (
	"net/netip"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	dockernetwork "github.com/moby/moby/api/types/network"
)

func mapStatus(state string) runtime.ContainerStatus {
	switch state {
	case "running":
		return runtime.StatusRunning
	case "paused":
		return runtime.StatusPaused
	case "exited":
		return runtime.StatusExited
	case "created":
		return runtime.StatusCreated
	default:
		return runtime.StatusStopped
	}
}

// address is empty for what has none, where netip would word it as invalid.
func address(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	return a.String()
}

func mapNetwork(n dockernetwork.Network) runtime.Network {
	subnets := make([]runtime.NetworkSubnet, 0)
	if n.IPAM.Config != nil {
		for _, cfg := range n.IPAM.Config {
			subnets = append(subnets, runtime.NetworkSubnet{Subnet: prefix(cfg.Subnet), Gateway: address(cfg.Gateway)})
		}
	}
	return runtime.Network{
		ID:     n.ID[:12],
		Name:   n.Name,
		Driver: n.Driver,
		Scope:  n.Scope,
		IPAM:   subnets,
		Labels: n.Labels,
	}
}

func prefix(p netip.Prefix) string {
	if !p.IsValid() {
		return ""
	}
	return p.String()
}
