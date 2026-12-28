package manifest

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// parseMemoryBytes parses Kubernetes-style memory quantities ("512Mi",
// "1Gi", "256M", or a plain byte count) into bytes. Returns ok=false for
// empty or unparseable input — callers should treat that as "no limit",
// not an error.
func parseMemoryBytes(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}

	multipliers := []struct {
		suffix string
		factor int64
	}{
		{"Ki", 1024},
		{"Mi", 1024 * 1024},
		{"Gi", 1024 * 1024 * 1024},
		{"Ti", 1024 * 1024 * 1024 * 1024},
		{"K", 1000},
		{"M", 1000 * 1000},
		{"G", 1000 * 1000 * 1000},
		{"T", 1000 * 1000 * 1000 * 1000},
	}

	for _, m := range multipliers {
		if strings.HasSuffix(s, m.suffix) {
			numPart := strings.TrimSuffix(s, m.suffix)
			n, err := strconv.ParseFloat(numPart, 64)
			if err != nil {
				return 0, false
			}
			return int64(n * float64(m.factor)), true
		}
	}

	// No recognized suffix — treat as a plain byte count.
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// parseCPUShares parses a CPU quantity ("0.5", "1", "500m" — Kubernetes
// millicore notation) into fractional cores. Returns ok=false for empty or
// unparseable input.
func parseCPUShares(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if strings.HasSuffix(s, "m") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "m"), 64)
		if err != nil {
			return 0, false
		}
		return n / 1000, true
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// localResources is what the runtime of the plane enforces.
func localResources(r *ResourceSpec) (out runtime.Resources) {
	if r == nil {
		return out
	}
	out.Memory, _ = parseMemoryBytes(r.MemoryLimit)
	out.CPUs, _ = parseCPUShares(r.CPULimit)
	out.MemoryReservation, _ = parseMemoryBytes(r.Memory)
	if cores, ok := parseCPUShares(r.CPU); ok {
		out.CPUShares = int64(cores * 1024)
	}
	return out
}

// minMemory is the least the runtimes accept.
const minMemory = 6 * 1024 * 1024

// checkResources refuses what a container could not be created with.
func checkResources(r *ResourceSpec) error {
	if r == nil {
		return nil
	}
	for _, q := range []struct {
		name, value string
		parse       func(string) (float64, bool)
		min         float64
	}{
		{"memory", r.Memory, memoryQuantity, minMemory},
		{"memoryLimit", r.MemoryLimit, memoryQuantity, minMemory},
		{"cpu", r.CPU, parseCPUShares, 0.01},
		{"cpuLimit", r.CPULimit, parseCPUShares, 0.01},
	} {
		if q.value == "" {
			continue
		}
		if n, ok := q.parse(q.value); !ok || !(n >= q.min) {
			return fmt.Errorf("%w: resources.%s %q is not a usable quantity", ErrInvalidManifest, q.name, q.value)
		}
	}
	local := localResources(r)
	if local.Memory > 0 && local.MemoryReservation > local.Memory {
		return fmt.Errorf("%w: resources.memory is above memoryLimit", ErrInvalidManifest)
	}
	return nil
}

func memoryQuantity(s string) (float64, bool) {
	n, ok := parseMemoryBytes(s)
	return float64(n), ok
}
