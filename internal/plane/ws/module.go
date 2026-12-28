package ws

import (
	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"go.uber.org/fx"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the ws feature to Fx.
func Module() fx.Option {
	return fx.Module("ws", fx.Provide(
		httpx.AsRoutes(func(bus *eventbus.Bus, jwtSvc *auth.JWTService, log *logger.Logger, reg *metrics.Registry) httpx.Routes {
			h := NewHandler(bus, jwtSvc, log, reg)
			return httpx.Routes{Name: "ws", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.Chi) }}
		}),
	))
}
