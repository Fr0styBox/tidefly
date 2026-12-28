package image

import (
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the image feature to Fx.
func Module() fx.Option {
	return fx.Module("image", fx.Provide(
		httpx.AsRoutes(func(rt runtime.Runtime, db *gorm.DB, bus *eventbus.Bus) httpx.Routes {
			h := NewHandler(rt, db, bus)
			return httpx.Routes{Name: "image", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member, r.Admin) }}
		}),
	))
}
