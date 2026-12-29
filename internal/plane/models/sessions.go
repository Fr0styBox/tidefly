package models

import "time"

// RefreshToken is a session that can get new access tokens.
type RefreshToken struct {
	Token     string    `gorm:"primaryKey"`
	UserID    string    `gorm:"index;not null"`
	ExpiresAt time.Time `gorm:"index;not null"`
}
