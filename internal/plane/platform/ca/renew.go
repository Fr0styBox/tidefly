package ca

import (
	"context"
	"log/slog"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

const expiryCheckInterval = 24 * time.Hour

// StartExpiryCheck warns daily once the CA is in its last year. Certificates
// need no job: agents renew their own and the plane reissues its own on use.
func (s *Service) StartExpiryCheck(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(expiryCheckInterval)
		defer ticker.Stop()
		for {
			s.checkCAExpiry()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (s *Service) checkCAExpiry() {
	var ca models.CertificateAuthority
	if err := s.db.Select("not_after").First(&ca).Error; err != nil {
		slog.Error("ca: could not check CA expiry", "error", err)
		return
	}
	daysLeft := int(time.Until(ca.NotAfter).Hours() / 24)
	if daysLeft < 365 {
		slog.Warn("ca: CA certificate expiring soon, manual renewal required",
			"days_left", daysLeft, "expires_at", ca.NotAfter)
	}
}
