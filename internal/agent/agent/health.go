package agent

import (
	"time"

	"github.com/docker/docker/api/types/container"

	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

func healthConfig(h *agentpb.Healthcheck) *container.HealthConfig {
	if h == nil {
		return nil
	}
	ms := func(v int64) time.Duration { return time.Duration(v) * time.Millisecond }
	return &container.HealthConfig{
		Test:        h.Test,
		Interval:    ms(h.IntervalMs),
		Timeout:     ms(h.TimeoutMs),
		Retries:     int(h.Retries),
		StartPeriod: ms(h.StartPeriodMs),
	}
}

func restartPolicy(name string) container.RestartPolicy {
	if name == "" {
		name = string(container.RestartPolicyUnlessStopped)
	}
	return container.RestartPolicy{Name: container.RestartPolicyMode(name)}
}
