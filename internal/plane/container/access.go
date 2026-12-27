package container

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// authorize returns the container if the signed-in user may reach it. Others
// are told it does not exist.
func (h *Handler) authorize(ctx context.Context, id string) (*runtime.ContainerDetails, error) {
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return nil, err
	}
	details, err := h.runtime.GetContainer(ctx, id)
	if err != nil || !scope.Container(details.Labels, details.Networks) {
		return nil, huma404("container not found")
	}
	return details, nil
}

// authorized guards the streaming routes of one container.
func (h *Handler) authorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := h.authorize(r.Context(), chi.URLParam(r, "id")); err != nil {
			http.Error(w, `{"error":"container not found"}`, http.StatusNotFound)
			return
		}
		next(w, r)
	}
}

func (h *Handler) visible(ctx context.Context, list []runtime.Container) ([]runtime.Container, error) {
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]runtime.Container, 0, len(list))
	for _, c := range list {
		if c.Labels["tidefly.internal"] != "true" && scope.Container(c.Labels, c.Networks) {
			result = append(result, c)
		}
	}
	return result, nil
}
