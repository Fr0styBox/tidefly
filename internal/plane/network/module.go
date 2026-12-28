package network

import (
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the network feature to Fx.
func Module() fx.Option {
	return fx.Module("network", fx.Provide(
		httpx.AsRoutes(func(rt runtime.Runtime, log *logger.Logger, db *gorm.DB, bus *eventbus.Bus) httpx.Routes {
			h := NewHandler(rt, log, db, bus)
			return httpx.Routes{Name: "network", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member, r.Admin) }}
		}),
	))
}
