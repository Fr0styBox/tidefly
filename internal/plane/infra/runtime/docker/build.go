package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/moby/moby/client"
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

func (d *Runtime) BuildImageFromContext(ctx context.Context, tag string, dockerfilePath string, buildCtx io.Reader) error {
	resp, err := d.client.ImageBuild(
		ctx, buildCtx, client.ImageBuildOptions{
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
	if err := streamError(resp.Body); err != nil {
		return fmt.Errorf("docker build %q: %w", tag, err)
	}
	return nil
}
