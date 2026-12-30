package agent_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// worker is the stream to a worker, it keeps what the plane sends.
type worker struct {
	agentpb.AgentService_ConnectServer
	sent chan *agentpb.PlaneMessage
}

func (w worker) Send(m *agentpb.PlaneMessage) error {
	w.sent <- m
	return nil
}

func connect() (*agent.Registry, *agent.Client, *agent.WorkerConn, worker) {
	registry := agent.NewRegistry()
	w := worker{sent: make(chan *agentpb.PlaneMessage, 10)}
	conn := registry.Register("w1", w)
	return registry, agent.NewClient(registry), conn, w
}

func closed(t *testing.T, ch <-chan *agentpb.ContainerLogsResult) []string {
	t.Helper()
	var lines []string
	for {
		select {
		case l, ok := <-ch:
			if !ok {
				return lines
			}
			lines = append(lines, l.Line)
		case <-time.After(10 * time.Second):
			t.Fatal("the stream stays open")
		}
	}
}

func TestLeavingGivesUpTheLog(t *testing.T) {
	_, client, _, w := connect()
	ctx, cancel := context.WithCancel(t.Context())
	ch, err := client.StreamLogs(ctx, "w1", "c", true, 10)
	if err != nil {
		t.Fatal(err)
	}
	start := <-w.sent
	cancel()
	closed(t, ch)
	select {
	case m := <-w.sent:
		cmd := m.GetRuntime()
		if cmd.GetMethod() != remote.MethodCancel || string(cmd.GetArgs()) != start.CommandId {
			t.Errorf("sent %v", m)
		}
	case <-time.After(10 * time.Second):
		t.Error("the worker is not told")
	}
}

func TestLogEnds(t *testing.T) {
	registry, client, conn, w := connect()
	ch, err := client.StreamLogs(t.Context(), "w1", "c", false, 10)
	if err != nil {
		t.Fatal(err)
	}
	id := (<-w.sent).CommandId
	conn.PushLog(&agentpb.ContainerLogsResult{CommandId: id, Line: "one"})
	conn.EndLog(id, "no such container")
	if got := closed(t, ch); len(got) != 2 || got[0] != "one" || got[1] != "no such container" {
		t.Errorf("lines: %q", got)
	}

	// A lost connection ends what follows.
	ch, err = client.StreamLogs(t.Context(), "w1", "c", true, 10)
	if err != nil {
		t.Fatal(err)
	}
	registry.Disconnect("w1")
	closed(t, ch)
}

// Lines arrive while the browser leaves.
func TestLinesAfterTheEnd(t *testing.T) {
	_, _, conn, _ := connect()
	line := &agentpb.ContainerLogsResult{CommandId: "a", Line: "x"}
	for range 2000 {
		conn.OpenLog("a")
		var wg sync.WaitGroup
		wg.Go(func() { conn.PushLog(line) })
		wg.Go(func() { conn.EndLog("a", "") })
		wg.Wait()
	}
}
