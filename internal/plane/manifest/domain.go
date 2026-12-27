package manifest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/codifystudios/tidefly/internal/plane/hosts"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// ErrDomainRefused marks a domain a service may not have.
var ErrDomainRefused = errors.New("domain refused")

// Host is the domain the service asks for in lower case, empty without one.
func (e *ExposeSpec) Host() string {
	if e == nil {
		return ""
	}
	return strings.ToLower(e.Domain)
}

// ClaimDomain holds the domain for the service. It refuses what is not a host
// name, a domain of Tidefly and one that another service has.
func ClaimDomain(ctx context.Context, db *gorm.DB, serviceID uuid.UUID, domain string) error {
	if domain == "" {
		return nil
	}
	refuse := func(why string) error { return fmt.Errorf("%w: %q %s", ErrDomainRefused, domain, why) }
	domain = strings.ToLower(domain)
	if !hosts.Valid(domain) {
		return refuse("is not a host name")
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		claim := models.DomainOwner{Domain: domain, ServiceID: serviceID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&claim).Error; err != nil {
			return fmt.Errorf("claim domain: %w", err)
		}
		var held models.DomainOwner
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&held, "domain = ?", domain).Error; err != nil {
			return fmt.Errorf("claim domain: %w", err)
		}
		if held.ServiceID == uuid.Nil {
			return refuse("belongs to Tidefly")
		}
		// A claim lasts as long as its service. Services from before claims
		// were recorded are found by their manifest.
		var others []models.Service
		if err := tx.Where("id <> ? AND (manifest_json <> '' OR id = ?)", serviceID, held.ServiceID).
			Find(&others).Error; err != nil {
			return fmt.Errorf("claim domain: %w", err)
		}
		for _, other := range others {
			if other.ID == held.ServiceID || manifestHost(other.ManifestJSON) == domain {
				return refuse("is in use by another service")
			}
		}
		return tx.Model(&held).Update("service_id", serviceID).Error
	})
}

// ReleaseDomains gives up what the service holds apart from the domain it uses.
func ReleaseDomains(ctx context.Context, db *gorm.DB, serviceID uuid.UUID, keep string) error {
	return db.WithContext(ctx).
		Where("service_id = ? AND domain <> ?", serviceID, strings.ToLower(keep)).
		Delete(&models.DomainOwner{}).Error
}

// ReserveDomains keeps the domains of Tidefly from services.
func ReserveDomains(ctx context.Context, db *gorm.DB, domains []string) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("service_id = ?", uuid.Nil).Delete(&models.DomainOwner{}).Error; err != nil {
			return err
		}
		for _, domain := range domains {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "domain"}},
				DoUpdates: clause.AssignmentColumns([]string{"service_id"}),
			}).Create(&models.DomainOwner{Domain: domain, ServiceID: uuid.Nil}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func manifestHost(manifestJSON string) string {
	var m ServiceManifest
	if json.Unmarshal([]byte(manifestJSON), &m) != nil {
		return ""
	}
	return m.Spec.Expose.Host()
}
