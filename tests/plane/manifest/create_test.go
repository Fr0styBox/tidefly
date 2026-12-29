package manifest_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestManifestServicesAreStoredUnderTheirName(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		t.Fatal(err)
	}
	queue, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	m := manifest.NewManager(db, queue, nil, nil, nil, nil)

	// An earlier version stored these without a name.
	nameless := &models.Service{ID: uuid.New(), ManifestService: true, Status: models.ServiceStatusFailed}
	if err := db.Create(nameless).Error; err != nil {
		t.Fatal(err)
	}
	names := []string{"m" + uuid.NewString(), "m" + uuid.NewString()}
	var queued []string // ids of the services with a deploy job
	t.Cleanup(func() {
		db.Unscoped().Delete(&models.Service{}, "id = ? OR name IN ?", nameless.ID, names)
		_, _ = pool.Exec(ctx, "DELETE FROM river_job WHERE args->>'service_id' = ANY($1)", queued)
	})
	of := func(name string) manifest.DeployInput {
		return manifest.DeployInput{ManifestJSON: fmt.Sprintf(`{"kind":"service","metadata":{"name":%q}}`, name)}
	}
	for _, name := range names {
		got, err := m.Create(ctx, of(name))
		if err != nil {
			t.Fatal(err)
		}
		queued = append(queued, got.Service.ID.String())
		if got.Service.Name != name {
			t.Errorf("stored as %q, want %q", got.Service.Name, name)
		}
	}
	if _, err := m.Create(ctx, of(names[0])); !errors.Is(err, manifest.ErrAlreadyExists) {
		t.Errorf("same name: err = %v", err)
	}
	for _, bad := range []manifest.DeployInput{of(""), of("a.example.com"), {ManifestJSON: "{"}} {
		if _, err := m.Create(ctx, bad); !errors.Is(err, manifest.ErrInvalidManifest) {
			t.Errorf("%s: err = %v", bad.ManifestJSON, err)
		}
	}
}

func open(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := testDSN()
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
	return db
}

func testDSN() string {
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		return dsn
	}
	return os.Getenv("DATABASE_URL")
}
