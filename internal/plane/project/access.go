package project

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
)

// require reports projects of others as missing.
func (h *Handler) require(ctx context.Context, id string) error {
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return err
	}
	if !scope.Project(id) {
		return huma.Error404NotFound("project not found")
	}
	return nil
}
