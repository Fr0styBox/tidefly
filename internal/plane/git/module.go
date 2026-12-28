package git

import (
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the git feature to Fx.
func Module() fx.Option {
	return fx.Module("git", fx.Provide(
		func(cfg *config.Config) *Service { return NewService(cfg.App.SecretKey) },
		httpx.AsRoutes(func(svc *Service, db *gorm.DB, log *logger.Logger, bus *eventbus.Bus) httpx.Routes {
			h := NewHandler(svc, db, log, bus)
			return httpx.Routes{Name: "git", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member) }}
		}),
	))
}
