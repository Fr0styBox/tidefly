package reconciler

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// heldBack reports whether a service that never started still waits for its
// dependencies. One that ran before is healed like any other.
func (r *Reconciler) heldBack(ctx context.Context, rt runtime.Runtime, svc *models.Service, deps []manifest.Dependency) bool {
	if !strings.HasPrefix(svc.LastError, manifest.ErrDependency.Error()) {
		return false
	}
	_, err := manifest.CheckDependencies(ctx, r.db, rt, svc.ProjectID, manifest.Required(deps))
	if err != nil && !errors.Is(err, manifest.ErrDependency) {
		r.log.Error("reconciler", fmt.Sprintf("dependencies of %q", svc.Name), err)
	}
	return err != nil
}
