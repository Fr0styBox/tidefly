package traefik

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/hosts"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// byDomain picks the service each domain routes to. It checks the domains itself,
// so that no stored manifest can take a domain of Tidefly or change a rule. Of
// several services with one domain the holder wins, else the oldest.
func (p *Provider) byDomain(ctx context.Context, services []models.Service) (map[string]models.Service, error) {
	var claims []models.DomainOwner
	if err := p.db.WithContext(ctx).Find(&claims).Error; err != nil {
		return nil, fmt.Errorf("traefik provider: list domains: %w", err)
	}
	holders := make(map[string]uuid.UUID, len(claims))
	for _, c := range claims {
		holders[c.Domain] = c.ServiceID
	}
	own := hosts.Own(p.cfg.BaseDomain)

	routes := make(map[string]models.Service)
	for _, svc := range services {
		expose := extractExpose(svc.ManifestJSON)
		if expose == nil {
			continue
		}
		domain := strings.ToLower(expose.Domain)
		if !hosts.Valid(domain) || slices.Contains(own, domain) {
			continue
		}
		if _, taken := routes[domain]; !taken || holders[domain] == svc.ID {
			routes[domain] = svc
		}
	}
	return routes, nil
}
