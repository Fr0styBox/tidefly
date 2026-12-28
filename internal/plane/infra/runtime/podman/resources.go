package podman

import (
	"context"
	"fmt"

	"github.com/codifystudios/podkit/api/types/container"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

const cpuPeriod = 100_000 // microseconds

func (p *Runtime) GetResources(ctx context.Context, containerID string) (*runtime.ResourceConfig, error) {
	in, err := p.inspect(ctx, containerID)
	if err != nil {
		return nil, err
	}
	// Deploy strategy, replicas and autoscaling come from the manifest.
	cfg := &runtime.ResourceConfig{DeployStrategy: "blue-green", Replicas: 1}
	h := in.HostConfig
	if h == nil {
		return cfg, nil
	}
	switch {
	case h.NanoCPUs > 0:
		cfg.CPUCores = float64(h.NanoCPUs) / 1e9
	case h.CPUQuota > 0:
		period := h.CPUPeriod
		if period == 0 {
			period = cpuPeriod
		}
		cfg.CPUCores = float64(h.CPUQuota) / float64(period)
	}
	if h.Memory > 0 {
		cfg.MemoryMB = h.Memory / (1024 * 1024)
	}
	switch {
	case h.MemorySwap == -1:
		cfg.MemorySwapMB = -1
	case h.MemorySwap > 0:
		cfg.MemorySwapMB = h.MemorySwap / (1024 * 1024)
	}
	cfg.RestartPolicy = h.RestartPolicy.Name
	cfg.MaxRetries = int(h.RestartPolicy.MaximumRetryCount)
	return cfg, nil
}

func (p *Runtime) UpdateResources(
	ctx context.Context, containerID string, cfg runtime.ResourceConfig,
) (*runtime.UpdateResult, error) {
	current, err := p.GetResources(ctx, containerID)
	if err != nil {
		return nil, err
	}
	result := &runtime.UpdateResult{}
	limits := &container.ResourceLimits{}

	if cfg.CPUCores > 0 {
		limits.CPU = &container.CPUResources{
			Period: new(uint64(cpuPeriod)), Quota: new(int64(cfg.CPUCores * cpuPeriod)),
		}
		result.Applied = append(result.Applied, fmt.Sprintf("cpu=%.2f cores", cfg.CPUCores))
	}

	bytes := cfg.MemoryMB * 1024 * 1024
	switch {
	case cfg.MemoryMB == 0:
		limits.Memory = &container.MemoryResources{Limit: new(int64(-1))}
		result.Applied = append(result.Applied, "memory=unlimited")
	case cfg.MemoryMB > 0:
		limits.Memory = &container.MemoryResources{Limit: &bytes}
		result.Applied = append(result.Applied, fmt.Sprintf("memory=%d MB", cfg.MemoryMB))
		switch cfg.MemorySwapMB {
		case -1:
			limits.Memory.Swap = new(int64(-1))
			result.Applied = append(result.Applied, "swap=unlimited")
		case 0:
			limits.Memory.Swap = &bytes
			result.Applied = append(result.Applied, "swap=disabled")
		default:
			limits.Memory.Swap = new(cfg.MemorySwapMB * 1024 * 1024)
			result.Applied = append(result.Applied, fmt.Sprintf("swap=%d MB total", cfg.MemorySwapMB))
		}
	}

	opts := container.UpdateOptions{Resources: limits}
	if cfg.RestartPolicy != "" {
		opts.RestartPolicy = cfg.RestartPolicy
		if cfg.RestartPolicy == "on-failure" && cfg.MaxRetries > 0 {
			opts.RestartRetries = new(uint64(cfg.MaxRetries))
		}
		result.Applied = append(result.Applied, "restart="+cfg.RestartPolicy)
	}
	if cfg.DeployStrategy != "" {
		result.Applied = append(result.Applied, "strategy="+cfg.DeployStrategy)
	}
	if cfg.Autoscaling != nil && cfg.Autoscaling.Enabled {
		result.Applied = append(result.Applied, "autoscaling=on")
	}

	if err := p.c.ContainerUpdate(ctx, containerID, opts); err != nil {
		return nil, fmt.Errorf("podman update resources: %w", err)
	}

	// A running process keeps what it has until it starts again.
	if cfg.MemoryMB > 0 && current.MemoryMB > 0 && cfg.MemoryMB < current.MemoryMB {
		in, err := p.inspect(ctx, containerID)
		if err != nil {
			return nil, err
		}
		if in.State != nil && in.State.Running {
			if err := p.RestartContainer(ctx, containerID, runtime.StopOptions{Timeout: new(10)}); err != nil {
				return nil, err
			}
			result.RestartRequired = true
		}
	}
	return result, nil
}

// resourceLimits is the OCI form of the bounds of a new container.
func resourceLimits(r runtime.Resources) *container.ResourceLimits {
	var memory container.MemoryResources
	var cpu container.CPUResources
	if r.Memory > 0 {
		memory.Limit = &r.Memory
	}
	if r.MemoryReservation > 0 {
		memory.Reservation = &r.MemoryReservation
	}
	if r.CPUs > 0 {
		cpu.Quota, cpu.Period = new(int64(r.CPUs*cpuPeriod)), new(uint64(cpuPeriod))
	}
	if r.CPUShares > 0 {
		cpu.Shares = new(uint64(r.CPUShares))
	}
	out := &container.ResourceLimits{}
	if memory != (container.MemoryResources{}) {
		out.Memory = &memory
	}
	if cpu != (container.CPUResources{}) {
		out.CPU = &cpu
	}
	if out.Memory == nil && out.CPU == nil {
		return nil
	}
	return out
}
