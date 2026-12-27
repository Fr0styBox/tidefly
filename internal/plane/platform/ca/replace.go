package ca

import (
	"crypto/mldsa"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/crypto"
)

// replaceClassicCA replaces a CA of an older release that does not sign with
// ML-DSA. Every certificate it issued is revoked, so agents have to register
// again with a new token.
func (s *Service) replaceClassicCA() error {
	var record models.CertificateAuthority
	if err := s.db.First(&record).Error; err != nil {
		return fmt.Errorf("ca: load CA record: %w", err)
	}
	certPEM, err := crypto.DecryptString(s.encryptionKey, record.CertPEM)
	if err != nil {
		return fmt.Errorf("ca: decrypt CA cert: %w", err)
	}
	cert, err := parseCertPEM(certPEM)
	if err != nil {
		return err
	}
	if _, ok := cert.PublicKey.(*mldsa.PublicKey); ok {
		return nil
	}

	slog.Warn("ca: replacing the classic CA with ML-DSA-65; register every agent again")
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.IssuedCertificate{}).Where("revoked = false").
			Updates(map[string]any{"revoked": true, "revoked_at": time.Now(), "revoked_by": "ca replaced"}).Error; err != nil {
			return fmt.Errorf("ca: revoke certificates: %w", err)
		}
		if err := tx.Where("1 = 1").Delete(&models.CertificateAuthority{}).Error; err != nil {
			return fmt.Errorf("ca: delete CA: %w", err)
		}
		return New(tx, s.encryptionKey).createCA()
	})
}
