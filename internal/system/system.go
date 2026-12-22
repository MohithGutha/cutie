// Package system reads the machine's CPU and memory use, shown in the header so you
// can see what your agents cost the machine as well as Claude.
package system

import (
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

// Stats is one reading of the machine's load.
type Stats struct {
	CPU      float64 // share of all cores busy since the previous reading, 0–1
	MemUsed  uint64  // bytes in use (total minus what is available to new programs)
	MemTotal uint64  // bytes of physical memory
}

// MemFrac is the share of memory in use, 0–1.
func (s Stats) MemFrac() float64 {
	if s.MemTotal == 0 {
		return 0
	}
	return float64(s.MemUsed) / float64(s.MemTotal)
}

// Fetch reads CPU and memory use. CPU is averaged over the time since the previous
// call (the first call: since the program started), so it never blocks to sample.
func Fetch() (Stats, error) {
	pct, err := cpu.Percent(0, false)
	if err != nil {
		return Stats{}, err
	}
	vm, err := mem.VirtualMemory()
	if err != nil {
		return Stats{}, err
	}
	s := Stats{MemUsed: vm.Used, MemTotal: vm.Total}
	if len(pct) > 0 {
		s.CPU = pct[0] / 100
	}
	return s, nil
}
