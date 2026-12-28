package agent

import (
	"context"
	"fmt"
	"sync"
	"time"

	proto "github.com/codifystudios/tidefly/internal/proto"
	"google.golang.org/grpc/keepalive"
)

const commandTimeout = 30 * time.Second

// WorkerConn represents an active worker connection.
// It holds the stream and pending command futures.
type WorkerConn struct {
	workerID string
	stream   proto.AgentService_ConnectServer
	// A stream takes one sender at a time.
	sending sync.Mutex
	done    chan struct{}

	mu      sync.Mutex
	pending map[string]*pendingCmd                     // commandID → pending
	logs    map[string]chan *proto.ContainerLogsResult // commandID → log channel
}

type pendingCmd struct {
	result chan any
	err    chan error
}

func newWorkerConn(workerID string, stream proto.AgentService_ConnectServer) *WorkerConn {
	return &WorkerConn{
		workerID: workerID,
		stream:   stream,
		done:     make(chan struct{}),
		pending:  make(map[string]*pendingCmd),
		logs:     make(map[string]chan *proto.ContainerLogsResult),
	}
}

// Send sends a command to the worker and waits for a result.
// Returns the result or an error if the worker doesn't respond within timeout.
func (c *WorkerConn) Send(msg *proto.PlaneMessage) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	return c.await(ctx, msg)
}

// await sends a command and waits for its result as long as ctx allows.
func (c *WorkerConn) await(ctx context.Context, msg *proto.PlaneMessage) (any, error) {
	p := &pendingCmd{
		result: make(chan any, 1),
		err:    make(chan error, 1),
	}

	c.mu.Lock()
	c.pending[msg.CommandId] = p
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.pending, msg.CommandId)
		c.mu.Unlock()
	}()

	if err := c.SendNoWait(msg); err != nil {
		return nil, fmt.Errorf("send command: %w", err)
	}

	select {
	case result := <-p.result:
		return result, nil
	case err := <-p.err:
		return nil, err
	case <-ctx.Done():
		return nil, fmt.Errorf("command %s: %w", msg.CommandId, ctx.Err())
	case <-c.done:
		return nil, fmt.Errorf("worker disconnected")
	}
}

// SendNoWait sends a command and returns immediately (fire and forget).
func (c *WorkerConn) SendNoWait(msg *proto.PlaneMessage) error {
	c.sending.Lock()
	defer c.sending.Unlock()
	return c.stream.Send(msg)
}

// StreamLogs opens a log channel for a command and returns it.
// Caller must close the returned channel when done.
func (c *WorkerConn) StreamLogs(commandID string) chan *proto.ContainerLogsResult {
	ch := make(chan *proto.ContainerLogsResult, 100)
	c.mu.Lock()
	c.logs[commandID] = ch
	c.mu.Unlock()
	return ch
}

// CloseLogStream removes and closes a log channel.
func (c *WorkerConn) CloseLogStream(commandID string) {
	c.mu.Lock()
	if ch, ok := c.logs[commandID]; ok {
		close(ch)
		delete(c.logs, commandID)
	}
	c.mu.Unlock()
}

// resolveAck resolves a pending command with an ack (no result payload).
func (c *WorkerConn) resolveAck(commandID string, accepted bool, reason string) {
	c.mu.Lock()
	p, ok := c.pending[commandID]
	c.mu.Unlock()
	if !ok {
		return
	}
	if accepted {
		p.result <- struct{}{}
	} else {
		p.err <- fmt.Errorf("worker rejected command: %s", reason)
	}
}

// resolveResult resolves a pending command with a typed result.
func (c *WorkerConn) resolveResult(commandID string, result any) {
	c.mu.Lock()
	p, ok := c.pending[commandID]
	c.mu.Unlock()
	if !ok {
		return
	}
	p.result <- result
}

// pushLog forwards a log line to the appropriate log channel.
func (c *WorkerConn) pushLog(log *proto.ContainerLogsResult) {
	c.mu.Lock()
	ch, ok := c.logs[log.CommandId]
	c.mu.Unlock()
	if !ok {
		return
	}
	select {
	case ch <- log:
	default:
		// channel full — drop line (backpressure)
	}
}

// ── Registry ──────────────────────────────────────────────────────────────────

// Registry holds all active WorkerConn instances.
// Thread-safe — used by other manifest to send commands to workers.
type Registry struct {
	mu      sync.RWMutex
	workers map[string]*WorkerConn
}

func NewRegistry() *Registry {
	return &Registry{
		workers: make(map[string]*WorkerConn),
	}
}

// Register adds a worker connection to the registry. It ends the one before.
func (r *Registry) Register(workerID string, stream proto.AgentService_ConnectServer) *WorkerConn {
	conn := newWorkerConn(workerID, stream)
	r.mu.Lock()
	defer r.mu.Unlock()
	if old, ok := r.workers[workerID]; ok {
		close(old.done)
	}
	r.workers[workerID] = conn
	return conn
}

// Unregister removes a connection, unless the worker has a newer one by now.
// It reports whether the worker is left without any.
func (r *Registry) Unregister(conn *WorkerConn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.workers[conn.workerID] != conn {
		return false
	}
	close(conn.done)
	delete(r.workers, conn.workerID)
	return true
}

// Disconnect ends the connection of a worker.
func (r *Registry) Disconnect(workerID string) {
	if conn, ok := r.Get(workerID); ok {
		r.Unregister(conn)
	}
}

// Get returns the WorkerConn for a worker, or nil if not connected.
func (r *Registry) Get(workerID string) (*WorkerConn, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	conn, ok := r.workers[workerID]
	return conn, ok
}

// IsConnected returns true if the worker has an active stream.
func (r *Registry) IsConnected(workerID string) bool {
	_, ok := r.Get(workerID)
	return ok
}

// ConnectedWorkers returns all currently connected worker IDs.
func (r *Registry) ConnectedWorkers() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.workers))
	for id := range r.workers {
		ids = append(ids, id)
	}
	return ids
}

// ── keepalive config ──────────────────────────────────────────────────────────

func keepaliveParams() keepalive.ServerParameters {
	return keepalive.ServerParameters{
		MaxConnectionIdle: 5 * time.Minute,
		Time:              30 * time.Second,
		Timeout:           10 * time.Second,
	}
}

func keepalivePolicy() keepalive.EnforcementPolicy {
	return keepalive.EnforcementPolicy{
		MinTime:             10 * time.Second,
		PermitWithoutStream: true,
	}
}
