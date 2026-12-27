package access

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"gorm.io/gorm/clause"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// ClaimVolume records the project as owner unless the volume has one, and
// returns the owner it has afterwards.
func (s *Store) ClaimVolume(ctx context.Context, name, projectID string) (string, error) {
	db := s.db.WithContext(ctx)
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.VolumeOwner{Name: name, ProjectID: projectID}).Error; err != nil {
		return "", fmt.Errorf("claim volume %q: %w", name, err)
	}
	var owner models.VolumeOwner
	if err := db.First(&owner, "name = ?", name).Error; err != nil {
		return "", fmt.Errorf("read owner of volume %q: %w", name, err)
	}
	return owner.ProjectID, nil
}

// VolumeOwners maps the recorded volumes to their projects.
func (s *Store) VolumeOwners(ctx context.Context, names []string) (map[string]string, error) {
	var records []models.VolumeOwner
	if err := s.db.WithContext(ctx).Where("name IN ?", names).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("load volume owners: %w", err)
	}
	owners := make(map[string]string, len(records))
	for _, r := range records {
		owners[r.Name] = r.ProjectID
	}
	return owners, nil
}

// VolumeNamedElsewhere reports whether a service of another project lists the
// volume. Its containers are rebuilt from that list, whoever owns the volume.
func (s *Store) VolumeNamedElsewhere(ctx context.Context, name, projectID string) (bool, error) {
	var manifests []string
	if err := s.db.WithContext(ctx).Model(&models.Service{}).
		Where("project_id <> ? AND project_id <> '' AND manifest_json <> ''", projectID).
		Pluck("manifest_json", &manifests).Error; err != nil {
		return false, fmt.Errorf("services naming volume %q: %w", name, err)
	}
	for _, raw := range manifests {
		var m struct {
			Spec struct {
				Container struct {
					Volumes []struct {
						Name string `json:"name"`
					} `json:"volumes"`
				} `json:"container"`
			} `json:"spec"`
		}
		if json.Unmarshal([]byte(raw), &m) != nil {
			continue
		}
		for _, v := range m.Spec.Container.Volumes {
			if v.Name == name {
				return true, nil
			}
		}
	}
	return false, nil
}

// SetVolumeOwner gives the volume to a project, whoever had it.
func (s *Store) SetVolumeOwner(ctx context.Context, name, projectID string) error {
	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"project_id"}),
	}).Create(&models.VolumeOwner{Name: name, ProjectID: projectID}).Error; err != nil {
		return fmt.Errorf("set owner of volume %q: %w", name, err)
	}
	return nil
}

// ReleaseVolume forgets the owner of a deleted volume.
func (s *Store) ReleaseVolume(ctx context.Context, name string) error {
	if err := s.db.WithContext(ctx).Delete(&models.VolumeOwner{}, "name = ?", name).Error; err != nil {
		return fmt.Errorf("release volume %q: %w", name, err)
	}
	return nil
}

// VisibleVolumes keeps the volumes the scope may see: those its projects own and
// those its containers mount.
func (s *Store) VisibleVolumes(
	ctx context.Context, rt runtime.Runtime, scope Scope, volumes []runtime.Volume,
) ([]runtime.Volume, error) {
	if scope.Admin || len(volumes) == 0 {
		return volumes, nil
	}
	names := make([]string, len(volumes))
	for i, v := range volumes {
		names[i] = v.Name
	}
	owners, err := s.VolumeOwners(ctx, names)
	if err != nil {
		return nil, err
	}
	users, err := runtime.VolumeUsers(ctx, rt)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(volumes), func(v runtime.Volume) bool {
		if owner, ok := owners[v.Name]; ok {
			return !scope.Project(owner)
		}
		return !slices.ContainsFunc(users, func(c *runtime.ContainerDetails) bool {
			return c.MountsVolume(v.Name) && scope.Container(c.Labels, c.Networks)
		})
	}), nil
}
