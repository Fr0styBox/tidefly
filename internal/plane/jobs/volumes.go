package jobs

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

// CheckVolumes rejects volumes that hold the data of another project or of
// Tidefly, and records the project as owner of the others. Volume names are
// global, so naming one would mount it.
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
			return fmt.Errorf("volume %q is reserved", v.Name)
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
			return fmt.Errorf("volume %q belongs to another project", name)
		}
	}
	if projectID != "" && len(unowned) > 0 {
		if err := checkUnowned(ctx, db, rt, projectID, unowned); err != nil {
			return err
		}
	}
	for _, name := range unowned {
		owner, err := store.ClaimVolume(ctx, name, projectID)
		if err != nil {
			return err
		}
		if projectID != "" && owner != projectID {
			return fmt.Errorf("volume %q belongs to another project", name)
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
				return fmt.Errorf("volume %q is in use outside this project", name)
			}
			mine = true
		}
		if !mine && slices.ContainsFunc(existing, func(v runtime.Volume) bool { return v.Name == name }) {
			return fmt.Errorf("volume %q exists and belongs to nobody; an administrator has to delete it", name)
		}
	}
	return nil
}
