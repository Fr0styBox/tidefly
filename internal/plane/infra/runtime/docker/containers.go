package docker

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	dockermount "github.com/docker/docker/api/types/mount"
	dockernetwork "github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func (d *Runtime) ListContainers(ctx context.Context, all bool) ([]runtime.Container, error) {
	list, err := d.client.ContainerList(ctx, container.ListOptions{All: all})
	if err != nil {
		return nil, fmt.Errorf("docker list containers: %w", err)
	}
	result := make([]runtime.Container, 0, len(list))
	for _, c := range list {
		if c.Labels[runtime.LabelInternal] == runtime.LabelTrue {
			continue
		}
		name := ""
		if len(c.Names) > 0 {
			name = c.Names[0][1:]
		}
		ports := make([]runtime.Port, 0, len(c.Ports))
		for _, p := range c.Ports {
			ports = append(
				ports, runtime.Port{
					HostIP:        p.IP,
					HostPort:      p.PublicPort,
					ContainerPort: p.PrivatePort,
					Protocol:      p.Type,
				},
			)
		}
		mounts := make([]runtime.Mount, 0, len(c.Mounts))
		for _, m := range c.Mounts {
			mounts = append(
				mounts, runtime.Mount{
					Volume:      m.Name,
					Source:      m.Name,
					Destination: m.Destination,
					Mode:        m.Mode,
					RW:          m.RW,
				},
			)
		}
		networks := make([]string, 0, len(c.NetworkSettings.Networks))
		for n := range c.NetworkSettings.Networks {
			networks = append(networks, n)
		}
		result = append(
			result, runtime.Container{
				ID:       c.ID[:12],
				Name:     name,
				Image:    c.Image,
				Status:   mapStatus(c.State),
				State:    c.State,
				Created:  time.Unix(c.Created, 0),
				Ports:    ports,
				Labels:   c.Labels,
				Mounts:   mounts,
				Networks: networks,
			},
		)
	}
	return result, nil
}

func (d *Runtime) GetContainer(ctx context.Context, id string) (*runtime.ContainerDetails, error) {
	inspect, err := d.client.ContainerInspect(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("docker inspect container: %w", err)
	}
	created, _ := time.Parse(time.RFC3339Nano, inspect.Created)
	name := inspect.Name
	if len(name) > 0 && name[0] == '/' {
		name = name[1:]
	}
	ports := make([]runtime.Port, 0)
	for containerPort, bindings := range (map[nat.Port][]nat.PortBinding)(inspect.NetworkSettings.Ports) {
		for _, b := range bindings {
			p, err := strconv.ParseUint(b.HostPort, 10, 16)
			if err != nil {
				continue
			}
			ports = append(
				ports, runtime.Port{
					HostIP:        b.HostIP,
					HostPort:      uint16(p),
					ContainerPort: uint16(containerPort.Int()),
					Protocol:      containerPort.Proto(),
				},
			)
		}
	}
	mounts := make([]runtime.Mount, len(inspect.Mounts))
	for i, m := range inspect.Mounts {
		mounts[i] = runtime.Mount{Volume: m.Name, Source: m.Source, Destination: m.Destination, Mode: m.Mode, RW: m.RW}
	}
	networks := make([]string, 0, len(inspect.NetworkSettings.Networks))
	for n := range inspect.NetworkSettings.Networks {
		networks = append(networks, n)
	}
	health := ""
	if inspect.State.Health != nil {
		health = string(inspect.State.Health.Status)
	}
	return &runtime.ContainerDetails{
		Health:   health,
		ExitCode: inspect.State.ExitCode,
		Container: runtime.Container{
			ID:      inspect.ID[:12],
			Name:    name,
			Image:   inspect.Config.Image,
			Status:  mapStatus(inspect.State.Status),
			State:   inspect.State.Status,
			Created: created,
			Ports:   ports,
			Labels:  inspect.Config.Labels,
		},
		Command:       inspect.Path,
		Entrypoint:    inspect.Config.Entrypoint,
		Env:           inspect.Config.Env,
		Mounts:        mounts,
		Networks:      networks,
		RestartPolicy: string(inspect.HostConfig.RestartPolicy.Name),
	}, nil
}

// PullImage fetches the image unless it is there already.
func (d *Runtime) PullImage(ctx context.Context, ref string) error {
	if _, err := d.client.ImageInspect(ctx, ref); err == nil {
		return nil
	}
	return d.RefreshImage(ctx, ref)
}

// RefreshImage asks the registry even if the image is there.
func (d *Runtime) RefreshImage(ctx context.Context, ref string) error {
	reader, err := d.client.ImagePull(ctx, ref, image.PullOptions{})
	if err != nil {
		return fmt.Errorf("docker pull image %q: %w", ref, err)
	}
	defer func() { _ = reader.Close() }()
	// Errors after the start of a pull only show in its output.
	if err := pullError(reader); err != nil {
		return fmt.Errorf("docker pull image %q: %w", ref, err)
	}
	return nil
}

