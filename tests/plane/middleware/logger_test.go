package middleware_test

import (
	"net/url"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/middleware"
)

func TestRedactQuery(t *testing.T) {
	got := middleware.RedactQuery(url.Values{"tail": {"100"}, "token": {"secret"}, "Token": {"secret"}})
	if want := "Token=REDACTED&tail=100&token=REDACTED"; got != want {
		t.Fatalf("query = %q, want %q", got, want)
	}
}
