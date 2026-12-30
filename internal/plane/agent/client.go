package agent

import (
	"fmt"

	"github.com/google/uuid"
)

// Client reaches the connected workers.
type Client struct {
	registry *Registry
}

func NewClient(registry *Registry) *Client {
	return &Client{registry: registry}
}

func (c *Client) conn(workerID string) (*WorkerConn, error) {
	conn, ok := c.registry.Get(workerID)
	if !ok {
		return nil, fmt.Errorf("worker %s is not connected", workerID)
	}
	return conn, nil
}

func cmdID() string { return uuid.New().String() }

func (c *Client) IsConnected(workerID string) bool {
	return c.registry.IsConnected(workerID)
}

func (c *Client) Disconnect(workerID string) { c.registry.Disconnect(workerID) }
