package webhook

import (
	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"gorm.io/gorm"
)

type Handler struct {
	integrations *git.Store
	store        *Store
	svc          *Service
	queue        *river.Client[pgx.Tx]
	log          *logger.Logger
}

func NewHandler(db *gorm.DB, queue *river.Client[pgx.Tx], log *logger.Logger, svc *Service) *Handler {
	return &Handler{
		store:        NewStore(db),
		integrations: git.NewStore(db),
		svc:          svc,
		queue:        queue,
		log:          log,
	}
}
