package jobs_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

func TestNewerJobsWin(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		t.Fatal(err)
	}
	queue, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	service := uuid.NewString()
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DELETE FROM river_job WHERE args->>'service_id' = $1", service) })
	insert := func(args river.JobArgs) int64 {
		job, err := queue.Insert(ctx, args, nil)
		if err != nil {
			t.Fatal(err)
		}
		return job.Job.ID
	}
	env := []manifest.EnvVar{{Name: "A", Value: "1"}}
	first := jobs.UpdateArgs{ServiceID: service, Image: "a:1", Domain: "a.test", Replicas: 2, Env: env}
	id := insert(first)
	left := func() jobs.UpdateArgs {
		p := first
		if err := jobs.Supersede(ctx, db, id, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	insert(jobs.UpdateArgs{ServiceID: service, Replicas: 3})
	if p := left(); p.Replicas != 0 || p.Image != "a:1" || p.Domain != "a.test" || !slices.Equal(p.Env, env) {
		t.Errorf("after newer replicas: %+v", p)
	}
	insert(jobs.RedeployArgs{ServiceID: service, ImageOverride: "a:2"})
	insert(jobs.UpdateArgs{ServiceID: service, Env: []manifest.EnvVar{}, Domain: "b.test"})
	if p := left(); p.Image != "" || p.Domain != "" || p.Env != nil {
		t.Errorf("after newer jobs: %+v", p)
	}
}
