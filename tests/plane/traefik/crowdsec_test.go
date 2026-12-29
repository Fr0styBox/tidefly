package traefik_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
)

func open(t *testing.T) *gorm.DB {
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
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestCrowdSecGuardsEveryRoute(t *testing.T) {
	db := open(t)

	for _, enabled := range []bool{true, false} {
		cfg, err := traefik.NewProvider(db, config.TraefikConfig{
			Enabled: true, BaseDomain: "example.com", CrowdSecEnabled: enabled, CrowdSecAPIKey: "key",
		}, false).Generate(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(cfg.HTTP.Routers) == 0 {
			t.Fatal("no routes")
		}
		for name, route := range cfg.HTTP.Routers {
			if slices.Contains(route.Middlewares, "tidefly-crowdsec") != enabled {
				t.Errorf("enabled=%v: %s uses %v", enabled, name, route.Middlewares)
			}
		}
		if _, ok := cfg.HTTP.Middlewares["tidefly-crowdsec"]; ok != enabled {
			t.Errorf("enabled=%v: middleware defined = %v", enabled, ok)
		}
	}
}
