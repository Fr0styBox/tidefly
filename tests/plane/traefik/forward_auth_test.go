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

func TestForwardAuthIsForAdministrators(t *testing.T) {
	const secret = "0123456789012345678901234567890123"
	jwtSvc, tokens := auth.NewJWTService(secret), auth.NewTokenStore(open(t))
	isAdmin := func(_ context.Context, userID string) bool { return userID == "boss" }
	h := traefik.ForwardAuthHandler(jwtSvc, tokens, isAdmin, "")

	bearer := func(role string) *http.Cookie {
		token, err := jwtSvc.GenerateAccessToken(uuid.NewString(), "a@example.com", role)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: "Authorization", Value: token}
	}
	session := func(userID string) *http.Cookie {
		token, err := auth.GenerateRefreshToken()
		if err != nil {
			t.Fatal(err)
		}
		if err := tokens.StoreRefreshToken(context.Background(), token, userID); err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: auth.RefreshCookieName(), Value: token}
	}

	for name, c := range map[string]struct {
		credential *http.Cookie
		want       int
	}{
		"nobody":         {want: http.StatusUnauthorized},
		"member token":   {credential: bearer("member"), want: http.StatusForbidden},
		"admin token":    {credential: bearer("admin"), want: http.StatusOK},
		"member session": {credential: session("someone"), want: http.StatusForbidden},
		"admin session":  {credential: session("boss"), want: http.StatusOK},
	} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		if cred := c.credential; cred != nil && cred.Name == "Authorization" {
			req.Header.Set("Authorization", "Bearer "+cred.Value)
		} else if cred != nil {
			req.AddCookie(cred)
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status = %d, want %d", name, rec.Code, c.want)
		}
	}
}
