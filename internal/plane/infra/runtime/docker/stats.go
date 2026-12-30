package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/moby/moby/client"
)

type statsSample struct {
	CPUStats    cpuStats `json:"cpu_stats"`
	PreCPUStats cpuStats `json:"precpu_stats"`
	MemoryStats struct {
		Usage uint64 `json:"usage"`
		Limit uint64 `json:"limit"`
		Stats struct {
			// The file cache the kernel can drop, under cgroup v2 and v1.
			InactiveFile      uint64 `json:"inactive_file"`
			TotalInactiveFile uint64 `json:"total_inactive_file"`
		} `json:"stats"`
	} `json:"memory_stats"`
	Networks map[string]struct {
		RxBytes uint64 `json:"rx_bytes"`
		TxBytes uint64 `json:"tx_bytes"`
	} `json:"networks"`
	BlkioStats struct {
		IOServiceBytesRecursive []struct {
			Op    string `json:"op"`
			Value uint64 `json:"value"`
		} `json:"io_service_bytes_recursive"`
	} `json:"blkio_stats"`
	PidsStats struct {
		Current uint64 `json:"current"`
	} `json:"pids_stats"`
}

type cpuStats struct {
	CPUUsage struct {
		TotalUsage uint64 `json:"total_usage"`
	} `json:"cpu_usage"`
	SystemCPUUsage uint64 `json:"system_cpu_usage"`
	OnlineCPUs     int    `json:"online_cpus"`
}

func (d *Runtime) ContainerStats(ctx context.Context, id string) (runtime.Stats, error) {
	// Without streaming the daemon waits for a second sample by itself.
	resp, err := d.client.ContainerStats(ctx, id, client.ContainerStatsOptions{IncludePreviousSample: true})
	if err != nil {
		return runtime.Stats{}, fmt.Errorf("docker stats: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	return ReadStats(resp.Body)
}

// ReadStats reads the first sample of a Docker stats response that has a
// predecessor to compare the CPU use with.
func ReadStats(r io.Reader) (runtime.Stats, error) {
	dec := json.NewDecoder(r)
	var s statsSample
	if err := dec.Decode(&s); err != nil {
		return runtime.Stats{}, fmt.Errorf("read stats: %w", err)
	}
	// A stopped container has empty stats, which must not count as no load.
	if s.CPUStats.SystemCPUUsage == 0 {
		return runtime.Stats{}, errors.New("no usable stats")
	}
	if s.PreCPUStats.SystemCPUUsage == 0 {
		if err := dec.Decode(&s); err != nil {
			return runtime.Stats{}, fmt.Errorf("read stats: %w", err)
		}
	}
	return s.stats(), nil
}

func (s *statsSample) stats() runtime.Stats {
	out := runtime.Stats{PIDs: s.PidsStats.Current, MemLimit: s.MemoryStats.Limit}
	used := float64(s.CPUStats.CPUUsage.TotalUsage) - float64(s.PreCPUStats.CPUUsage.TotalUsage)
	total := float64(s.CPUStats.SystemCPUUsage) - float64(s.PreCPUStats.SystemCPUUsage)
	if total > 0 {
		out.CPUPercent = used / total * float64(max(s.CPUStats.OnlineCPUs, 1)) * 100
	}
	m := s.MemoryStats
	out.MemUsage = m.Usage
	if cache := max(m.Stats.InactiveFile, m.Stats.TotalInactiveFile); cache < m.Usage {
		out.MemUsage -= cache
	}
	if m.Limit > 0 {
		out.MemPercent = float64(out.MemUsage) / float64(m.Limit) * 100
	}
	for _, n := range s.Networks {
		out.NetworkRx += n.RxBytes
		out.NetworkTx += n.TxBytes
	}
	for _, b := range s.BlkioStats.IOServiceBytesRecursive {
		// cgroup v2 reports the operations in lower case.
		switch strings.ToLower(b.Op) {
		case "read":
			out.BlockRead += b.Value
		case "write":
			out.BlockWrite += b.Value
		}
	}
	return out
}
