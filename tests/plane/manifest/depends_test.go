package manifest_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

const stack = `services:
  app:
    image: nginx
    depends_on:
      db: {condition: service_healthy}
      migrate: {condition: service_completed_successfully}
      cache: {required: false}
  cache: {image: redis}
  db: {image: postgres}
  migrate: {image: alpine, depends_on: [db]}
`

func TestComposeDependenciesSetTheOrder(t *testing.T) {
	result, err := converter.New().Convert(context.Background(),
		converter.ConvertInput{ComposeYAML: stack, Name: "s", ProjectID: "p"})
	if err != nil {
		t.Fatal(err)
	}
	app := result.Manifests[0]
	want := []manifest.Dependency{
		{Name: "s-cache", Optional: true},
		{Name: "s-db", Condition: manifest.DependsHealthy},
		{Name: "s-migrate", Condition: manifest.DependsCompleted},
	}
	if !slices.Equal(app.Spec.DependsOn, want) {
		t.Errorf("dependencies = %+v", app.Spec.DependsOn)
	}
	order, err := manifest.Order(result.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, i := range order {
		names = append(names, result.Manifests[i].Metadata.Name)
	}
	if !slices.Equal(names, []string{"s-cache", "s-db", "s-migrate", "s-app"}) {
		t.Errorf("order = %v", names)
	}
	for _, m := range result.Manifests {
		if restart := m.Spec.Scaling.Restart; (restart == "never") != (m.Metadata.Name == "s-migrate") {
			t.Errorf("%s restarts %q", m.Metadata.Name, restart)
		}
	}
	for name, bad := range map[string]string{
		"unknown": "services:\n  a: {image: x, depends_on: [b]}\n",
		"cycle":   "services:\n  a: {image: x, depends_on: [b]}\n  b: {image: x, depends_on: [a]}\n",
	} {
		result, err := converter.New().Convert(context.Background(),
			converter.ConvertInput{ComposeYAML: bad, Name: "s", ProjectID: "p"})
		if err == nil {
			_, err = manifest.Order(result.Manifests)
		}
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDependenciesAreReadStrictly(t *testing.T) {
	const head = "apiVersion: tidefly/v1\nkind: service\nmetadata: {name: a}\nspec:\n  container: {image: a}\n"
	if _, err := manifest.Normalize([]byte(head + "  dependsOn: [db, {name: c, condition: service_healthy}]\n")); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{
		head + "  dependsOn: [{name: db, when: later}]\n",
		`{"apiVersion":"tidefly/v1","kind":"service","spec":{"dependsOn":[{"name":"db","when":"later"}]}}`,
	} {
		if _, err := manifest.Normalize([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// deps is a runtime with one container.
type deps struct {
	runtime.Runtime
	service string
	details runtime.ContainerDetails
}

func (d deps) ListContainers(context.Context, bool) ([]runtime.Container, error) {
	return []runtime.Container{{ID: "c", Status: d.details.Status, Labels: map[string]string{"tidefly.service": d.service}}}, nil
}

func (d deps) GetContainer(context.Context, string) (*runtime.ContainerDetails, error) {
	return &d.details, nil
}

func TestDependenciesHoldServicesBack(t *testing.T) {
	db := open(t)
	project := uuid.NewString()
	name := "d" + uuid.NewString()
	svc := &models.Service{ID: uuid.New(), Name: name, ProjectID: project, ManifestService: true, Status: models.ServiceStatusRunning}
	if err := db.Create(svc).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(svc) })

	const running, exited = runtime.StatusRunning, runtime.StatusExited
	for _, c := range []struct {
		condition, health string
		status            runtime.ContainerStatus
		exit              int
		met, wait         bool
	}{
		{condition: manifest.DependsStarted, status: running, met: true},
		{condition: manifest.DependsHealthy, status: running, health: "healthy", met: true},
		{condition: manifest.DependsHealthy, status: running, health: "starting", wait: true},
		{condition: manifest.DependsHealthy, status: running, health: "unhealthy"},
		{condition: manifest.DependsHealthy, status: running},
		{condition: manifest.DependsCompleted, status: exited, met: true},
		{condition: manifest.DependsCompleted, status: exited, exit: 1},
		{condition: manifest.DependsCompleted, status: running, wait: true},
	} {
		rt := deps{service: name}
		rt.details.Status, rt.details.Health, rt.details.ExitCode = c.status, c.health, c.exit
		wait, err := manifest.CheckDependencies(context.Background(), db, rt, project,
			[]manifest.Dependency{{Name: name, Condition: c.condition}})
		if (err == nil) != c.met || wait != c.wait || err != nil && !errors.Is(err, manifest.ErrDependency) {
			t.Errorf("%+v: wait = %v, err = %v", c, wait, err)
		}
	}
	// Another project's service does not count.
	_, err := manifest.CheckDependencies(context.Background(), db, deps{service: name}, uuid.NewString(),
		[]manifest.Dependency{{Name: name}})
	if !errors.Is(err, manifest.ErrDependency) {
		t.Errorf("foreign project: %v", err)
	}
}
