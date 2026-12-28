package middleware

import (
	"net/http"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/danielgtaylor/huma/v2"
)

// RequireAdminHuma checks admin role from JWT claims — no DB lookup needed.
func RequireAdminHuma(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		claims := UserFromHumaCtx(ctx.Context())
		if claims == nil {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unauthorized", nil)
			return
		}
		if claims.Role != string(models.RoleAdmin) {
			_ = huma.WriteErr(api, ctx, http.StatusForbidden, "admin access required", nil)
			return
		}
		next(ctx)
	}
}
