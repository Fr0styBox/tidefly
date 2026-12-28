package system

import (
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"go.uber.org/fx"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the system feature to Fx.
func Module() fx.Option {
	return fx.Module("system", fx.Provide(
		httpx.AsRoutes(func(rt runtime.Runtime, log *logger.Logger, reg *metrics.Registry, bus *eventbus.Bus) httpx.Routes {
			h := NewHandler(rt, log, reg, bus)
			return httpx.Routes{Name: "system", Mount: func(r *httpx.Router) {
				h.RegisterRoutes(r.API, r.Member, r.Admin)
				h.RegisterSSERoutes(r.Chi, r.SSE)
			}}
		}),
	))
}
