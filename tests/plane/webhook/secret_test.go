package webhook_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/webhook"
)

const appSecret = "0123456789012345678901234567890123456789"

// former encrypts like releases before the derived key did.
func former(t *testing.T, plaintext string) string {
	t.Helper()
	block, err := aes.NewCipher([]byte(appSecret[:32]))
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plaintext), nil))
}

func TestSecretRoundTrip(t *testing.T) {
	svc := webhook.NewService(appSecret)
	sealed, err := svc.EncryptSecret("signing")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.DecryptSecret(sealed); err != nil || got != "signing" {
		t.Fatalf("got %q, %v", got, err)
	}
	// Only the first 32 bytes counted before; the whole secret counts now.
	if _, err := webhook.NewService(appSecret[:32]).DecryptSecret(sealed); err == nil {
		t.Fatal("a shortened secret decrypts")
	}
}

func TestUpgradeSecrets(t *testing.T) {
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
	if err := db.Exec("DELETE FROM webhooks").Error; err != nil {
		t.Fatal(err)
	}
	good, broken := uuid.NewString(), uuid.NewString()
	project := uuid.NewString()
	if err := db.Create(&models.Project{ID: project, Name: project, NetworkName: project}).Error; err != nil {
		t.Fatal(err)
	}
	for id, secret := range map[string]string{good: former(t, "signing"), broken: "bm90IGVuY3J5cHRlZCBhdCBhbGw="} {
		hook := &models.Webhook{ID: id, ProjectID: project, CreatedBy: "u", Name: "w", Secret: secret}
		if err := db.Create(hook).Error; err != nil {
			t.Fatal(err)
		}
	}

	svc := webhook.NewService(appSecret)
	for range 2 {
		err := svc.UpgradeSecrets(context.Background(), db)
		if err == nil || !strings.Contains(err.Error(), broken) || strings.Contains(err.Error(), good) {
			t.Fatalf("error = %v, want only %s", err, broken)
		}
	}

	var hook models.Webhook
	if err := db.First(&hook, "id = ?", good).Error; err != nil {
		t.Fatal(err)
	}
	if got, err := svc.DecryptSecret(hook.Secret); err != nil || got != "signing" {
		t.Fatalf("got %q, %v", got, err)
	}
}
