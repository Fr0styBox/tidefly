package manifest

import (
	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/template"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the manifest feature to Fx.
func Module() fx.Option {
	return fx.Module("manifest", fx.Provide(
		httpx.AsRoutes(func(db *gorm.DB, queue *river.Client[pgx.Tx], log *logger.Logger, gitSvc *git.Service, loader *template.Loader, rt runtime.Runtime, ing ingress.Adapter) httpx.Routes {
			h := NewHandler(db, queue, log, gitSvc, loader, rt, ing)
			return httpx.Routes{Name: "manifest", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member) }}
		}),
	))
}
