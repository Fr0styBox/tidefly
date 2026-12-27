package project

import (
	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"gorm.io/gorm"
)

type Handler struct {
	svc     *Service
	runtime runtime.Runtime
	log     *logger.Logger
	access  *access.Store
}

func NewHandler(db *gorm.DB, rt runtime.Runtime, log *logger.Logger) *Handler {
	return &Handler{
		svc:     NewService(db),
		runtime: rt,
		log:     log,
		access:  access.NewStore(db),
	}
}
