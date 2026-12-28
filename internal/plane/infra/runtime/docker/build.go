package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/docker/docker/api/types/build"
)

func (d *Runtime) BuildImage(ctx context.Context, tag string, dockerfile string) error {
	buf := new(bytes.Buffer)
	tw := tar.NewWriter(buf)
	if err := tw.WriteHeader(&tar.Header{Name: "Dockerfile", Size: int64(len(dockerfile)), Mode: 0o644}); err != nil {
		return fmt.Errorf("docker build context: %w", err)
	}
	if _, err := tw.Write([]byte(dockerfile)); err != nil {
		return fmt.Errorf("docker build context: %w", err)
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("docker build context: %w", err)
	}
	return d.BuildImageFromContext(ctx, tag, "Dockerfile", buf)
}

func (d *Runtime) BuildImageFromContext(ctx context.Context, tag string, dockerfilePath string, buildCtx *bytes.Buffer) error {
	resp, err := d.client.ImageBuild(
		ctx, buildCtx, build.ImageBuildOptions{
			Tags:        []string{tag},
			Dockerfile:  dockerfilePath,
			Remove:      true,
			ForceRemove: true,
		},
	)
	if err != nil {
		return fmt.Errorf("docker build %q: %w", tag, err)
	}
	defer func() { _ = resp.Body.Close() }()

	// A failed step only shows in the output.
	dec := json.NewDecoder(resp.Body)
	for {
		var line struct {
			Error string `json:"error"`
		}
		if err := dec.Decode(&line); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("docker build %q: %w", tag, err)
		}
		if line.Error != "" {
			return fmt.Errorf("docker build %q: %s", tag, line.Error)
		}
	}
}
