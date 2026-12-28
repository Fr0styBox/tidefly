package auth

import (
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

type Store struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

// ── Queries ───────────────────────────────────────────────────────────────────

func (s *Store) FindByEmail(email string) (*models.User, error) {
	var u models.User
	if err := s.db.Where("email = ?", email).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, fmt.Errorf("find by email: %w", err)
	}
	return &u, nil
}

func (s *Store) FindByID(id string) (*models.User, error) {
	var u models.User
	if err := s.db.First(&u, "id = ?", id).Error; err != nil {
		return nil, fmt.Errorf("find by id: %w", err)
	}
	return &u, nil
}

func (s *Store) FindByIDWithProjects(id string) (*models.User, error) {
	var u models.User
	if err := s.db.Preload("ProjectMembers").First(&u, "id = ?", id).Error; err != nil {
		return nil, fmt.Errorf("find by id: %w", err)
	}
	return &u, nil
}

func (s *Store) Count() (int64, error) {
	var count int64
	if err := s.db.Model(&models.User{}).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// ── Writes ────────────────────────────────────────────────────────────────────

func (s *Store) Create(u *models.User) error {
	if err := s.db.Create(u).Error; err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

func (s *Store) UpdatePassword(u *models.User, hash string, forceChange bool) error {
	return s.db.Model(u).Updates(map[string]any{
		"password":              hash,
		"force_password_change": forceChange,
	}).Error
}

// ── Project membership ────────────────────────────────────────────────────────