// CreateContainer creates and immediately starts a container from a ContainerSpec.
func (d *Runtime) CreateContainer(ctx context.Context, spec runtime.ContainerSpec) error {
	if err := d.PullImage(ctx, spec.Image); err != nil {
		return err
	}

	if err := runtime.MakeRoom(ctx, d, spec); err != nil {
		return err
	}

	// Port bindings
	portBindings := nat.PortMap{}
	exposedPorts := nat.PortSet{}
	for _, p := range spec.Ports {
		proto := p.Protocol
		if proto == "" {
			proto = "tcp"
		}
		cp := nat.Port(fmt.Sprintf("%d/%s", p.ContainerPort, proto))
		host := "0.0.0.0"
		if p.DualStack {
			host = ""
		}
		portBindings[cp] = []nat.PortBinding{{HostIP: host, HostPort: p.HostPort}}
		exposedPorts[cp] = struct{}{}
	}

	// Volume mounts
	mounts := make([]dockermount.Mount, 0, len(spec.Volumes))
	for _, v := range spec.Volumes {
		mounts = append(
			mounts, dockermount.Mount{
				Type:     dockermount.TypeVolume,
				Source:   v.Name,
				Target:   v.Mount,
				ReadOnly: v.ReadOnly,
			},
		)
	}

	// Healthcheck
	var hc *container.HealthConfig
	if spec.Healthcheck != nil {
		hc = &container.HealthConfig{
			Test:        spec.Healthcheck.Test,
			Interval:    spec.Healthcheck.Interval,
			Timeout:     spec.Healthcheck.Timeout,
			Retries:     spec.Healthcheck.Retries,
			StartPeriod: spec.Healthcheck.StartPeriod,
		}
	}

	// Restart policy
	restart := spec.Restart
	if restart == "" {
		restart = "unless-stopped"
	}

	// Optional shell command
	var cmd []string
	if spec.Command != "" {
		cmd = []string{"sh", "-c", spec.Command}
	}
	if len(spec.Args) > 0 {
		cmd = spec.Args
	}

	cpus, shares, err := d.fitCPUs(ctx, spec.Resources)
	if err != nil {
		return err
	}

	resp, err := d.client.ContainerCreate(
		ctx,
		&container.Config{
			Image:        spec.Image,
			Env:          spec.Env,
			Labels:       spec.Labels,
			ExposedPorts: exposedPorts,
			Healthcheck:  hc,
			Cmd:          cmd,
		},
		&container.HostConfig{
			Resources: container.Resources{
				Memory:            spec.Resources.Memory,
				MemoryReservation: spec.Resources.MemoryReservation,
				NanoCPUs:          int64(cpus * 1e9),
				CPUShares:         shares,
			},
			PortBindings:  portBindings,
			Mounts:        mounts,
			RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyMode(restart)},
			NetworkMode:   container.NetworkMode(spec.Network),
		},
		&dockernetwork.NetworkingConfig{
			EndpointsConfig: map[string]*dockernetwork.EndpointSettings{
				spec.Network: {Aliases: aliases(spec.Alias)},
			},
		},
		nil,
		spec.Name,
	)
	if err != nil {
		return fmt.Errorf("docker create container %q: %w", spec.Name, err)
	}

	started := false
	defer func() {
		// A container that did not come up would be in the way of the next try.
		if !started {
			_ = d.client.ContainerRemove(context.WithoutCancel(ctx), resp.ID, container.RemoveOptions{Force: true})
		}
	}()

	// A name that several networks know is looked up in the one with the highest
	// priority first (Docker 28). The stack comes before project and proxy.
	if spec.Link != nil {
		if err := d.JoinNetwork(ctx, resp.ID, *spec.Link, 1); err != nil {
			return err
		}
	}
	if spec.Expose != nil {
		if err := d.JoinNetwork(ctx, resp.ID, *spec.Expose, 0); err != nil {
			return err
		}
	}

	if err := d.client.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("docker start container %q: %w", spec.Name, err)
	}
	started = true
	return nil
}

func (d *Runtime) StartContainer(ctx context.Context, id string) error {
	return d.client.ContainerStart(ctx, id, container.StartOptions{})
}

func (d *Runtime) StopContainer(ctx context.Context, id string, opts runtime.StopOptions) error {
	return d.client.ContainerStop(ctx, id, container.StopOptions{Timeout: opts.Timeout})
}

func (d *Runtime) RestartContainer(ctx context.Context, id string, opts runtime.StopOptions) error {
	return d.client.ContainerRestart(ctx, id, container.StopOptions{Timeout: opts.Timeout})
}

func (d *Runtime) DeleteContainer(ctx context.Context, id string, force bool) error {
	// A forced removal reports no stop, only the death of what still ran.
	if force {
		if in, err := d.client.ContainerInspect(ctx, id); err == nil && in.State != nil && in.State.Running {
			d.asked.Mark(in.ID)
		}
	}
	return d.client.ContainerRemove(ctx, id, container.RemoveOptions{Force: force})
}

func (d *Runtime) ContainerLogs(ctx context.Context, id string, opts runtime.LogOptions) (io.ReadCloser, error) {
	return d.client.ContainerLogs(
		ctx, id, container.LogsOptions{
			ShowStdout: true, ShowStderr: true,
			Follow: opts.Follow, Tail: opts.Tail, Since: opts.Since, Timestamps: opts.Timestamps,
		},
	)
}

// RenameContainer renames a container by ID or name.
func (d *Runtime) RenameContainer(ctx context.Context, id, newName string) error {
	if err := d.client.ContainerRename(ctx, id, newName); err != nil {
		return fmt.Errorf("docker rename container %q → %q: %w", id, newName, err)
	}
	return nil
}
