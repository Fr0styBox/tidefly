package log

import (
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the log feature to Fx.
func Module() fx.Option {
	return fx.Module("log", fx.Provide(
		httpx.AsRoutes(func(db *gorm.DB) httpx.Routes {
			h := NewHandler(db)
			return httpx.Routes{Name: "log", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Chi, r.Member, r.Admin, r.SSE) }}
		}),
	))
}
