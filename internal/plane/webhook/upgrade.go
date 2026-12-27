package webhook

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// UpgradeSecrets re-encrypts secrets stored with the former key, which was the
// application secret cut or padded to 32 bytes. Values that do not decrypt stay
// as they are and are reported; the others are still converted.
func (s *Service) UpgradeSecrets(ctx context.Context, db *gorm.DB) error {
	key := make([]byte, keyLen)
	copy(key, s.appSecret)
	former, err := newGCM(key)
	if err != nil {
		return err
	}

	var hooks []models.Webhook
	if err := db.WithContext(ctx).Unscoped().Where("secret NOT LIKE ?", secretVersion+"%").
		Find(&hooks).Error; err != nil {
		return fmt.Errorf("load webhooks: %w", err)
	}

	var failed []string
	for _, h := range hooks {
		plain, err := open(former, h.Secret)
		if err != nil {
			failed = append(failed, h.ID)
			continue
		}
		sealed, err := s.EncryptSecret(plain)
		if err != nil {
			return err
		}
		if err := db.WithContext(ctx).Unscoped().Model(&models.Webhook{}).
			Where("id = ?", h.ID).UpdateColumn("secret", sealed).Error; err != nil {
			return fmt.Errorf("store secret of webhook %s: %w", h.ID, err)
		}
	}
	if len(failed) > 0 {
		return errors.New("secrets need rotation for webhooks " + strings.Join(failed, ", "))
	}
	return nil
}
