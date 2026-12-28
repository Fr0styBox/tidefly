package podman

import (
	"context"
	"fmt"
	"maps"

	"github.com/codifystudios/podkit/api/types/events"
	"github.com/codifystudios/podkit/api/types/filters"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// Podman names some actions unlike Docker.
var relevantActions = map[string]runtime.ContainerEventType{
	"start":   runtime.EventStart,
	"died":    runtime.EventDie,
	"die":     runtime.EventDie,
	"kill":    runtime.EventKill,
	"restart": runtime.EventRestart,
	"pause":   runtime.EventPause,
	"unpause": runtime.EventUnpause,
	"remove":  runtime.EventDestroy,
	"destroy": runtime.EventDestroy,
	"create":  runtime.EventCreate,
	"oom":     runtime.EventOOM,
}

func (p *Runtime) EventStream(ctx context.Context) (<-chan runtime.ContainerEvent, <-chan error) {
	out := make(chan runtime.ContainerEvent, 32)
	errc := make(chan error, 1)

	go func() {
		defer close(out)
		f := filters.New()
		f.Add("type", "container")
		stream, err := p.c.Events(ctx, events.Options{Filters: f})
		if err != nil {
			errc <- fmt.Errorf("podman events: %w", err)
			return
		}
		defer func() { _ = stream.Close() }()

		// Containers that announced a restart and have not started since.
		restarting := map[string]bool{}
		for {
			msg, err := stream.Next()
			if err != nil {
				if ctx.Err() == nil {
					errc <- fmt.Errorf("podman event stream: %w", err)
				}
				return
			}
			event, ok := containerEvent(msg)
			if !ok {
				continue
			}
			for _, e := range p.complete(ctx, msg.Actor.ID, event, restarting) {
				select {
				case out <- e:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return out, errc
}

// complete adds what Docker reports and Podman does not: that a container ran
// out of memory, and that its end was asked for.
func (p *Runtime) complete(
	ctx context.Context, id string, event runtime.ContainerEvent, restarting map[string]bool,
) []runtime.ContainerEvent {
	switch event.Type {
	case runtime.EventRestart:
		// A requested restart says so before the container dies, one by the
		// restart policy only after.
		restarting[id] = true
	case runtime.EventStart, runtime.EventDestroy:
		delete(restarting, id)
	case runtime.EventDie:
		asked := p.asked.Take(id) || restarting[id]
		delete(restarting, id)
		events := []runtime.ContainerEvent{event}
		// A container that is gone already tells neither.
		if in, err := p.inspect(ctx, id); err == nil && in.State != nil {
			asked = asked || in.State.StoppedByUser
			if in.State.OOMKilled {
				events = []runtime.ContainerEvent{as(event, runtime.EventOOM), event}
			}
		}
		if asked {
			events = append(events, as(event, runtime.EventStop))
		}
		return events
	}
	return []runtime.ContainerEvent{event}
}

func as(e runtime.ContainerEvent, kind runtime.ContainerEventType) runtime.ContainerEvent {
	e.Type, e.Status = kind, runtime.EventToStatus(kind)
	return e
}

func containerEvent(msg events.Event) (runtime.ContainerEvent, bool) {
	kind, ok := relevantActions[msg.Action]
	if !ok || msg.Type != "container" || msg.Actor.Attributes[runtime.LabelInternal] == runtime.LabelTrue {
		return runtime.ContainerEvent{}, false
	}
	labels := maps.Clone(msg.Actor.Attributes)
	if code, ok := labels["containerExitCode"]; ok {
		labels["exitCode"] = code
	}
	return runtime.ContainerEvent{
		Type:        kind,
		ContainerID: shortID(msg.Actor.ID),
		Name:        labels["name"],
		Image:       labels["image"],
		Status:      runtime.EventToStatus(kind),
		Time:        msg.Time.Time,
		Labels:      labels,
	}, true
}
