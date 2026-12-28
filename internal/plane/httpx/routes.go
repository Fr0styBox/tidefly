package httpx

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"go.uber.org/fx"
)

// Router is where a feature mounts its routes, with the guards to choose from.
type Router struct {
	API huma.API
	Chi chi.Router
	// Member lets every signed-in user through, Admin only administrators.
	Member, Admin huma.Middlewares
	// SSE and AdminSSE are the same guards for event streams.
	SSE, AdminSSE func(http.Handler) http.Handler
}

// Routes are the routes of one feature.
type Routes struct {
	Name  string
	Mount func(*Router)
}

// AsRoutes marks a constructor that returns Routes, so that the application
// collects them.
func AsRoutes(constructor any) any {
	return fx.Annotate(constructor, fx.ResultTags(`group:"routes"`))
}
