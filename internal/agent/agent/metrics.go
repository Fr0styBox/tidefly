package agent

import (
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

// collectQuickMetrics returns the load that goes with a heartbeat.
func collectQuickMetrics() (cpuPercent, memPercent float64) {
	if pcts, err := cpu.Percent(0, false); err == nil && len(pcts) > 0 {
		cpuPercent = pcts[0]
	}
	if v, err := mem.VirtualMemory(); err == nil {
		memPercent = v.UsedPercent
	}
	return
}

// capacity reports absolute hardware capacity — sent once in AgentHello so
// the plane's scheduler can compute free headroom in cores/MB instead of
// just percentages (which aren't comparable across workers with different
// hardware).
func capacity() (cpuCores int32, memTotalMB int64) {
	if counted, err := cpu.Counts(true); err == nil {
		cpuCores = int32(counted)
	}
	if v, err := mem.VirtualMemory(); err == nil {
		memTotalMB = int64(v.Total / 1024 / 1024)
	}
	return
}
