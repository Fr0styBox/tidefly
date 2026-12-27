package ca

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"gorm.io/gorm/clause"
)

const (
	tokenPrefix     = "tfy_reg_"
	tokenValidHours = 24
	tokenLength     = 32
)

func (s *Service) CreateRegistrationToken(createdByUserID string, label string) (*models.WorkerRegistrationToken, error) {
	raw, err := generateTokenString(tokenLength)
	if err != nil {
		return nil, fmt.Errorf("ca: generate token: %w", err)
	}

	token := &models.WorkerRegistrationToken{
		Token:           tokenPrefix + raw,
		TokenHash:       hashToken(tokenPrefix + raw),
		ExpiresAt:       time.Now().Add(tokenValidHours * time.Hour),
		Label:           label,
		CreatedByUserID: createdByUserID,
	}

	if err := s.db.Create(token).Error; err != nil {
		return nil, fmt.Errorf("ca: save registration token: %w", err)
	}

	return token, nil
}

// ConsumeRegistrationToken marks a valid token as used. The check and the write
// are one statement, so a token admits one worker.
func (s *Service) ConsumeRegistrationToken(tokenValue string, workerID string) (*models.WorkerRegistrationToken, error) {
	var token models.WorkerRegistrationToken
	now := time.Now()
	res := s.db.Model(&token).Clauses(clause.Returning{}).
		Where("token_hash = ? AND used = ? AND expires_at > ?", hashToken(tokenValue), false, now).
		Updates(map[string]any{"used": true, "used_at": now, "worker_id": workerID})
	if res.Error != nil {
		return nil, fmt.Errorf("ca: consume token: %w", res.Error)
	}
	if res.RowsAffected != 1 {
		return nil, fmt.Errorf("ca: registration token is invalid, used or expired")
	}
	return &token, nil
}

func hashToken(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (s *Service) ListRegistrationTokens(createdByUserID string) ([]models.WorkerRegistrationToken, error) {
	var tokens []models.WorkerRegistrationToken
	err := s.db.Where("created_by_user_id = ?", createdByUserID).
		Order("created_at DESC").
		Find(&tokens).Error
	return tokens, err
}

func generateTokenString(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
