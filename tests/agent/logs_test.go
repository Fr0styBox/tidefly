package agent_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/agent/agent"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// sink is the stream to a plane, it keeps what the agent sends.
type sink struct {
	agentpb.AgentService_ConnectClient
	sent chan *agentpb.AgentMessage
}

func (s sink) Send(m *agentpb.AgentMessage) error {
	s.sent <- m
	return nil
}

func (s sink) next(t *testing.T) *agentpb.AgentMessage {
	t.Helper()
	select {
	case m := <-s.sent:
		return m
	case <-time.After(30 * time.Second):
		t.Fatal("the agent sends nothing")
		return nil
	}
}

func openRuntime(t *testing.T, kind string) runtime.Runtime {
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

// The logs of a container on a worker. It needs a real runtime:
//
//	TEST_RUNTIME=podman go test ./tests/agent
func TestStreamLogs(t *testing.T) {
	kind := os.Getenv("TEST_RUNTIME")
	if kind == "" {
		t.Skip("TEST_RUNTIME is not set")
	}
	client, err := agent.NewRuntimeClient(kind, os.Getenv("TEST_RUNTIME_SOCKET"))
	if err != nil {
		t.Fatal(err)
	}
	rt := openRuntime(t, kind)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	const name, network, image = "vt-agent-logs", "vt-agent-net", "docker.io/library/alpine:3"
	t.Cleanup(func() {
		ctx := context.WithoutCancel(ctx)
		_ = rt.DeleteContainer(ctx, name, true)
		_ = rt.DeleteNetwork(ctx, network)
	})
	if err := rt.PullImage(ctx, image); err != nil {
		t.Fatal(err)
	}
	if err := rt.CreateNetwork(ctx, network); err != nil {
		t.Fatal(err)
	}
	spec := runtime.ContainerSpec{
		Name: name, Image: image, Network: network,
		Args: []string{"sh", "-c", "while true; do echo from-worker; echo to-stderr >&2; sleep 1; done"},
	}
	if err := rt.CreateContainer(ctx, spec); err != nil {
		t.Fatal(err)
	}

	stream := sink{sent: make(chan *agentpb.AgentMessage, 100)}
	handler := agent.NewCommandHandler(stream, client)
	defer handler.Close()
	handle := func(id string, msg *agentpb.PlaneMessage) {
		msg.CommandId = id
		if err := handler.Handle(ctx, msg); err != nil {
			t.Fatal(err)
		}
	}
	logs := func(id, container string, follow bool) {
		handle(id, &agentpb.PlaneMessage{Payload: &agentpb.PlaneMessage_StreamLogs{
			StreamLogs: &agentpb.CmdStreamLogs{ContainerId: container, Follow: follow, TailLines: 10},
		}})
	}
	// next returns a line of the command, or false at its end.
	line := func(id string, got map[string]bool) bool {
		t.Helper()
		m := stream.next(t)
		if m.GetCommandAck().GetCommandId() == id {
			return false
		}
		l := m.GetContainerLogs()
		if l.GetCommandId() != id {
			t.Fatalf("want a line or the end of %s, got %v", id, m)
		}
		got[l.Line] = l.IsStderr
		return true
	}
	both := func(id string, got map[string]bool) {
		t.Helper()
		if stderr, ok := got["from-worker"]; !ok || stderr || !got["to-stderr"] {
			t.Errorf("%s: %v", id, got)
		}
	}

	// Following ends when the plane gives it up, not with the container.
	logs("follow", name, true)
	got := map[string]bool{}
	for len(got) < 2 {
		if !line("follow", got) {
			t.Fatalf("follow ends by itself: %v", got)
		}
	}
	both("follow", got)
	handle("stop", &agentpb.PlaneMessage{Payload: &agentpb.PlaneMessage_Runtime{
		Runtime: &agentpb.CmdRuntime{Method: remote.MethodCancel, Args: []byte("follow")},
	}})
	for line("follow", got) {
	}

	logs("tail", name, false)
	got = map[string]bool{}
	for line("tail", got) {
	}
	both("tail", got)

	logs("gone", "vt-agent-nothing", false)
	if m := stream.next(t); m.GetError().GetCommandId() != "gone" {
		t.Errorf("a missing container: %v", m)
	}
}
