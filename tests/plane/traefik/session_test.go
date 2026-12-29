package traefik_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
)

func TestSessionCookieStaysOnItsHost(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	if got := auth.RefreshCookieName(); got != "__Host-tfy_rt" {
		t.Errorf("production cookie = %q", got)
	}
	t.Setenv("APP_ENV", "development")
	if got := auth.RefreshCookieName(); got != "tfy_rt" {
		t.Errorf("development cookie = %q", got)
	}
}

func TestCurrentSessionPassesForwardAuth(t *testing.T) {
	tokens := auth.NewTokenStore(open(t))
	current, err := auth.GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := tokens.StoreRefreshToken(context.Background(), current, "boss"); err != nil {
		t.Fatal(err)
	}
	h := traefik.ForwardAuthHandler(auth.NewJWTService("0123456789012345678901234567890123"), tokens,
		func(context.Context, string) bool { return true }, "")
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: auth.RefreshCookieName(), Value: current})
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("current session: status = %d", rec.Code)
	}
}
