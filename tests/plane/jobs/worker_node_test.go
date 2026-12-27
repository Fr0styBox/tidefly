package jobs_test

import (
	"context"
	"slices"
	"testing"

	agentpb "github.com/codifystudios/tidefly/internal/proto"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
)

type node struct{ removed []string }

func (n *node) ListContainers(context.Context, string) ([]*agentpb.Container, error) {
	return []*agentpb.Container{
		{Id: "mine", Labels: map[string]string{"tidefly.service-id": "a"}},
		{Id: "other", Labels: map[string]string{"tidefly.service-id": "b"}},
		{Id: "foreign"},
	}, nil
}

func (n *node) RemoveContainer(_ context.Context, _, id string, _ bool) error {
	n.removed = append(n.removed, id)
	return nil
}

func TestRemoveFromNode(t *testing.T) {
	n := &node{}
	if err := jobs.RemoveFromNode(context.Background(), n, "worker", "a"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(n.removed, []string{"mine"}) {
		t.Fatalf("removed = %v", n.removed)
	}
}
