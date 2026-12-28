package admin

import (
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the admin feature to Fx.
func Module() fx.Option {
	return fx.Module("admin", fx.Provide(
		httpx.AsRoutes(func(db *gorm.DB, log *logger.Logger, notifier *notification.Notifier) httpx.Routes {
			h := NewHandler(db, log, notifier)
			return httpx.Routes{Name: "admin", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Admin) }}
		}),
	))
}
