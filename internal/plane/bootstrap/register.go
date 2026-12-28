package bootstrap

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"go.uber.org/fx"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/httpx"
	middleware2 "github.com/codifystudios/tidefly/internal/plane/middleware"
)

// FeatureRoutes collects what the feature modules provide.
type FeatureRoutes struct {
	fx.In

	Routes []httpx.Routes `group:"routes"`
}

func jwtValidator(jwtSvc *auth.JWTService) func(string) (*middleware2.SessionUser, error) {
	return func(token string) (*middleware2.SessionUser, error) {
		claims, err := jwtSvc.ValidateAccessToken(token)
		if err != nil {
			return nil, err
		}
		return &middleware2.SessionUser{
			UserID: claims.UserID,
			Email:  claims.Email,
			Role:   claims.Role,
		}, nil
	}
}

// Register mounts the routes of all features.
func Register(api huma.API, r chi.Router, jwtSvc *auth.JWTService, routes []httpx.Routes) {
	access.SetUserReader(func(ctx context.Context) *access.UserInfo {
		u := middleware2.UserFromHumaCtx(ctx)
		if u == nil {
			return nil
		}
		return &access.UserInfo{UserID: u.UserID, Email: u.Email, Role: u.Role}
	})

	validate := jwtValidator(jwtSvc)
	requireAuth := middleware2.RequireAuthHuma(api, validate)
	requireAdmin := middleware2.RequireAdminHuma(api)
	sseAuth := middleware2.RequireAuthSSE(validate)

	router := &httpx.Router{
		API:    api,
		Chi:    r,
		Member: huma.Middlewares{requireAuth},
		Admin:  huma.Middlewares{requireAuth, requireAdmin},
		SSE:    sseAuth,
		AdminSSE: func(next http.Handler) http.Handler {
			return sseAuth(middleware2.RequireAdminHTTP(next))
		},
	}
	// Fx gives a group in no particular order.
	slices.SortFunc(routes, func(a, b httpx.Routes) int { return strings.Compare(a.Name, b.Name) })
	for _, feature := range routes {
		feature.Mount(router)
	}
}
