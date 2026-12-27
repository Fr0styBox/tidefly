package installer_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/codifystudios/tidefly/internal/installer/pages"
)

func TestEnsureProviderToken(t *testing.T) {
	env := filepath.Join(t.TempDir(), ".env")
	var first string
	for run := range 2 {
		if err := pages.EnsureProviderToken(env); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(env)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) != len("TRAEFIK_PROVIDER_TOKEN=\n")+64 {
			t.Fatalf("run %d: env = %q", run, data)
		}
		if run > 0 && string(data) != first {
			t.Error("a second run changed the token")
		}
		first = string(data)
	}
}
