package ca_test

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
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

func TestTokenAdmitsOneWorker(t *testing.T) {
	db := open(t)
	svc := ca.New(db, nil)
	token, err := svc.CreateRegistrationToken(uuid.NewString(), "test")
	if err != nil {
		t.Fatal(err)
	}

	var stored models.WorkerRegistrationToken
	if err := db.First(&stored, token.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Token != "" || stored.TokenHash == token.Token {
		t.Fatal("token is stored in plaintext")
	}

	var admitted atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, err := svc.ConsumeRegistrationToken(token.Token, uuid.NewString()); err == nil {
				admitted.Add(1)
			}
		})
	}
	wg.Wait()
	if n := admitted.Load(); n != 1 {
		t.Fatalf("admitted %d workers, want 1", n)
	}
}

func TestExpiredToken(t *testing.T) {
	db := open(t)
	svc := ca.New(db, nil)
	token, err := svc.CreateRegistrationToken(uuid.NewString(), "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE worker_registration_tokens SET expires_at = now() - interval '1 minute' WHERE id = ?",
		token.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConsumeRegistrationToken(token.Token, uuid.NewString()); err == nil {
		t.Fatal("expired token accepted")
	}
}
