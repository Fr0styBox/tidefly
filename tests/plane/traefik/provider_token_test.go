package traefik_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
)

func TestProviderNeedsItsToken(t *testing.T) {
	h := traefik.NewProvider(open(t), config.TraefikConfig{ProviderToken: "secret"}, false).Handler()
	for token, want := range map[string]int{"": http.StatusNotFound, "wrong": http.StatusNotFound, "secret": http.StatusOK} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		req.Header.Set(traefik.TokenHeader, token)
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != want {
			t.Errorf("token %q: status = %d, want %d", token, rec.Code, want)
		}
	}
}
