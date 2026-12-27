package models

import "github.com/google/uuid"

// DomainOwner holds a domain for one service. The zero service ID marks the
// domains of Tidefly itself.
type DomainOwner struct {
	Domain    string    `gorm:"primaryKey"`
	ServiceID uuid.UUID `gorm:"type:uuid;not null"`
}
