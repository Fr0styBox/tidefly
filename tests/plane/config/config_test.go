package config_test

import (
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/platform/config"
)

func TestLoadJWTSecretLength(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("APP_SECRET_KEY", strings.Repeat("a", 32))

	for length, rejected := range map[int]bool{0: true, 31: true, 32: false} {
		t.Setenv("JWT_SECRET", strings.Repeat("b", length))

		_, err := config.Load()
		got := err != nil && strings.Contains(err.Error(), "JWT_SECRET")
		if got != rejected {
			t.Errorf("length %d: rejected = %v, want %v (%v)", length, got, rejected, err)
		}
	}
}
