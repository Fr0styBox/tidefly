package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/docker/docker/api/types/container"
	dockerfilters "github.com/docker/docker/api/types/filters"
	dockerimage "github.com/docker/docker/api/types/image"
)

func (d *Runtime) ListImages(ctx context.Context) ([]runtime.Image, error) {
	list, err := d.client.ImageList(ctx, dockerimage.ListOptions{Filters: dockerfilters.Args{}})
	if err != nil {
		return nil, fmt.Errorf("docker list images: %w", err)
	}
	internalImages := map[string]bool{}
	if all, err := d.client.ContainerList(ctx, container.ListOptions{All: true}); err == nil {
		for _, ct := range all {
			if ct.Labels[runtime.LabelInternal] == runtime.LabelTrue {
				internalImages[normalizeImageRef(ct.Image)] = true
			}
		}
	}
	result := make([]runtime.Image, 0, len(list))
	for _, img := range list {
		if !hasRealTag(img.RepoTags) || isInternalImage(img.RepoTags, internalImages) {
			continue
		}
		id := img.ID
		if len(id) > 19 {
			id = id[7:19]
		}
		result = append(
			result, runtime.Image{
				ID:      id,
				Tags:    img.RepoTags,
				Size:    img.Size,
				Created: time.Unix(img.Created, 0),
			},
		)
	}
	return result, nil
}

func (d *Runtime) DeleteImage(ctx context.Context, id string, force bool) error {
	_, err := d.client.ImageRemove(ctx, id, dockerimage.RemoveOptions{Force: force})
	return err
}

func hasRealTag(tags []string) bool {
	for _, t := range tags {
		if t != "" && t != "<none>" && t != "<none>:<none>" {
			return true
		}
	}
	return false
}

func normalizeImageRef(ref string) string {
	ref = strings.TrimPrefix(ref, "docker.io/library/")
	ref = strings.TrimPrefix(ref, "docker.io/")
	return ref
}

func isInternalImage(tags []string, internal map[string]bool) bool {
	for _, t := range tags {
		if internal[t] || internal[normalizeImageRef(t)] {
			return true
		}
	}
	return false
}

func (d *Runtime) InspectImage(ctx context.Context, tag string) (*runtime.ImageInspect, error) {
	inspect, err := d.client.ImageInspect(ctx, tag)
	if err != nil {
		return nil, fmt.Errorf("docker inspect image %q: %w", tag, err)
	}
	return &runtime.ImageInspect{
		Cmd:        inspect.Config.Cmd,
		Entrypoint: inspect.Config.Entrypoint,
	}, nil
}

// pullError returns the failure a pull reports in its output.
func pullError(r io.Reader) error {
	dec := json.NewDecoder(r)
	for {
		var line struct {
			Error string `json:"error"`
		}
		if err := dec.Decode(&line); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		if line.Error != "" {
			return errors.New(line.Error)
		}
	}
}
