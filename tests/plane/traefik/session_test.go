package traefik_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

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

func TestFormerSessionsAreGone(t *testing.T) {
	db := open(t)
	auth.NewTokenStore(db) // creates the table
	former := "former-" + uuid.NewString()
	err := db.Exec(`INSERT INTO refresh_tokens (token, user_id, expires_at)
		VALUES (?, 'boss', now() + interval '1 day')`, former).Error
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenStore(db)

	var left int64
	db.Table("refresh_tokens").Where("token = ?", former).Count(&left)
	if left != 0 {
		t.Error("former session is still stored")
	}
	if _, err := tokens.ValidateRefreshToken(context.Background(), former); err == nil {
		t.Error("former session is accepted")
	}
	current, err := auth.GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := tokens.StoreRefreshToken(context.Background(), current, "boss"); err != nil {
		t.Fatal(err)
	}
	auth.NewTokenStore(db) // a restart keeps the sessions of today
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
