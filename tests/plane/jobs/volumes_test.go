package jobs_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// mounted behaves like the runtimes: the list has no mounts or networks, only
// inspecting a container shows them.
type mounted struct {
	runtime.Runtime
	containers map[string]*runtime.ContainerDetails
	volumes    []runtime.Volume
}

func (m mounted) ListAllContainers(context.Context) ([]runtime.Container, error) {
	var list []runtime.Container
	for id := range m.containers {
		list = append(list, runtime.Container{ID: id})
	}
	return list, nil
}

func (m mounted) GetContainer(_ context.Context, id string) (*runtime.ContainerDetails, error) {
	return m.containers[id], nil
}

func (m mounted) ListVolumes(context.Context) ([]runtime.Volume, error) { return m.volumes, nil }

func container(projectID, volume string) *runtime.ContainerDetails {
	d := &runtime.ContainerDetails{Mounts: []runtime.Mount{{Volume: volume, Source: "/var/lib/x/_data"}}}
	d.Labels = map[string]string{"tidefly.project": projectID}
	return d
}

func TestCheckVolumes(t *testing.T) {
	db := open(t)
	mine, other := project(t, db), project(t, db)
	attached, own, orphan := uuid.NewString(), uuid.NewString(), uuid.NewString()
	recorded, fresh := uuid.NewString(), uuid.NewString()
	create(t, db, &models.VolumeOwner{Name: recorded, ProjectID: other})
	rt := mounted{
		containers: map[string]*runtime.ContainerDetails{
			"a": container(other, attached),
			"b": container(mine, own),
		},
		volumes: []runtime.Volume{{Name: attached}, {Name: own}, {Name: orphan}},
	}

	for _, c := range []struct {
		name, project, volume string
		ok                    bool
	}{
		{name: "new", project: mine, volume: fresh, ok: true},
		{name: "claimed by the first", project: other, volume: fresh},
		{name: "mounted by my container", project: mine, volume: own, ok: true},
		{name: "mounted elsewhere", project: mine, volume: attached},
		{name: "recorded for another", project: mine, volume: recorded},
		{name: "left over", project: mine, volume: orphan},
		{name: "reserved", project: mine, volume: "tidefly_postgres_data"},
		{name: "outside a project", project: "", volume: recorded, ok: true},
	} {
		err := jobs.CheckVolumes(context.Background(), db, rt, c.project, []manifest.VolumeSpec{{Name: c.volume}})
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
}

func TestStoredManifestsKeepTheirVolumes(t *testing.T) {
	db := open(t)
	owner, other := project(t, db), project(t, db)
	volume := uuid.NewString()
	svc := &models.Service{
		ID: uuid.New(), Name: uuid.NewString(), ProjectID: owner,
		ManifestJSON: `{"spec":{"container":{"volumes":[{"name":"` + volume + `"}]}}}`,
	}
	create(t, db, svc)
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(svc).Error; err != nil {
		t.Fatal(err)
	}
	err := jobs.CheckVolumes(context.Background(), db, mounted{}, other, []manifest.VolumeSpec{{Name: volume}})
	if err == nil {
		t.Error("another project took the volume of a deleted service")
	}
}
