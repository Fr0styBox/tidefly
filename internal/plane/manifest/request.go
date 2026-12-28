package manifest

// RequestFromResources converts a ResolvedManifest's resource requests
// (not limits — requests are what the scheduler should reserve) into a
// scheduler.ResourceRequest-shaped pair. Returns zero values (meaning "no
// hard requirement") when unset or unparseable.
func RequestFromResources(r *ResourceSpec) (cpuCores, memMB float64) {
	if r == nil {
		return 0, 0
	}
	if cores, ok := parseCPUShares(r.CPU); ok {
		cpuCores = cores
	}
	if bytes, ok := parseMemoryBytes(r.Memory); ok {
		memMB = float64(bytes) / (1024 * 1024)
	}
	return cpuCores, memMB
}
