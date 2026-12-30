package agent_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/codifystudios/tidefly/internal/agent/config"
)

// A restarted container still has the token it registered with.
func TestUsedTokenDoesNotRegisterAgain(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.Plane.CertFile = filepath.Join(dir, "client.crt")
	cfg.Plane.KeyFile = filepath.Join(dir, "client.key")
	cfg.Plane.CAFile = filepath.Join(dir, "ca.crt")
	cfg.Plane.Token = "first"

	if _, ok := cfg.Registration(); ok {
		t.Fatal("registered without certificates")
	}
	for _, file := range []string{cfg.Plane.CertFile, cfg.Plane.KeyFile, cfg.Plane.CAFile} {
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := cfg.SaveRegistration("worker-1"); err != nil {
		t.Fatal(err)
	}

	for _, token := range []string{"first", ""} {
		cfg.Plane.Token = token
		if id, ok := cfg.Registration(); !ok || id != "worker-1" {
			t.Errorf("token %q: %q, %t", token, id, ok)
		}
	}
	cfg.Plane.Token = "second"
	if _, ok := cfg.Registration(); ok {
		t.Error("a new token is ignored")
	}
}
