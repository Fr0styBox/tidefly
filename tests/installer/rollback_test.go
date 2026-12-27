package installer_test

import (
	"slices"
	"testing"

	"github.com/codifystudios/tidefly/internal/installer/pages"
)

func TestRollbackKeepsExistingData(t *testing.T) {
	if slices.Contains(pages.RollbackArgs("c.yaml", ".env", true), "--volumes") {
		t.Error("a failed re-run would delete the database")
	}
	if !slices.Contains(pages.RollbackArgs("c.yaml", ".env", false), "--volumes") {
		t.Error("a failed first run leaves its volumes behind")
	}
}
