package manifest

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// reachable returns a filter for the projects of the signed-in user.
// Administrators reach every project.
func (h *Handler) reachable(ctx context.Context) (func(projectID string) bool, error) {
	user := middleware.UserFromHumaCtx(ctx)
	if user == nil {
		return func(string) bool { return false }, nil
	}
	if user.Role == string(models.RoleAdmin) {
		return func(string) bool { return true }, nil
	}
	var ids []string
	if err := h.db.WithContext(ctx).Model(&models.ProjectMember{}).
		Where("user_id = ?", user.UserID).Pluck("project_id", &ids).Error; err != nil {
		return nil, fmt.Errorf("load memberships: %w", err)
	}
	member := make(map[string]bool, len(ids))
	for _, id := range ids {
		member[id] = true
	}
	return func(projectID string) bool { return member[projectID] }, nil
}

// load returns the service if the user reaches its project.
// Services of other projects are reported as missing.
func (h *Handler) load(ctx context.Context, id string) (*models.Service, error) {
	allowed, err := h.reachable(ctx)
	if err != nil {
		return nil, err
	}
	svc, err := h.mgr.Get(id)
	if err != nil || !allowed(svc.ProjectID) {
		return nil, huma404("service not found")
	}
	return svc, nil
}

// authorizeDeploy checks the target project and the chosen Git integration.
func (h *Handler) authorizeDeploy(ctx context.Context, projectID, integrationID string) error {
	allowed, err := h.reachable(ctx)
	if err != nil {
		return err
	}
	if !allowed(projectID) {
		return huma403("not a member of this project")
	}
	if integrationID == "" {
		return nil
	}
	user := middleware.UserFromHumaCtx(ctx)
	ok, err := h.integrations.UsableIn(ctx, integrationID, user.UserID, projectID)
	if err != nil {
		return err
	}
	if !ok {
		return huma403("git integration is not available in this project")
	}
	return nil
}
