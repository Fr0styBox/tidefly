package template

import (
	"go.uber.org/fx"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the template feature to Fx.
func Module() fx.Option {
	return fx.Module("template", fx.Provide(
		NewLoader,
		httpx.AsRoutes(func(loader *Loader) httpx.Routes {
			h := NewHandler(loader)
			return httpx.Routes{Name: "template", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member) }}
		}),
	))
}
