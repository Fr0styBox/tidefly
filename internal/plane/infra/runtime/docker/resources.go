package docker

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	dockercontainer "github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

func (d *Runtime) UpdateResources(
	ctx context.Context,
	containerID string,
	cfg runtime.ResourceConfig,
) (*runtime.UpdateResult, error) {
	found, err := d.client.ContainerInspect(ctx, containerID, client.ContainerInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("inspect container: %w", err)
	}

	info := found.Container
	result := &runtime.UpdateResult{}
	needsRestart := false

	currentMemBytes := info.HostConfig.Memory
	newMemBytes := cfg.MemoryMB * 1024 * 1024

	if cfg.MemoryMB > 0 && currentMemBytes > 0 && newMemBytes < currentMemBytes {
		needsRestart = true
	}

	updateConfig := client.ContainerUpdateOptions{}
	resources := dockercontainer.Resources{}

	if cfg.CPUCores > 0 {
		resources.NanoCPUs = int64(cfg.CPUCores * 1e9)
		result.Applied = append(result.Applied, fmt.Sprintf("cpu=%.2f cores", cfg.CPUCores))
	} else if cfg.CPUCores == 0 {
		resources.NanoCPUs = 0
		result.Applied = append(result.Applied, unlimited("cpu", info.HostConfig.NanoCPUs))
	}

	if cfg.MemoryMB >= 0 {
		resources.Memory = newMemBytes
		if cfg.MemoryMB == 0 {
			result.Applied = append(result.Applied, unlimited("memory", currentMemBytes))
		} else {
			result.Applied = append(result.Applied, fmt.Sprintf("memory=%d MB", cfg.MemoryMB))
		}
	}

	if cfg.MemoryMB > 0 {
		switch cfg.MemorySwapMB {
		case -1:
			resources.MemorySwap = -1
			result.Applied = append(result.Applied, "swap=unlimited")
		case 0:
			resources.MemorySwap = newMemBytes
			result.Applied = append(result.Applied, "swap=disabled")
		default:
			resources.MemorySwap = cfg.MemorySwapMB * 1024 * 1024
			result.Applied = append(result.Applied, fmt.Sprintf("swap=%d MB total", cfg.MemorySwapMB))
		}
	} else if cfg.MemorySwapMB == -1 {
		resources.MemorySwap = -1
		result.Applied = append(result.Applied, "swap=unlimited")
	}

	if cfg.RestartPolicy != "" {
		updateConfig.RestartPolicy = &dockercontainer.RestartPolicy{
			Name:              dockercontainer.RestartPolicyMode(cfg.RestartPolicy),
			MaximumRetryCount: cfg.MaxRetries,
		}
		result.Applied = append(result.Applied, fmt.Sprintf("restart=%s", cfg.RestartPolicy))
	}

	if cfg.DeployStrategy != "" {
		result.Applied = append(result.Applied, fmt.Sprintf("strategy=%s", cfg.DeployStrategy))
	}
	if cfg.Autoscaling != nil && cfg.Autoscaling.Enabled {
		result.Applied = append(result.Applied, "autoscaling=on")
	}

	updateConfig.Resources = &resources

	if _, err := d.client.ContainerUpdate(ctx, containerID, updateConfig); err != nil {
		return nil, fmt.Errorf("update container resources: %w", err)
	}

	if needsRestart && info.State.Running {
		if _, err := d.client.ContainerRestart(
			ctx, containerID, client.ContainerRestartOptions{Timeout: new(10)},
		); err != nil {
			return nil, fmt.Errorf("restart container after memory reduction: %w", err)
		}
		result.RestartRequired = true
	}

	return result, nil
}

func (d *Runtime) GetResources(ctx context.Context, containerID string) (*runtime.ResourceConfig, error) {
	found, err := d.client.ContainerInspect(ctx, containerID, client.ContainerInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("inspect container: %w", err)
	}

	hc := found.Container.HostConfig
	cfg := &runtime.ResourceConfig{}

	if hc.NanoCPUs > 0 {
		cfg.CPUCores = float64(hc.NanoCPUs) / 1e9
	}
	if hc.Memory > 0 {
		cfg.MemoryMB = hc.Memory / (1024 * 1024)
	}
	if hc.MemorySwap == -1 {
		cfg.MemorySwapMB = -1
	} else if hc.MemorySwap > 0 {
		cfg.MemorySwapMB = hc.MemorySwap / (1024 * 1024)
	}
	cfg.RestartPolicy = string(hc.RestartPolicy.Name)
	cfg.MaxRetries = hc.RestartPolicy.MaximumRetryCount

	// deploy_strategy, replicas and autoscaling are enriched by the HTTP handler
	// layer from manifest.manifest_json — not from the runtime layer.
	cfg.DeployStrategy = "blue-green"
	cfg.Replicas = 1

	return cfg, nil
}

// fitCPUs lowers CPU bounds to what the host has; Docker refuses to create a
// container that asks for more.
func (d *Runtime) fitCPUs(ctx context.Context, r runtime.Resources) (cpus float64, shares int64, err error) {
	if r.CPUs == 0 && r.CPUShares == 0 {
		return 0, 0, nil
	}
	found, err := d.client.Info(ctx, client.InfoOptions{})
	if err != nil {
		return 0, 0, fmt.Errorf("docker info: %w", err)
	}
	ncpu := found.Info.NCPU
	return min(r.CPUs, float64(ncpu)), min(r.CPUShares, int64(ncpu)*1024), nil
}

// unlimited words the removal of a bound. Docker cannot lift one from a
// container that runs; the next one is created without it.
func unlimited(name string, current int64) string {
	if current > 0 {
		return name + "=unlimited after the next redeploy"
	}
	return name + "=unlimited"
}
