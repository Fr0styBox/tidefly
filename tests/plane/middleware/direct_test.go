package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/middleware"
)

func TestDirectPrivate(t *testing.T) {
	h := middleware.DirectPrivate(func(w http.ResponseWriter, _ *http.Request) {})
	for _, c := range []struct {
		remote, forwarded string
		want              int
	}{
		{remote: "172.18.0.2:4000", want: http.StatusOK},
		{remote: "127.0.0.1:4000", want: http.StatusOK},
		{remote: "203.0.113.7:4000", want: http.StatusNotFound},
		{remote: "172.18.0.2:4000", forwarded: "203.0.113.7", want: http.StatusNotFound},
	} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		req.RemoteAddr = c.remote
		if c.forwarded != "" {
			req.Header.Set("X-Forwarded-For", c.forwarded)
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s via %q: status = %d, want %d", c.remote, c.forwarded, rec.Code, c.want)
		}
	}
}
