package database

import (
	"encoding/json"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// recordVolumeOwners records an owner for the volumes the stored manifests name,
// so they keep it once their service is gone. The oldest service wins.
func recordVolumeOwners(db *gorm.DB) error {
	var services []models.Service
	if err := db.Where("manifest_json <> ''").Order("created_at").Find(&services).Error; err != nil {
		return err
	}
	for _, svc := range services {
		var m struct {
			Spec struct {
				Container struct {
					Volumes []struct{ Name string }
				}
			}
		}
		if json.Unmarshal([]byte(svc.ManifestJSON), &m) != nil {
			continue
		}
		for _, v := range m.Spec.Container.Volumes {
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).
				Create(&models.VolumeOwner{Name: v.Name, ProjectID: svc.ProjectID}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
