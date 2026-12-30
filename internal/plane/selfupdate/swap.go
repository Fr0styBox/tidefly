// Package selfupdate replaces the containers of Tidefly itself with newer ones.
// It speaks the Docker API, which Podman serves too.
package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
)

const (
	// healthWait is how long a new container has to get healthy.
	healthWait = 2 * time.Minute
	// settle is how long one without healthcheck has to keep running.
	settle = 5 * time.Second
	// reviveWait is how long the old container is tried again.
	reviveWait  = time.Minute
	stopSeconds = 30
	keptSuffix  = "_old"
)

// Client returns a client for the socket of the runtime, as DOCKER_HOST names it.
func Client() (*client.Client, error) {
	return client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
}

// Swap replaces the container called name with one of image that is set up the
// same way. Only one of the two runs at a time. A new one that does not get
// healthy is removed, and the old one serves again.
func Swap(ctx context.Context, cli *client.Client, name, image string) error {
	old, err := cli.ContainerInspect(ctx, name)
	if err != nil {
		return fmt.Errorf("inspect %q: %w", name, err)
	}
	config, networks, err := successor(ctx, cli, old, image)
	if err != nil {
		return err
	}
	kept := name + keptSuffix
	// Left over from an update that was cut off; the running one has the name.
	_ = cli.ContainerRemove(ctx, kept, container.RemoveOptions{Force: true})

	if err := cli.ContainerStop(ctx, old.ID, container.StopOptions{Timeout: new(stopSeconds)}); err != nil {
		// It may be down all the same.
		return errors.Join(fmt.Errorf("stop %q: %w", name, err), revive(context.WithoutCancel(ctx), cli, old.ID))
	}
	// From here on the old one has to come back, whatever happens to ctx.
	after := context.WithoutCancel(ctx)
	if err := cli.ContainerRename(after, old.ID, kept); err != nil {
		return errors.Join(fmt.Errorf("rename %q: %w", name, err), revive(after, cli, old.ID))
	}

	err = start(ctx, cli, name, config, old.HostConfig, networks)
	if err == nil {
		_ = cli.ContainerRemove(after, old.ID, container.RemoveOptions{Force: true})
		return nil
	}
	removed := cli.ContainerRemove(after, name, container.RemoveOptions{Force: true})
	back := cli.ContainerRename(after, old.ID, name)
	if back == nil {
		back = revive(after, cli, old.ID)
	} else {
		back = errors.Join(removed, back)
	}
	if back != nil {
		return errors.Join(err, fmt.Errorf("restore %q: %w", name, back))
	}
	return fmt.Errorf("the old %q serves again: %w", name, err)
}

// revive starts the old container again. Podman frees the ports of a container
// that failed to start only after a moment.
func revive(ctx context.Context, cli *client.Client, id string) error {
	for deadline := time.Now().Add(reviveWait); ; {
		err := cli.ContainerStart(ctx, id, container.StartOptions{})
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(time.Second)
	}
}

// start creates a container on its networks and waits until it is up.
func start(
	ctx context.Context, cli *client.Client, name string,
	config *container.Config, host *container.HostConfig, networks []endpoint,
) error {
	created, err := cli.ContainerCreate(ctx, config, host, first(host, networks), nil, name)
	if err != nil {
		return fmt.Errorf("create %q: %w", name, err)
	}
	if err := join(ctx, cli, created.ID, host, networks); err != nil {
		return err
	}
	if err := cli.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("start %q: %w", name, err)
	}
	return await(ctx, cli, created.ID)
}

func await(ctx context.Context, cli *client.Client, id string) error {
	deadline := time.Now().Add(healthWait)
	var since time.Time
	for {
		c, err := cli.ContainerInspect(ctx, id)
		if err != nil {
			return fmt.Errorf("inspect the new container: %w", err)
		}
		state := c.State
		switch {
		case !state.Running || state.Restarting:
			return fmt.Errorf("the new container stopped with exit code %d", state.ExitCode)
		case state.Health != nil && state.Health.Status == container.Healthy:
			return nil
		case state.Health != nil && state.Health.Status == container.Unhealthy:
			return errors.New("the healthcheck of the new container fails")
		case state.Health != nil && state.Health.Status != container.NoHealthcheck:
		case since.IsZero():
			since = time.Now()
		case time.Since(since) >= settle:
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the new container was not healthy within %s", healthWait)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
