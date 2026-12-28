package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/middleware"
)

func TestSignInIsLimitedPerClient(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := middleware.RateLimitSignIn()(ok)
	call := func(path, peer, realIP string) int {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, nil)
		req.RemoteAddr = peer
		req.Header.Set("X-Real-IP", realIP)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	const login = "/api/v1/auth/login"

	// New connections and made-up headers do not reset a public client.
	for i := range 10 {
		if code := call(login, fmt.Sprintf("203.0.113.1:%d", 1000+i), fmt.Sprintf("10.0.0.%d", i)); code != http.StatusOK {
			t.Fatalf("attempt %d = %d", i+1, code)
		}
	}
	for _, path := range []string{login, "/api/v1/auth/register"} {
		if code := call(path, "203.0.113.1:2000", ""); code != http.StatusTooManyRequests {
			t.Errorf("%s = %d, want 429", path, code)
		}
	}
	if code := call("/api/v1/auth/refresh", "203.0.113.1:2000", ""); code != http.StatusOK {
		t.Errorf("refresh = %d", code)
	}
	preflight := httptest.NewRequestWithContext(context.Background(), http.MethodOptions, login, nil)
	preflight.RemoteAddr = "203.0.113.1:2000"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, preflight)
	if rec.Code != http.StatusOK {
		t.Errorf("preflight = %d", rec.Code)
	}
	// Behind a proxy each client counts on its own.
	for i := range 11 {
		if code := call(login, "172.18.0.2:4000", fmt.Sprintf("198.51.100.%d", i)); code != http.StatusOK {
			t.Errorf("client %d behind the proxy = %d", i, code)
		}
	}
}
