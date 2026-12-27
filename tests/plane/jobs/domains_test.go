package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestDomainsBelongToOneService(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	base := uuid.NewString() + ".example.org"
	mine, theirs, legacy := uuid.New(), uuid.New(), uuid.New()
	create(t, db, &models.Service{ID: mine, Name: "n" + uuid.NewString()})
	create(t, db, &models.Service{ID: theirs, Name: "n" + uuid.NewString()})
	create(t, db, &models.Service{
		ID: legacy, Name: "n" + uuid.NewString(),
		ManifestJSON: `{"spec":{"expose":{"domain":"Old.` + base + `"}}}`,
	})
	if err := manifest.ReserveDomains(ctx, db, []string{"dashboard." + base}); err != nil {
		t.Fatal(err)
	}

	claim := func(id uuid.UUID, domain string, refused bool) {
		t.Helper()
		err := manifest.ClaimDomain(ctx, db, id, domain)
		if errors.Is(err, manifest.ErrDomainRefused) != refused || (!refused && err != nil) {
			t.Errorf("claim %q: err = %v", domain, err)
		}
	}
	claim(mine, "web."+base, false)
	claim(mine, "WEB."+base, false)
	claim(theirs, "web."+base, true)
	claim(theirs, "old."+base, true)
	claim(theirs, "dashboard."+base, true)
	claim(theirs, "Dashboard."+base, true)
	claim(theirs, "a."+base+"`) || PathPrefix(`/", true)
	claim(theirs, "", false)

	if err := manifest.ReleaseDomains(ctx, db, mine, "new."+base); err != nil {
		t.Fatal(err)
	}
	claim(theirs, "web."+base, false)
	if err := db.Delete(&models.Service{}, "id = ?", theirs).Error; err != nil {
		t.Fatal(err)
	}
	claim(mine, "web."+base, false)
}

func TestStackWithATakenDomainClaimsNoVolume(t *testing.T) {
	db := open(t)
	mine := project(t, db)
	domain := uuid.NewString() + ".example.org"
	create(t, db, &models.Service{
		ID: uuid.New(), Name: "n" + uuid.NewString(), ManifestJSON: `{"spec":{"expose":{"domain":"` + domain + `"}}}`,
	})
	first := models.Service{ID: uuid.New(), Name: uuid.NewString(), ProjectID: mine, ManifestService: true}
	create(t, db, &first)
	volume := uuid.NewString()
	withVolume := stackManifest(uuid.NewString())
	withVolume.Spec.Container.Volumes = []manifest.VolumeSpec{{Name: volume, MountPath: "/data"}}
	taken := stackManifest(uuid.NewString())
	taken.Spec.Expose = &manifest.ExposeSpec{Domain: domain}

	_, err := jobs.StackServices(context.Background(), db, mounted{}, first,
		[]*manifest.ServiceManifest{withVolume, taken})
	if !errors.Is(err, manifest.ErrDomainRefused) {
		t.Fatalf("err = %v", err)
	}
	err = db.First(&models.VolumeOwner{}, "name = ?", volume).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("a refused stack claimed its volume: %v", err)
	}
}
