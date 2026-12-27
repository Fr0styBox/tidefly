package access_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/bootstrap"
	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
)

const secret = "0123456789012345678901234567890123"

// public lists what may be called without a signed-in user.
var public = []string{
	"GET /health",
	"GET /api/v1/system/health",
	"GET /api/v1/setup/status",
	"POST /api/v1/setup/admin",
	"POST /api/v1/auth/register",
	"POST /api/v1/auth/login",
	"POST /api/v1/auth/refresh",
	"POST /api/v1/auth/logout",
	"POST /api/v1/agent/register", // registration token
	"POST /api/v1/agent/renew",    // signature of the worker key
	"POST /webhooks/{id}",         // webhook signature
}

// foreign is a container of a project the caller does not belong to.
type foreign struct{ runtime.Runtime }

func (foreign) GetContainer(_ context.Context, id string) (*runtime.ContainerDetails, error) {
	d := &runtime.ContainerDetails{}
	d.ID = id
	d.Labels = map[string]string{"tidefly.project": uuid.NewString()}
	return d, nil
}

// server builds the plane's routes around a runtime that only knows a foreign
// container; any other runtime call fails the test by panicking.
func server(t *testing.T) (chi.Router, huma.API, *gorm.DB) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter()
	api := humachi.New(r, huma.DefaultConfig("test", "1"))
	api.UseMiddleware(middleware.InjectHumaContext())
	bootstrap.Register(api, r, auth.NewJWTService(secret), auth.NewTokenStore(db), foreign{}, db, nil,
		nil, nil, nil, nil, nil, nil, metrics.New(), nil, nil, eventbus.New(), nil, "")
	return r, api, db
}

var param = regexp.MustCompile(`\{[^}]+\}`)

func call(r http.Handler, method, path, token string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second) // ends open streams
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, method, param.ReplaceAllString(path, uuid.NewString()),
		strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code
}

func TestEveryRouteNeedsAUser(t *testing.T) {
	r, _, _ := server(t)
	routes := 0
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes++
		if slices.Contains(public, method+" "+route) || strings.HasPrefix(route, "/docs") ||
			strings.HasPrefix(route, "/openapi") || strings.HasPrefix(route, "/schemas") {
			return nil
		}
		if code := call(r, method, route, ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d without a user", method, route, code)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if routes < 100 {
		t.Fatalf("walked only %d routes", routes)
	}
}

// member returns the token of a user who belongs to no project.
func member(t *testing.T, db *gorm.DB) string {
	t.Helper()
	id := uuid.NewString()
	user := &models.User{ID: id, Email: id + "@example.com", Name: "m", Password: "x", Role: models.RoleMember}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	token, err := auth.NewJWTService(secret).GenerateAccessToken(id, user.Email, string(user.Role))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestForeignContainersAreHidden(t *testing.T) {
	r, api, db := server(t)
	token := member(t, db)
	checked := 0
	for path, item := range api.OpenAPI().Paths {
		if !strings.HasPrefix(path, "/api/v1/containers/{id}") {
			continue
		}
		for method, op := range map[string]*huma.Operation{"GET": item.Get, "POST": item.Post, "PATCH": item.Patch} {
			if op == nil {
				continue
			}
			checked++
			if code := call(r, method, path, token); code != http.StatusNotFound && code != http.StatusUnprocessableEntity {
				t.Errorf("%s %s: status = %d", method, path, code)
			}
		}
	}
	for _, stream := range []string{"logs", "stats", "exec"} {
		checked++
		if code := call(r, "GET", "/api/v1/containers/{id}/"+stream, token); code != http.StatusNotFound {
			t.Errorf("%s: status = %d", stream, code)
		}
	}
	if checked < 9 {
		t.Fatalf("checked only %d container routes", checked)
	}
}

func TestMembersAreNotAdministrators(t *testing.T) {
	r, _, db := server(t)
	token := member(t, db)
	for _, route := range []string{
		"GET /api/v1/events/stream",
		"GET /api/v1/logs/app",
		"GET /api/v1/logs/app/stream",
		"GET /api/v1/logs/audit",
		"GET /api/v1/system/traefik-logs",
		"GET /api/v1/backups",
		"POST /api/v1/backups/postgres/download",
		"GET /api/v1/notifications",
		"GET /api/v1/agent/workers/{id}/containers",
		"GET /api/v1/agent/workers/{id}/containers/{containerID}/logs",
		"POST /api/v1/projects",
		"DELETE /api/v1/projects/{id}",
		"DELETE /api/v1/volumes/{id}",
		"GET /api/v1/admin/users",
	} {
		method, path, _ := strings.Cut(route, " ")
		if code := call(r, method, path, token); code != http.StatusForbidden && code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d, want 403", route, code)
		}
	}
	for _, path := range []string{"/api/v1/projects/{id}", "/api/v1/projects/{id}/containers"} {
		if code := call(r, "GET", path, token); code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", path, code)
		}
	}
}

func TestSignUpIsClosedAfterTheFirstAccount(t *testing.T) {
	_, _, db := server(t)
	member(t, db)
	_, _, err := auth.NewAuthService(auth.NewStore(db), auth.NewJWTService(secret), auth.NewTokenStore(db)).
		Register(context.Background(), auth.RegisterInput{Name: "x", Email: uuid.NewString() + "@example.com", Password: "long enough"})
	if err == nil {
		t.Fatal("a second account signed itself up")
	}
}
