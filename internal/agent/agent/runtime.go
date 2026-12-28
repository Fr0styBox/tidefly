package agent

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

const (
	labelServiceName = "tidefly.service_name"
	defaultNetwork   = "tidefly_proxy"
	stopSeconds      = 10
)

type LogLine struct {
	Text     string
	IsStderr bool
}

// RuntimeClient turns the commands of the plane into calls on the runtime of
// the worker.
type RuntimeClient struct {
	rt runtime.Runtime
}

// NewRuntimeClient connects to the runtime. An empty socket means the usual one.
func NewRuntimeClient(runtimeType, socketPath string) (*RuntimeClient, error) {
	var (
		rt  runtime.Runtime
		err error
	)
	switch runtime.RuntimeType(runtimeType) {
	case runtime.RuntimeDocker:
		rt, err = docker.New(socketPath, nil)
	case runtime.RuntimePodman:
		rt, err = podman.New(socketPath, nil)
	default:
		return nil, fmt.Errorf("unknown runtime %q: use docker or podman", runtimeType)
	}
	if err != nil {
		return nil, err
	}
	return &RuntimeClient{rt: rt}, nil
}

// ensureNetwork creates the network unless the worker has it. A worker does not
// share the networks of the plane.
func (r *RuntimeClient) ensureNetwork(ctx context.Context, name string) error {
	if _, err := r.rt.GetNetwork(ctx, name); err == nil {
		return nil
	}
	return r.rt.CreateNetwork(ctx, name)
}

func (r *RuntimeClient) ListContainers(ctx context.Context) ([]*agentpb.Container, error) {
	list, err := r.rt.ListContainers(ctx, true)
	if err != nil {
		return nil, err
	}
	result := make([]*agentpb.Container, 0, len(list))
	for _, c := range list {
		ports := make([]*agentpb.PortBinding, 0, len(c.Ports))
		for _, p := range c.Ports {
			ports = append(ports, &agentpb.PortBinding{
				HostIp:        p.HostIP,
				HostPort:      int32(p.HostPort),
				ContainerPort: int32(p.ContainerPort),
				Protocol:      p.Protocol,
			})
		}
		result = append(result, &agentpb.Container{
			Id:      c.ID,
			Name:    c.Name,
			Image:   c.Image,
			Status:  c.State,
			State:   c.State,
			Created: c.Created.UnixMilli(),
			Labels:  c.Labels,
			Ports:   ports,
		})
	}
	return result, nil
}

// ListServiceContainers returns all containers belonging to a service
// identified by the tidefly.service_name label.
func (r *RuntimeClient) ListServiceContainers(ctx context.Context, serviceName string) ([]*agentpb.Container, error) {
	all, err := r.ListContainers(ctx)
	if err != nil {
		return nil, err
	}
	var result []*agentpb.Container
	for _, ct := range all {
		if ct.Labels[labelServiceName] == serviceName {
			result = append(result, ct)
		}
	}
	return result, nil
}

// RemoveServiceContainers stops and removes all containers for a service.
func (r *RuntimeClient) RemoveServiceContainers(ctx context.Context, serviceName string) error {
	list, err := r.ListServiceContainers(ctx, serviceName)
	if err != nil {
		return err
	}
	for _, ct := range list {
		_ = r.RemoveNamedContainer(ctx, ct.Id)
	}
	return nil
}

// RemoveNamedContainer stops and removes a single container by name or ID.
func (r *RuntimeClient) RemoveNamedContainer(ctx context.Context, name string) error {
	_ = r.StopContainer(ctx, name, stopSeconds)
	return r.rt.DeleteContainer(ctx, name, true)
}

func (r *RuntimeClient) StartContainer(ctx context.Context, containerID string) error {
	return r.rt.StartContainer(ctx, containerID)
}

func (r *RuntimeClient) StopContainer(ctx context.Context, containerID string, timeoutSec int32) error {
	t := int(timeoutSec)
	if t == 0 {
		t = stopSeconds
	}
	return r.rt.StopContainer(ctx, containerID, runtime.StopOptions{Timeout: &t})
}

func (r *RuntimeClient) RestartContainer(ctx context.Context, containerID string) error {
	return r.rt.RestartContainer(ctx, containerID, runtime.StopOptions{Timeout: new(stopSeconds)})
}

func (r *RuntimeClient) RemoveContainer(ctx context.Context, containerID string, force bool) error {
	return r.rt.DeleteContainer(ctx, containerID, force)
}

