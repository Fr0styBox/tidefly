package manifest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// ErrUnhealthy marks a new version that did not get ready. The old one stays.
var ErrUnhealthy = errors.New("new container is not healthy")

const (
	// readyWait caps the wait; a healthcheck usually gives its answer sooner.
	readyWait = 5 * time.Minute
	// settleTime is how long a container without healthcheck has to keep running.
	settleTime = 5 * time.Second
)

// StartSlot starts the next container of a blue-green service and gives it the
// name of the service once it is ready. Until then the old one alone answers to
// it. A container that does not get there is removed.
func StartSlot(ctx context.Context, rt runtime.Runtime, spec runtime.ContainerSpec) error {
	held := spec
	held.Alias, held.Expose = "", nil
	if spec.Link != nil {
		held.Link = &runtime.NetworkLink{Network: spec.Link.Network}
	}
	if err := rt.CreateContainer(ctx, held); err != nil {
		return fmt.Errorf("create container %q: %w", spec.Name, err)
	}
	err := awaitReady(ctx, rt, spec.Name)
	if err == nil {
		err = takeName(ctx, rt, spec)
	}
	if err != nil {
		_ = rt.DeleteContainer(context.WithoutCancel(ctx), spec.Name, true)
		return err
	}
	return nil
}

func awaitReady(ctx context.Context, rt runtime.Runtime, name string) error {
	deadline := time.Now().Add(readyWait)
	var runningSince time.Time
	for {
		c, err := rt.GetContainer(ctx, name)
		if err != nil {
			return fmt.Errorf("inspect %q: %w", name, err)
		}
		switch {
		case c.Status == runtime.StatusExited || c.Status == runtime.StatusDead:
			return fmt.Errorf("%w: %q exited with code %d", ErrUnhealthy, name, c.ExitCode)
		case c.Health == "unhealthy":
			return fmt.Errorf("%w: the healthcheck of %q fails", ErrUnhealthy, name)
		case c.Health == "healthy":
			return nil
		case c.Health != "":
		case c.Status != runtime.StatusRunning:
			return fmt.Errorf("%w: %q is %s", ErrUnhealthy, name, c.Status)
		case runningSince.IsZero():
			runningSince = time.Now()
		case time.Since(runningSince) >= settleTime:
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w: %q was not ready within %s", ErrUnhealthy, name, readyWait)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// takeName joins the networks of spec under its names. A runtime cannot rename
// a container on a network, so it leaves and joins again.
func takeName(ctx context.Context, rt runtime.Runtime, spec runtime.ContainerSpec) error {
	c, err := rt.GetContainer(ctx, spec.Name)
	if err != nil {
		return fmt.Errorf("inspect %q: %w", spec.Name, err)
	}
	// The stack comes before project and proxy, as when a container is created.
	for _, join := range []struct {
		link     *runtime.NetworkLink
		priority int
	}{
		{&runtime.NetworkLink{Network: spec.Network, Alias: spec.Alias}, 0},
		{spec.Link, 1},
		{spec.Expose, 0},
	} {
		if join.link == nil || join.link.Alias == "" {
			continue
		}
		if slices.Contains(c.Networks, join.link.Network) {
			if err := rt.DisconnectNetwork(ctx, c.ID, join.link.Network); err != nil {
				return err
			}
		}
		if err := rt.JoinNetwork(ctx, c.ID, *join.link, join.priority); err != nil {
			return err
		}
	}
	return nil
}

// LabelSlot names the blue-green slot a container was made for.
const LabelSlot = "tidefly.slot"

// Slots splits the containers of a service into those of the slot that serves
// and those of another one: a version that is still to prove itself or one that
// was left over. These get no traffic and are the first to go.
func Slots(svc *models.Service, containers []runtime.Container) (current, stale []runtime.Container) {
	for _, c := range containers {
		if c.Labels[LabelSlot] == svc.ActiveSlotName {
			current = append(current, c)
		} else {
			stale = append(stale, c)
		}
	}
	return current, stale
}

// SwitchSlot makes a started slot the serving one, in the record and on the
// route. From then on it stays, whatever happens to the rest of the deploy.
func SwitchSlot(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, slot, name string,
) error {
	old := svc.ActiveSlotName
	save := func(value string) error {
		svc.ActiveSlotName = value
		return db.WithContext(context.WithoutCancel(ctx)).Model(&models.Service{}).
			Where("id = ?", svc.ID).Update("active_slot", value).Error
	}
	if err := save(slot); err != nil {
		return fmt.Errorf("save slot of %q: %w", svc.Name, err)
	}
	if err := Reroute(ctx, db, rt, svc, func(c runtime.Container) bool { return c.Name == name }); err != nil {
		return errors.Join(err, save(old))
	}
	return nil
}
