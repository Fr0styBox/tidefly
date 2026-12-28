package agent_test

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/agent/agent"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// The worker side of a deploy. It needs a real runtime:
//
//	TEST_RUNTIME=podman go test ./tests/agent
func TestDeploy(t *testing.T) {
	kind := os.Getenv("TEST_RUNTIME")
	if kind == "" {
		t.Skip("TEST_RUNTIME is not set")
	}
	rt, err := agent.NewRuntimeClient(kind, os.Getenv("TEST_RUNTIME_SOCKET"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	const name = "tidefly_vt-p_vt-agent"
	cmd := &agentpb.CmdDeploy{
		ProjectId:   "vt-p",
		ServiceName: "vt-agent",
		Image:       "docker.io/library/alpine:3",
		Command:     []string{"sh", "-c", "echo from-worker; sleep 600"},
		Ports:       []*agentpb.PortSpec{{ContainerPort: 80, Protocol: "tcp"}},
		Network:     "vt-agent-net",
		Labels:      map[string]string{"tidefly.service-id": "vt-1"},
		Volumes:     []*agentpb.VolumeMount{{Source: "vt-agent-data", Target: "/data"}},
	}
	t.Cleanup(func() {
		ctx := context.WithoutCancel(ctx)
		_ = rt.RemoveContainer(ctx, name, true)
		_ = runtimeOf(t, kind).DeleteNetwork(ctx, cmd.Network)
		_ = runtimeOf(t, kind).DeleteVolume(ctx, "vt-agent-data")
	})

	first, port, err := rt.Deploy(ctx, cmd)
	if err != nil || first == "" || port == 0 {
		t.Fatalf("deploy: %q, port %d, %v", first, port, err)
	}
	// A redeploy of the same service takes the place of the earlier container.
	second, port, err := rt.Deploy(ctx, cmd)
	if err != nil || second == first || port == 0 {
		t.Fatalf("redeploy: %q, port %d, %v", second, port, err)
	}

	list, err := rt.ListServiceContainers(ctx, "vt-agent")
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v, %v", list, err)
	}
	c := list[0]
	if c.Id != second || c.Name != name || c.State != "running" || c.Created == 0 ||
		!slices.ContainsFunc(c.Ports, func(p *agentpb.PortBinding) bool { return p.HostPort == port && p.ContainerPort == 80 }) {
		t.Errorf("container: %v", c)
	}

	logs, err := rt.StreamLogs(ctx, second, false, 10)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for l := range logs {
		lines = append(lines, l.Text)
	}
	if !slices.Contains(lines, "from-worker") {
		t.Errorf("logs: %q", lines)
	}

	for i, do := range []func() error{
		func() error { return rt.StopContainer(ctx, second, 1) },
		func() error { return rt.StartContainer(ctx, second) },
		func() error { return rt.RestartContainer(ctx, second) },
	} {
		if err := do(); err != nil {
			t.Errorf("step %d: %v", i, err)
		}
	}

	// Healing does not ask the registry.
	local := &agentpb.CmdDeploy{
		ProjectId: "vt-p", ServiceName: "vt-agent", Network: cmd.Network, Image: "localhost/vt-no-registry:latest",
		Labels: cmd.Labels,
	}
	if _, _, err := rt.Recreate(ctx, local); err == nil {
		t.Error("an image that is nowhere starts")
	}

	taken := &agentpb.CmdDeploy{
		ProjectId: "vt-p", ServiceName: "vt-agent", Image: cmd.Image, Network: cmd.Network,
		Labels: map[string]string{"tidefly.service-id": "vt-2"},
	}
	if _, _, err := rt.Deploy(ctx, taken); err == nil {
		t.Error("another service takes the name")
	}

	if err := rt.RemoveServiceContainers(ctx, "vt-agent"); err != nil {
		t.Error(err)
	}
	if list, _ := rt.ListServiceContainers(ctx, "vt-agent"); len(list) != 0 {
		t.Errorf("left: %v", list)
	}
}

// runtimeOf cleans up what the agent has no command for.
func runtimeOf(t *testing.T, kind string) runtime.Runtime {
	t.Helper()
	var (
		rt  runtime.Runtime
		err error
	)
	if kind == "podman" {
		rt, err = podman.New(os.Getenv("TEST_RUNTIME_SOCKET"), nil)
	} else {
		rt, err = docker.New(os.Getenv("TEST_RUNTIME_SOCKET"), nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return rt
}
