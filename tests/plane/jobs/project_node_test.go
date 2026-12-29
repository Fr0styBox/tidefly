package jobs_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
)

func TestProjectsKeepTheirServer(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	id := project(t, db)

	refused := errors.New("no answer from the database")
	if _, err := jobs.ProjectNode(ctx, db, id, func() (string, error) { return "", refused }); !errors.Is(err, refused) {
		t.Fatalf("err = %v", err)
	}

	// Two first deploys at once: both are told the same server.
	var wg sync.WaitGroup
	var both sync.WaitGroup
	both.Add(2)
	var got [2]string
	for i, worker := range []string{"one", "two"} {
		wg.Go(func() {
			node, err := jobs.ProjectNode(ctx, db, id, func() (string, error) {
				both.Done()
				both.Wait()
				return worker, nil
			})
			if err != nil {
				t.Error(err)
			}
			got[i] = node
		})
	}
	wg.Wait()
	if got[0] == "" || got[0] != got[1] {
		t.Errorf("servers = %q", got)
	}

	node, err := jobs.ProjectNode(ctx, db, id, func() (string, error) {
		t.Error("chose again")
		return "", nil
	})
	if err != nil || node != got[0] {
		t.Errorf("node = %q, %v", node, err)
	}
}
