package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// Load returns the usage that the metric of an autoscaled service stands for.
// Requests are not measured, so nothing scales by them.
func Load(metric string, cpu, memory float64) (float64, bool) {
	switch metric {
	case "cpu":
		return cpu, true
	case "memory":
		return memory, true
	}
	return 0, false
}

// Unchanged reports whether a service is still running what was read, so that a
// replica is not added beside a deploy.
func Unchanged(ctx context.Context, db *gorm.DB, svc *models.Service) (bool, error) {
	var n int64
	err := db.WithContext(ctx).Model(&models.Service{}).
		Where("id = ? AND status = ? AND manifest_json = ?", svc.ID, models.ServiceStatusRunning, svc.ManifestJSON).
		Count(&n).Error
	return n > 0, err
}

type dockerStats struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs     int    `json:"online_cpus"`
	} `json:"cpu_stats"`
	PreCPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`
	MemoryStats struct {
		Usage uint64 `json:"usage"`
		Limit uint64 `json:"limit"`
		Stats struct {
			// The file cache the kernel can drop, under cgroup v2 and v1.
			InactiveFile      uint64 `json:"inactive_file"`
			TotalInactiveFile uint64 `json:"total_inactive_file"`
		} `json:"stats"`
	} `json:"memory_stats"`
}

// ReadStats returns CPU and memory use in percent from the stats of a runtime.
func ReadStats(r io.Reader) (cpu, memory float64, err error) {
	dec := json.NewDecoder(r)
	var first json.RawMessage
	if err := dec.Decode(&first); err != nil {
		return 0, 0, fmt.Errorf("read stats: %w", err)
	}
	var ds dockerStats
	if err := json.Unmarshal(first, &ds); err == nil && ds.CPUStats.SystemCPUUsage > 0 {
		// CPU use is the difference between two samples, and the first one of
		// a Docker stream has nothing to compare with.
		if ds.PreCPUStats.SystemCPUUsage == 0 {
			if err := dec.Decode(&ds); err != nil {
				return 0, 0, fmt.Errorf("read stats: %w", err)
			}
		}
		used := float64(ds.CPUStats.CPUUsage.TotalUsage) - float64(ds.PreCPUStats.CPUUsage.TotalUsage)
		total := float64(ds.CPUStats.SystemCPUUsage) - float64(ds.PreCPUStats.SystemCPUUsage)
		if total > 0 {
			cpu = used / total * float64(max(ds.CPUStats.OnlineCPUs, 1)) * 100
		}
		if m := ds.MemoryStats; m.Limit > 0 {
			used := m.Usage
			if cache := max(m.Stats.InactiveFile, m.Stats.TotalInactiveFile); cache < used {
				used -= cache
			}
			memory = float64(used) / float64(m.Limit) * 100
		}
		return cpu, memory, nil
	}
	var podman struct {
		CPU     *float64 `json:"CPU"`
		MemPerc *float64 `json:"MemPerc"`
	}
	// A stopped container has empty stats, which must not count as no load.
	if err := json.Unmarshal(first, &podman); err != nil || podman.CPU == nil || podman.MemPerc == nil {
		return 0, 0, errors.New("no usable stats")
	}
	return *podman.CPU, *podman.MemPerc, nil
}
