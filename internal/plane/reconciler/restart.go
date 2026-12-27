package reconciler

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// leftDown keeps the reconciler from starting what the restart policy leaves down.
func (r *Reconciler) leftDown(ctx context.Context, svc *models.Service, d Delta, up int) bool {
	if d.Action != ActionHeal && d.Action != ActionScaleUp {
		return false
	}
	down, err := manifest.LeftDown(ctx, r.db, svc, up)
	if err != nil {
		r.log.Error("reconciler", fmt.Sprintf("restart policy of %q", svc.Name), err)
	}
	return down
}
