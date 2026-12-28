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
			events := []runtime.ContainerEvent{event}
			// Podman reports no stop, it only remembers that one was asked for.
			if event.Type == runtime.EventDie && p.stopped(ctx, msg.Actor.ID) {
				stop := event
				stop.Type, stop.Status = runtime.EventStop, runtime.EventToStatus(runtime.EventStop)
				events = append(events, stop)
			}
			for _, e := range events {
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

// stopped reports whether the container was stopped or killed by request. A
// crash leaves no such mark, nor does a container that is gone already.
func (p *Runtime) stopped(ctx context.Context, id string) bool {
	in, err := p.inspect(ctx, id)
	return err == nil && in.State != nil && in.State.StoppedByUser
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
