package jobs_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

type mounted struct {
	runtime.Runtime
	containers []runtime.Container
}

func (m mounted) ListAllContainers(context.Context) ([]runtime.Container, error) {
	return m.containers, nil
}

func TestCheckVolumes(t *testing.T) {
	db := open(t)
	mine, other := project(t, db), project(t, db)
	stored, attached, own := uuid.NewString(), uuid.NewString(), uuid.NewString()
	create(t, db, &models.Service{
		ID: uuid.New(), Name: uuid.NewString(), ProjectID: other,
		ManifestJSON: `{"spec":{"container":{"volumes":[{"name":"` + stored + `"}]}}}`,
	})
	rt := mounted{containers: []runtime.Container{
		{Labels: map[string]string{"tidefly.project": other}, Mounts: []runtime.Mount{{Source: attached}}},
		{Labels: map[string]string{"tidefly.project": mine}, Mounts: []runtime.Mount{{Source: own}}},
	}}

	for _, c := range []struct {
		project, volume string
		ok              bool
	}{
		{project: mine, volume: own, ok: true},
		{project: mine, volume: uuid.NewString(), ok: true},
		{project: mine, volume: stored},
		{project: mine, volume: attached},
		{project: mine, volume: "tidefly_postgres_data"},
		{project: "", volume: stored, ok: true}, // administrators' services
	} {
		err := jobs.CheckVolumes(context.Background(), db, rt, c.project, []manifest.VolumeSpec{{Name: c.volume}})
		if (err == nil) != c.ok {
			t.Errorf("%s in %q: err = %v", c.volume, c.project, err)
		}
	}
}
