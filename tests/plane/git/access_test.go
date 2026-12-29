package git_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestUsableIn(t *testing.T) {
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
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}

	owner, other := uuid.NewString(), uuid.NewString()
	shared, unshared := uuid.NewString(), uuid.NewString()
	in := &models.GitIntegration{ID: uuid.NewString(), UserID: owner, Name: "git", Provider: "github"}
	for _, v := range []any{in, &models.GitIntegrationShare{IntegrationID: in.ID, ProjectID: shared}} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name, user, project string
		want                bool
	}{
		{"owner", owner, unshared, true},
		{"shared with the project", other, shared, true},
		{"not shared with the project", other, unshared, false},
	}
	store := git.NewStore(db)
	for _, tt := range tests {
		got, err := store.UsableIn(context.Background(), in.ID, tt.user, tt.project)
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("%s: usable = %v, want %v", tt.name, got, tt.want)
		}
	}
}
