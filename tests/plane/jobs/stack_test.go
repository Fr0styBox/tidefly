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
	manifests := []*manifest.ServiceManifest{
		{Metadata: manifest.Metadata{Name: stack + "-db"}},
		{Metadata: manifest.Metadata{Name: stack + "-web"}},
	}

	var ids [2]uuid.UUID
	for attempt := range 2 {
		services, err := jobs.StackServices(context.Background(), db, first, manifests)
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
	manifests[1].Metadata.Name = other.Name
	if _, err := jobs.StackServices(context.Background(), db, first, manifests); err == nil {
		t.Error("took over the name of another service")
	}
}
