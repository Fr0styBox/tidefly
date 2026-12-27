package jobs_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// member saves a service of a Compose stack, known there by key.
func member(t *testing.T, db *gorm.DB, network, key string, exposed bool) *runtime.NetworkLink {
	t.Helper()
	expose := ""
	if exposed {
		expose = `,"expose":{"port":80}`
	}
	svc := &models.Service{
		ID: uuid.New(), Name: "s" + uuid.NewString(), ProjectID: uuid.NewString(),
		ManifestJSON: fmt.Sprintf(`{"spec":{"link":{"network":%q,"alias":%q}%s}}`, network, key, expose),
	}
	create(t, db, svc)
	t.Cleanup(func() { db.Unscoped().Delete(svc) })
	return &runtime.NetworkLink{Network: network, Alias: key}
}

// A public service must not stand in for one of a stack while that is down.
func TestKeysOfPublicStacksAreNotPublicNames(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	public := func(name, project string) *models.Service {
		return &models.Service{ID: uuid.New(), Name: name, ProjectID: project}
	}
	key := func() string { return "k" + uuid.NewString() }

	pub, closed, taken := key(), key(), key()
	member(t, db, "net-"+pub, "web", true)
	member(t, db, "net-"+pub, pub, false)
	quiet := member(t, db, "net-"+closed, closed, false)

	for name, c := range map[string]struct {
		asked   string
		refused bool
	}{
		"key of a public stack":  {asked: pub, refused: true},
		"in other letters":       {asked: strings.ToUpper(pub), refused: true},
		"key of a private stack": {asked: closed},
	} {
		err := manifest.CheckName(ctx, db, host{}, public(c.asked, uuid.NewString()), true)
		if errors.Is(err, manifest.ErrNameRefused) != c.refused {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := manifest.CheckName(ctx, db, host{}, public(pub, uuid.NewString()), false); err != nil {
		t.Errorf("a private service: %v", err)
	}

	outside := public(taken, "") // without a project, so on the proxy network
	create(t, db, outside)
	t.Cleanup(func() { db.Unscoped().Delete(outside) })
	link := func(network string) *runtime.NetworkLink {
		return &runtime.NetworkLink{Network: network, Alias: strings.ToUpper(taken)}
	}
	if err := manifest.CheckKeys(ctx, db, link("net-new"), true); !errors.Is(err, manifest.ErrNameRefused) {
		t.Errorf("new public stack: err = %v", err)
	}
	if err := manifest.CheckKeys(ctx, db, link("net-new"), false); err != nil {
		t.Errorf("new private stack: err = %v", err)
	}
	// Exposing a private stack checks the keys of all its services.
	member(t, db, "net-"+closed, taken, false)
	if err := manifest.CheckKeys(ctx, db, quiet, true); !errors.Is(err, manifest.ErrNameRefused) {
		t.Errorf("stack becoming public: err = %v", err)
	}
	if err := manifest.Free(ctx, db, host{}, outside, taken); err != nil {
		t.Errorf("an existing pair keeps running: %v", err)
	}
}
