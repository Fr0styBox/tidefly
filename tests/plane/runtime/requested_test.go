package runtime_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// A stop and a restart may both be asked for before the first event arrives.
func TestRequestedCountsEveryEnd(t *testing.T) {
	var asked runtime.Requested
	asked.Mark("id")
	asked.Mark("id")

	first, second := asked.Take("id"), asked.Take("id")
	if !first || !second {
		t.Fatal("an asked for end was forgotten")
	}
	if asked.Take("id") || asked.Take("other") {
		t.Fatal("an end nobody asked for")
	}
}
