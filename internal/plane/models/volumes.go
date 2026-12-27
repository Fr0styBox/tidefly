package models

import "time"

// VolumeOwner records which project a volume belongs to. Volume names are
// global and outlive their services. An empty ProjectID stands for services
// outside a project, which only administrators have.
type VolumeOwner struct {
	Name      string `gorm:"primaryKey;size:255"`
	ProjectID string `gorm:"size:36;not null;default:'';index"`
	CreatedAt time.Time
}
