package middleware

import (
	"net/http"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// RequireAdminHTTP guards streaming routes. It runs after RequireAuthSSE.
func RequireAdminHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := UserFromHumaCtx(r.Context())
		if user == nil || user.Role != string(models.RoleAdmin) {
			http.Error(w, `{"message":"admin access required"}`, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
