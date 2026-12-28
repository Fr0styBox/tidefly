package reconciler

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// leftDown keeps the reconciler from starting what the restart policy leaves down.
func (r *Reconciler) leftDown(
	ctx context.Context, rt runtime.Runtime, svc *models.Service, d Delta, up int, actual []runtime.Container,
) bool {
	if d.Action != ActionHeal && d.Action != ActionScaleUp {
		return false
	}
	clean := up == 0 && manifest.EndedCleanly(ctx, rt, actual)
	down, err := manifest.LeftDown(ctx, r.db, svc, up, clean)
	if err != nil {
		r.log.Error("reconciler", fmt.Sprintf("restart policy of %q", svc.Name), err)
	}
	return down
}
