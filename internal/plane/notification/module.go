package notification

import (
	"go.uber.org/fx"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the notification feature to Fx.
func Module() fx.Option {
	return fx.Module("notification", fx.Provide(
		New, NewNotifier,
		httpx.AsRoutes(func(svc *Service) httpx.Routes {
			h := NewHandler(svc)
			return httpx.Routes{Name: "notification", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Admin) }}
		}),
	))
}
