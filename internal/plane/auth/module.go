package auth

import (
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the auth feature to Fx.
func Module() fx.Option {
	return fx.Module("auth", fx.Provide(
		func(cfg *config.Config) *JWTService { return NewJWTService(cfg.Auth.JWTSecret) },
		NewTokenStore,
		httpx.AsRoutes(func(cfg *config.Config, db *gorm.DB, jwtSvc *JWTService, tokens *TokenStore, log *logger.Logger) httpx.Routes {
			h := NewHandler(db, jwtSvc, tokens, log, cfg.Traefik.BaseDomain)
			return httpx.Routes{Name: "auth", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member) }}
		}),
	))
}
