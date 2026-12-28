package webhook

import (
	"context"

	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the webhook feature to Fx.
func Module() fx.Option {
	return fx.Module("webhook", fx.Provide(
		func(cfg *config.Config, db *gorm.DB, log *logger.Logger) *Service {
			svc := NewService(cfg.App.SecretKey)
			if err := svc.UpgradeSecrets(context.Background(), db); err != nil {
				log.Error("webhook", "secret upgrade incomplete", err)
			}
			return svc
		},
		httpx.AsRoutes(func(db *gorm.DB, queue *river.Client[pgx.Tx], log *logger.Logger, svc *Service) httpx.Routes {
			h := NewHandler(db, queue, log, svc)
			return httpx.Routes{Name: "webhook", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Chi, r.Member) }}
		}),
	))
}
