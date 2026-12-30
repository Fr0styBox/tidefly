package runtime_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
)

type chattyRuntime struct{ runtime.Runtime }

func (chattyRuntime) ContainerLogs(context.Context, string, runtime.LogOptions) (io.ReadCloser, error) {
	log := strings.Repeat("old line\n", 1<<20) + "last line\n"
	return io.NopCloser(strings.NewReader(log)), nil
}

func TestRemoteLogsFitAMessage(t *testing.T) {
	rt := remote.New(newLoopback(chattyRuntime{}), runtime.RuntimeDocker)
	logs, err := rt.ContainerLogs(t.Context(), "id", runtime.LogOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(logs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "old line\n") || !strings.HasSuffix(string(data), "last line\n") {
		t.Fatalf("want whole lines up to the newest, got %d bytes", len(data))
	}
}