func (r *RuntimeClient) StreamLogs(
	ctx context.Context,
	containerID string,
	follow bool,
	tailLines int32,
) (<-chan LogLine, error) {
	tail := "50"
	if tailLines > 0 {
		tail = strconv.Itoa(int(tailLines))
	}
	reader, err := r.rt.ContainerLogs(ctx, containerID, runtime.LogOptions{Follow: follow, Tail: tail})
	if err != nil {
		return nil, err
	}
	ch := make(chan LogLine, 100)
	go func() {
		defer close(ch)
		defer func() { _ = reader.Close() }()
		// Every line comes with 8 bytes of header: the stream and the length.
		header := make([]byte, 8)
		for {
			if _, err := io.ReadFull(reader, header); err != nil {
				return
			}
			payload := make([]byte, binary.BigEndian.Uint32(header[4:]))
			if _, err := io.ReadFull(reader, payload); err != nil {
				return
			}
			select {
			case ch <- LogLine{Text: strings.TrimRight(string(payload), "\n"), IsStderr: header[0] == 2}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

// Refresh pulls the image even if it is there, as a tag such as latest may have
// moved. It comes before anything is removed.
func (r *RuntimeClient) Refresh(ctx context.Context, image string) error {
	if err := r.rt.RefreshImage(ctx, image); err != nil {
		return fmt.Errorf("pull image %s: %w", image, err)
	}
	return nil
}

// Deploy brings a service up with the newest image of its tag.
func (r *RuntimeClient) Deploy(ctx context.Context, cmd *agentpb.CmdDeploy) (string, int32, error) {
	if err := r.Refresh(ctx, cmd.Image); err != nil {
		return "", 0, err
	}
	return r.Recreate(ctx, cmd)
}

// Recreate replaces the container of a service with the image the worker has,
// and returns its ID and the host port of its first port. Healing and scaling
// must not wait for a registry nor change the version.
func (r *RuntimeClient) Recreate(ctx context.Context, cmd *agentpb.CmdDeploy) (string, int32, error) {
	spec := containerSpec(cmd)
	if err := r.ensureNetwork(ctx, spec.Network); err != nil {
		return "", 0, fmt.Errorf("ensure network %q: %w", spec.Network, err)
	}
	if err := r.rt.CreateContainer(ctx, spec); err != nil {
		return "", 0, err
	}
	details, err := r.rt.GetContainer(ctx, spec.Name)
	if err != nil {
		return "", 0, fmt.Errorf("inspect %q: %w", spec.Name, err)
	}
	return details.ID, assignedPort(details, spec.Ports), nil
}

func containerSpec(cmd *agentpb.CmdDeploy) runtime.ContainerSpec {
	labels := map[string]string{
		"tidefly.project_id": cmd.ProjectId,
		labelServiceName:     cmd.ServiceName,
		"tidefly.managed":    runtime.LabelTrue,
	}
	for k, v := range cmd.Labels {
		labels[k] = v
	}
	spec := runtime.ContainerSpec{
		Name:    fmt.Sprintf("tidefly_%s_%s", cmd.ProjectId, cmd.ServiceName),
		Image:   cmd.Image,
		Env:     cmd.Env,
		Args:    cmd.Command,
		Labels:  labels,
		Restart: cmd.RestartPolicy,
		Network: cmd.Network,
	}
	if spec.Network == "" {
		spec.Network = defaultNetwork
	}
	// Always published: the proxy reaches a worker only over a host port. An
	// empty one is picked by the runtime.
	for _, p := range cmd.Ports {
		host := ""
		if p.HostPort > 0 {
			host = strconv.Itoa(int(p.HostPort))
		}
		spec.Ports = append(spec.Ports, runtime.PortBinding{
			HostPort: host, ContainerPort: int(p.ContainerPort), Protocol: p.Protocol,
			// A plane may reach the worker over IPv6.
			DualStack: true,
		})
	}
	for _, v := range cmd.Volumes {
		spec.Volumes = append(spec.Volumes, runtime.VolumeMount{Name: v.Source, Mount: v.Target, ReadOnly: v.ReadOnly})
	}
	if h := cmd.Healthcheck; h != nil {
		ms := func(v int64) time.Duration { return time.Duration(v) * time.Millisecond }
		spec.Healthcheck = &runtime.Healthcheck{
			Test:        h.Test,
			Interval:    ms(h.IntervalMs),
			Timeout:     ms(h.TimeoutMs),
			Retries:     int(h.Retries),
			StartPeriod: ms(h.StartPeriodMs),
		}
	}
	if l := cmd.Limits; l != nil {
		spec.Resources = runtime.Resources{Memory: l.MemoryBytes, CPUShares: int64(l.CpuShares)}
	}
	return spec
}

func assignedPort(d *runtime.ContainerDetails, wanted []runtime.PortBinding) int32 {
	if len(wanted) == 0 {
		return 0
	}
	for _, p := range d.Ports {
		if int(p.ContainerPort) == wanted[0].ContainerPort && p.HostPort > 0 {
			return int32(p.HostPort)
		}
	}
	return 0
}
