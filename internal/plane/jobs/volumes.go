package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// CheckVolumes rejects volumes that hold the data of another project or of
// Tidefly. Volume names are global, so naming one would mount it.
func CheckVolumes(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, projectID string, volumes []manifest.VolumeSpec,
) error {
	if projectID == "" || len(volumes) == 0 {
		return nil
	}
	names := make([]string, len(volumes))
	for i, v := range volumes {
		if strings.HasPrefix(v.Name, "tidefly_") {
			return fmt.Errorf("volume %q is reserved", v.Name)
		}
		names[i] = v.Name
	}
	if err := checkStored(ctx, db, projectID, names); err != nil {
		return err
	}
	return checkMounted(ctx, db, rt, projectID, names)
}

// checkStored compares with the manifests of other projects, which also covers
// volumes on workers.
func checkStored(ctx context.Context, db *gorm.DB, projectID string, names []string) error {
	var others []models.Service
	if err := db.WithContext(ctx).Where("project_id <> ? AND manifest_json <> ''", projectID).
		Find(&others).Error; err != nil {
		return fmt.Errorf("check volumes: %w", err)
	}
	for _, o := range others {
		var m manifest.ServiceManifest
		if json.Unmarshal([]byte(o.ManifestJSON), &m) != nil {
			continue
		}
		for _, v := range m.Spec.Container.Volumes {
			if slices.Contains(names, v.Name) {
				return fmt.Errorf("volume %q belongs to another project", v.Name)
			}
		}
	}
	return nil
}

// checkMounted compares with the containers on this node, which also covers
// volumes no manifest names.
func checkMounted(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, projectID string, names []string,
) error {
	scope, err := access.NewStore(db).ScopeOf(ctx, projectID)
	if err != nil {
		return err
	}
	containers, err := rt.ListAllContainers(ctx)
	if err != nil {
		return fmt.Errorf("check volumes: %w", err)
	}
	for _, c := range containers {
		if scope.Container(c.Labels, c.Networks) {
			continue
		}
		for _, m := range c.Mounts {
			if slices.Contains(names, m.Source) {
				return fmt.Errorf("volume %q is in use outside this project", m.Source)
			}
		}
	}
	return nil
}
