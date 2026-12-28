package setup

import (
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the setup feature to Fx.
func Module() fx.Option {
	return fx.Module("setup", fx.Provide(
		httpx.AsRoutes(func(db *gorm.DB) httpx.Routes {
			h := NewHandler(db)
			return httpx.Routes{Name: "setup", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API) }}
		}),
	))
}
