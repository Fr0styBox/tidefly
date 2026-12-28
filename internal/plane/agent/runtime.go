package agent

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// Runtime is the runtime of a worker. Its calls fail while the worker is not
// connected.
func (c *Client) Runtime(workerID string, kind runtime.RuntimeType) runtime.Runtime {
	return remote.New(&caller{client: c, workerID: workerID}, kind)
}

type caller struct {
	client   *Client
	workerID string
}

func (c *caller) Call(ctx context.Context, method string, args []byte) ([]byte, error) {
	conn, err := c.client.conn(c.workerID)
	if err != nil {
		return nil, err
	}
	id := cmdID()
	answer, err := conn.await(ctx, &agentpb.PlaneMessage{
		CommandId: id,
		WorkerId:  c.workerID,
		Payload:   &agentpb.PlaneMessage_Runtime{Runtime: &agentpb.CmdRuntime{Method: method, Args: args}},
	})
	if err != nil {
		if ctx.Err() != nil {
			c.cancel(conn, id)
		}
		return nil, err
	}
	result, ok := answer.(*agentpb.RuntimeResult)
	if !ok {
		return nil, fmt.Errorf("unexpected result type %T", answer)
	}
	if result.Error != "" {
		return nil, &remote.Error{Message: result.Error, Kind: result.ErrorKind}
	}
	return result.Result, nil
}

// cancel tells the worker to give up a call nobody waits for anymore, so that
// it cannot take effect after a later one.
func (c *caller) cancel(conn *WorkerConn, id string) {
	err := conn.SendNoWait(&agentpb.PlaneMessage{
		CommandId: cmdID(),
		WorkerId:  c.workerID,
		Payload: &agentpb.PlaneMessage_Runtime{
			Runtime: &agentpb.CmdRuntime{Method: remote.MethodCancel, Args: []byte(id)},
		},
	})
	if err != nil {
		slog.Warn("agent server: cancel not sent", "worker_id", c.workerID, "error", err)
	}
}
