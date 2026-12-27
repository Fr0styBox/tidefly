package jobs_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// host has the listed containers and remembers what was removed.
type host struct {
	runtime.Runtime
	containers []runtime.Container
	removed    *[]string
}

func (h host) ListAllContainers(context.Context) ([]runtime.Container, error) {
	return h.containers, nil
}

func (h host) DeleteContainer(_ context.Context, id string, _ bool) error {
	*h.removed = append(*h.removed, id)
	return nil
}

func held(name string, serviceID uuid.UUID) runtime.Container {
	labels := map[string]string{}
	if serviceID != uuid.Nil {
		labels[runtime.LabelServiceID] = serviceID.String()
	}
	return runtime.Container{ID: "id-" + name, Name: name, Labels: labels}
}

func TestNamesThatWouldReachSomethingElse(t *testing.T) {
	db := open(t)
	svc := models.Service{ID: uuid.New(), Name: "n" + uuid.NewString()}
	create(t, db, &svc)
	other := models.Service{ID: uuid.New(), Name: "n" + uuid.NewString()}
	create(t, db, &other)
	mine, theirs, unmanaged := "c"+uuid.NewString(), "c"+uuid.NewString(), "c"+uuid.NewString()
	rt := host{containers: []runtime.Container{held(mine, svc.ID), held(theirs, other.ID), held(unmanaged, uuid.Nil)}}

	for _, c := range []struct {
		name    string
		public  bool
		refused bool
	}{
		{name: svc.Name},
		{name: "my_db-" + mine},
		{name: "evil.example.com", refused: true},
		{name: strings.Repeat("a", 64), refused: true},
		{name: "-a", refused: true},
		{name: mine},
		{name: theirs, refused: true},
		{name: unmanaged, refused: true},
		{name: strings.ToUpper(unmanaged), refused: true},
		{name: other.Name, refused: true},
		{name: strings.ToUpper(other.Name), refused: true},
		{name: "tidefly_backend", refused: true},
		{name: "postgres", public: true, refused: true},
		{name: "crowdsec", public: true, refused: true},
	} {
		asked := models.Service{ID: svc.ID, Name: c.name}
		err := manifest.CheckName(context.Background(), db, rt, &asked, c.public)
		if errors.Is(err, manifest.ErrNameRefused) != c.refused {
			t.Errorf("%q (public %v): err = %v", c.name, c.public, err)
		}
	}
}

func TestReplicasSkipTakenNumbers(t *testing.T) {
	db := open(t)
	svc := models.Service{ID: uuid.New(), Name: "n" + uuid.NewString()}
	create(t, db, &svc)
	create(t, db, &models.Service{ID: uuid.New(), Name: svc.Name + "-3"})
	rt := host{containers: []runtime.Container{held(svc.Name+"-2", svc.ID)}}
	name, err := manifest.NextReplica(context.Background(), db, rt, &svc)
	if err != nil || name != svc.Name+"-4" {
		t.Errorf("name = %q, %v", name, err)
	}
}

func TestOnlyContainersOfTheSameServiceGiveWay(t *testing.T) {
	id := uuid.New()
	spec := func(name string) runtime.ContainerSpec {
		return runtime.ContainerSpec{Name: name, Labels: map[string]string{runtime.LabelServiceID: id.String()}}
	}
	removed := []string{}
	rt := host{
		containers: []runtime.Container{held("mine", id), held("theirs", uuid.New()), held("unmanaged", uuid.Nil)},
		removed:    &removed,
	}
	for name, taken := range map[string]bool{"mine": false, "theirs": true, "unmanaged": true, "new": false} {
		if err := runtime.MakeRoom(context.Background(), rt, spec(name)); errors.Is(err, runtime.ErrNameTaken) != taken {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	err := runtime.MakeRoom(context.Background(), rt, runtime.ContainerSpec{Name: "unmanaged"})
	if !errors.Is(err, runtime.ErrNameTaken) {
		t.Errorf("a spec without a service replaces a container: %v", err)
	}
	if !slices.Equal(removed, []string{"id-mine"}) {
		t.Errorf("removed = %v", removed)
	}
}

func TestServicesWithADotKeepRunning(t *testing.T) {
	db := open(t)
	svc := models.Service{ID: uuid.New(), Name: "old." + uuid.NewString()}
	create(t, db, &svc)
	if err := manifest.Free(context.Background(), db, host{}, &svc, svc.Name); err != nil {
		t.Errorf("err = %v", err)
	}
}
