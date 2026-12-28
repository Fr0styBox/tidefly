package volume

import (
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the volume feature to Fx.
func Module() fx.Option {
	return fx.Module("volume", fx.Provide(
		httpx.AsRoutes(func(rt runtime.Runtime, db *gorm.DB, log *logger.Logger, bus *eventbus.Bus) httpx.Routes {
			h := NewHandler(rt, db, log, bus)
			return httpx.Routes{Name: "volume", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member, r.Admin) }}
		}),
	))
}
