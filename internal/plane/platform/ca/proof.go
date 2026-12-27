package ca

import (
	"crypto/mldsa"
	"errors"
	"fmt"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/crypto"
)

// ErrBadProof reports a signature that no valid certificate of the worker made.
var ErrBadProof = errors.New("ca: signature does not match a certificate of the worker")

// VerifyWorkerSignature checks that message was signed with the key of a
// certificate of the worker that is neither revoked nor expired.
func (s *Service) VerifyWorkerSignature(workerID string, message, signature []byte) error {
	var issued []models.IssuedCertificate
	if err := s.db.Where("owner_type = ? AND owner_id = ? AND revoked = false AND not_after > ?",
		"worker", workerID, time.Now()).Find(&issued).Error; err != nil {
		return fmt.Errorf("ca: load certificates: %w", err)
	}
	for _, c := range issued {
		certPEM, err := crypto.DecryptString(s.encryptionKey, c.CertPEM)
		if err != nil {
			return fmt.Errorf("ca: decrypt certificate: %w", err)
		}
		cert, err := parseCertPEM(certPEM)
		if err != nil {
			return err
		}
		key, ok := cert.PublicKey.(*mldsa.PublicKey)
		if ok && mldsa.Verify(key, message, signature, nil) == nil {
			return nil
		}
	}
	return ErrBadProof
}

// HasValidCert reports whether the worker holds a certificate that still works.
func (s *Service) HasValidCert(workerID string) (bool, error) {
	var count int64
	err := s.db.Model(&models.IssuedCertificate{}).
		Where("owner_type = ? AND owner_id = ? AND revoked = false AND not_after > ?", "worker", workerID, time.Now()).
		Count(&count).Error
	return count > 0, err
}
