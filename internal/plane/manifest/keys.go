package manifest

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// The services of a Compose stack reach each other by their Compose keys. A stack
// with a service on the proxy network also finds the public services there, and
// gets them for a key while its own service of that key is down. So a key of such
// a stack and the name of a public service outside it must differ.

type placed struct {
	id           string
	name         string
	key, network string // of the stack, if it is in one
	public       bool   // on the proxy network
}

func placements(ctx context.Context, db *gorm.DB) ([]placed, error) {
	var services []models.Service
	if err := db.WithContext(ctx).Select("id", "name", "project_id", "manifest_json").
		Find(&services).Error; err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	all := make([]placed, 0, len(services))
	for _, s := range services {
		var m ServiceManifest
		// A service without a manifest has neither a key nor a domain.
		_ = json.Unmarshal([]byte(s.ManifestJSON), &m)
		p := placed{id: s.ID.String(), name: s.Name, public: m.Spec.Expose != nil || s.ProjectID == ""}
		if l := m.Spec.Link; l != nil {
			p.key, p.network = l.Alias, l.Network
		}
		all = append(all, p)
	}
	return all, nil
}

// CheckKeys refuses to put a stack on the proxy network, or to add to one that
// is there, when a public service outside has the name of one of its keys.
// public tells whether the service of the link, or one deployed with it, is.
func CheckKeys(ctx context.Context, db *gorm.DB, link *runtime.NetworkLink, public bool) error {
	if link == nil {
		return nil
	}
	all, err := placements(ctx, db)
	if err != nil {
		return err
	}
	keys := []string{link.Alias}
	for _, p := range all {
		if p.network == link.Network {
			keys = append(keys, p.key)
			public = public || p.public
		}
	}
	if !public {
		return nil
	}
	for _, p := range all {
		if !p.public || p.network == link.Network {
			continue
		}
		for _, key := range keys {
			if strings.EqualFold(p.name, key) {
				return fmt.Errorf("%w: a public service is named %q, rename that Compose service", ErrNameRefused, key)
			}
		}
	}
	return nil
}

// freeOfKeys refuses a public service the key of a stack on the proxy network.
func freeOfKeys(ctx context.Context, db *gorm.DB, svc *models.Service) error {
	all, err := placements(ctx, db)
	if err != nil {
		return err
	}
	public := map[string]bool{}
	for _, p := range all {
		public[p.network] = public[p.network] || p.public
	}
	for _, p := range all {
		if p.id != svc.ID.String() && p.network != "" && public[p.network] && strings.EqualFold(p.key, svc.Name) {
			return fmt.Errorf("%w: %q is a service in a Compose stack that is public", ErrNameRefused, svc.Name)
		}
	}
	return nil
}
