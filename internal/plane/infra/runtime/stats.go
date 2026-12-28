package runtime

// Stats is one reading of what a running container uses.
type Stats struct {
	// CPUPercent counts one core as 100.
	CPUPercent float64
	MemPercent float64
	MemUsage   uint64
	MemLimit   uint64
	NetworkRx  uint64
	NetworkTx  uint64
	BlockRead  uint64
	BlockWrite uint64
	PIDs       uint64
}
