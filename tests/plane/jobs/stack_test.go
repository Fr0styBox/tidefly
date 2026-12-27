package jobs_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestStackServices(t *testing.T) {
	db := open(t)
	stack := uuid.NewString()
	first := models.Service{ID: uuid.New(), Name: stack, ProjectID: project(t, db), ManifestService: true}
	create(t, db, &first)
	manifests := []*manifest.ServiceManifest{stackManifest(stack + "-db"), stackManifest(stack + "-web")}

	var ids [2]uuid.UUID
	for attempt := range 2 {
		services, err := jobs.StackServices(context.Background(), db, mounted{}, first, manifests)
		if err != nil {
			t.Fatal(err)
		}
		if len(services) != 2 || services[0].ID != first.ID || services[1].ProjectID != first.ProjectID {
			t.Fatalf("services = %+v", services)
		}
		if attempt > 0 && services[1].ID != ids[1] {
			t.Error("a retry made a new service")
		}
		ids[1] = services[1].ID
	}

	other := models.Service{ID: uuid.New(), Name: uuid.NewString()}
	create(t, db, &other)
	fresh := models.Service{ID: uuid.New(), Name: uuid.NewString(), ManifestService: true}
	create(t, db, &fresh)
	manifests = []*manifest.ServiceManifest{stackManifest(uuid.NewString()), stackManifest(other.Name)}
	if _, err := jobs.StackServices(context.Background(), db, mounted{}, fresh, manifests); err == nil {
		t.Fatal("took over the name of another service")
	}
	var written int64
	db.Model(&models.Service{}).Where("name = ?", manifests[0].Metadata.Name).Count(&written)
	if written != 0 {
		t.Error("a refused stack left a service behind")
	}
}

func stackManifest(name string) *manifest.ServiceManifest {
	m := &manifest.ServiceManifest{APIVersion: "tidefly/v1", Kind: "service"}
	m.Metadata.Name = name
	m.Spec.Container.Image = "nginx"
	return m
}
