// Package collect reads what the machine and its user are doing.
package collect

import (
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"

	"status-neko/internal/model"
)

// ResourceCollector samples CPU, memory and GPU usage.
type ResourceCollector struct {
	gpu *gpuSampler
}

// NewResourceCollector primes the CPU counters so the first sample reports
// usage since this call, not since boot.
func NewResourceCollector() *ResourceCollector {
	_, _ = cpu.Percent(0, false)
	return &ResourceCollector{gpu: newGPUSampler()}
}

// Sample reads the current usage.
func (c *ResourceCollector) Sample() model.Resource {
	var r model.Resource
	if pct, err := cpu.Percent(0, false); err == nil && len(pct) > 0 {
		r.CPUPct = clampPct(pct[0])
	}
	if vm, err := mem.VirtualMemory(); err == nil {
		r.MemUsedBytes = vm.Used
		r.MemTotalBytes = vm.Total
		r.MemPct = clampPct(vm.UsedPercent)
	}
	r.GPUPct = c.gpu.sample()
	return r
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
