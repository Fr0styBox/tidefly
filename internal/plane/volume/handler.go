package volume

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/deploy"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/danielgtaylor/huma/v2"
	"gorm.io/gorm"
)

type Handler struct {
	runtime  runtime.Runtime
	deployer *deploy.Deployer
	log      *logger.Logger
	db       *gorm.DB
	bus      *eventbus.Bus
	access   *access.Store
}

func NewHandler(rt runtime.Runtime, deployer *deploy.Deployer, db *gorm.DB, log *logger.Logger, bus *eventbus.Bus) *Handler {
	return &Handler{runtime: rt, deployer: deployer, log: log, db: db, bus: bus, access: access.NewStore(db)}
}

type containerRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type listOutput struct{ Body []runtime.Volume }
type deleteInput struct {
	ID string `path:"id"`
}
type containersInput struct {
	ID string `path:"id"`
}
type containersOutput struct{ Body []containerRef }

func (h *Handler) list(ctx context.Context, _ *struct{}) (*listOutput, error) {
	if access.UserID(ctx) == "" {
		return nil, huma.Error401Unauthorized("unauthorized")
	}
	list, err := h.runtime.ListVolumes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list volumes: %w", err)
	}
	managed := make([]runtime.Volume, 0, len(list))
	for _, v := range list {
		if access.IsManaged(v.Labels) {
			managed = append(managed, v)
		}
	}
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return nil, err
	}
	visible, err := h.access.VisibleVolumes(ctx, h.runtime, scope, managed)
	if err != nil {
		return nil, fmt.Errorf("check access: %w", err)
	}
	return &listOutput{Body: visible}, nil
}

func (h *Handler) delete(ctx context.Context, input *deleteInput) (*struct{}, error) {
	err := h.runtime.DeleteVolume(ctx, input.ID)
	h.log.Audit(ctx, logger.AuditEntry{Action: logger.AuditVolumeDelete, ResourceID: input.ID, Success: err == nil})
	if err != nil {
		return nil, fmt.Errorf("delete volume: %w", err)
	}
	if err := h.access.ReleaseVolume(ctx, input.ID); err != nil {
		return nil, err
	}
	h.bus.Publish(eventbus.Event{
		Type:    eventbus.EventVolumeDeleted,
		Topic:   eventbus.TopicVolumes,
		Payload: eventbus.VolumeDeletedPayload{Name: input.ID},
	})
	return nil, nil
}

func (h *Handler) containers(ctx context.Context, input *containersInput) (*containersOutput, error) {
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return nil, err
	}
	users, err := runtime.VolumeUsers(ctx, h.runtime)
	if err != nil {
		return nil, err
	}
	refs := make([]containerRef, 0)
	for _, c := range users {
		if c.MountsVolume(input.ID) && scope.Container(c.Labels, c.Networks) {
			refs = append(refs, containerRef{ID: c.ID, Name: c.Name})
		}
	}
	return &containersOutput{Body: refs}, nil
}
