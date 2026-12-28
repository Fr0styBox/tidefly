package agent_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/agent"
)

// The end of an old stream must not take a reconnected worker with it.
func TestRegistryKeepsTheNewConnection(t *testing.T) {
	registry := agent.NewRegistry()
	old := registry.Register("w", nil)
	current := registry.Register("w", nil)

	if registry.Unregister(old) || !registry.IsConnected("w") {
		t.Fatal("the old connection removed the new one")
	}
	if !registry.Unregister(current) || registry.IsConnected("w") {
		t.Fatal("the current connection stayed")
	}

	registry.Register("w", nil)
	registry.Disconnect("w")
	if registry.IsConnected("w") {
		t.Fatal("still connected after disconnect")
	}
}
