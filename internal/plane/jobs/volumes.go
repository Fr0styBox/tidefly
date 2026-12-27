package jobs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

// ErrVolumeRefused marks a volume the project may not have. Other errors of
// CheckVolumes are worth a retry.
var ErrVolumeRefused = errors.New("volume refused")

func refuse(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrVolumeRefused}, args...)...)
}

// CheckVolumes rejects volumes that hold the data of another project or of
// Tidefly. Volume names are global, so naming one would mount it. It writes
// nothing; ClaimVolumes records the owner once a deploy goes ahead.
func CheckVolumes(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, projectID string, volumes []manifest.VolumeSpec,
) error {
	if len(volumes) == 0 {
		return nil
	}
	store := access.NewStore(db)
	names := make([]string, len(volumes))
	for i, v := range volumes {
		// Services outside a project are for administrators, who may mount anything.
		if projectID != "" && strings.HasPrefix(v.Name, "tidefly_") {
			return refuse("%q is reserved", v.Name)
		}
		names[i] = v.Name
	}
	owners, err := store.VolumeOwners(ctx, names)
	if err != nil {
		return err
	}
	var unowned []string
	for _, name := range names {
		owner, ok := owners[name]
		if !ok {
			unowned = append(unowned, name)
		} else if projectID != "" && owner != projectID {
			return refuse("%q belongs to another project", name)
		}
	}
	if projectID != "" && len(unowned) > 0 {
		return checkUnowned(ctx, db, rt, projectID, unowned)
	}
	return nil
}

// ClaimVolumes records the project as owner of the volumes that have none.
func ClaimVolumes(ctx context.Context, db *gorm.DB, projectID string, volumes []manifest.VolumeSpec) error {
	store := access.NewStore(db)
	for _, v := range volumes {
		owner, err := store.ClaimVolume(ctx, v.Name, projectID)
		if err != nil {
			return err
		}
		if projectID != "" && owner != projectID {
			return refuse("%q belongs to another project", v.Name)
		}
	}
	return nil
}

// checkUnowned decides whether a project may take a volume without a record: a
// new one, or one only its own containers mount.
func checkUnowned(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, projectID string, names []string,
) error {
	scope, err := access.NewStore(db).ScopeOf(ctx, projectID)
	if err != nil {
		return err
	}
	existing, err := rt.ListVolumes(ctx)
	if err != nil {
		return fmt.Errorf("list volumes: %w", err)
	}
	users, err := runtime.VolumeUsers(ctx, rt)
	if err != nil {
		return err
	}
	for _, name := range names {
		mine := false
		for _, c := range users {
			if !c.MountsVolume(name) {
				continue
			}
			if !scope.Container(c.Labels, c.Networks) {
				return refuse("%q is in use outside this project", name)
			}
			mine = true
		}
		if !mine && slices.ContainsFunc(existing, func(v runtime.Volume) bool { return v.Name == name }) {
			return refuse("%q exists and has no owner; an administrator can assign it to a project", name)
		}
	}
	return nil
}
