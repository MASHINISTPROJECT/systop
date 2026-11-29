package main

import (
	"strconv"
	"strings"
)

// MemStats is a snapshot of /proc/meminfo, all values in bytes.
type MemStats struct {
	Total     uint64
	Free      uint64
	Available uint64
	Buffers   uint64
	Cached    uint64
	SwapTotal uint64
	SwapFree  uint64
}

// Used follows the "htop" definition: total minus what the kernel says is
// available, so page cache does not look like leaked memory.
func (m MemStats) Used() uint64 {
	if m.Available > 0 && m.Available < m.Total {
		return m.Total - m.Available
	}
	if m.Total > m.Free+m.Buffers+m.Cached {
		return m.Total - m.Free - m.Buffers - m.Cached
	}
	return 0
}

func (m MemStats) UsedPct() float64 {
	if m.Total == 0 {
		return 0
	}
	return float64(m.Used()) / float64(m.Total) * 100
}

// FreePct is the share of RAM that is completely unused (no cache, no buffers).
func (m MemStats) FreePct() float64 {
	if m.Total == 0 {
		return 0
	}
	return float64(m.Free) / float64(m.Total) * 100
}

// AvailPct is the share of RAM the kernel could hand out without swapping;
// it counts reclaimable page cache, so it is always >= FreePct.
func (m MemStats) AvailPct() float64 {
	if m.Total == 0 {
		return 0
	}
	return float64(m.Available) / float64(m.Total) * 100
}

func (m MemStats) SwapUsed() uint64 {
	if m.SwapTotal > m.SwapFree {
		return m.SwapTotal - m.SwapFree
	}
	return 0
}

func (m MemStats) SwapPct() float64 {
	if m.SwapTotal == 0 {
		return 0
	}
	return float64(m.SwapUsed()) / float64(m.SwapTotal) * 100
}

// parseMeminfo parses /proc/meminfo (values are in kB, we convert to bytes).
func parseMeminfo(data []byte) MemStats {
	var m MemStats
	get := func(fields []string) uint64 {
		if len(fields) < 2 {
			return 0
		}
		v, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return 0
		}
		return v * 1024
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		key := strings.TrimSuffix(fields[0], ":")
		switch key {
		case "MemTotal":
			m.Total = get(fields)
		case "MemFree":
			m.Free = get(fields)
		case "MemAvailable":
			m.Available = get(fields)
		case "Buffers":
			m.Buffers = get(fields)
		case "Cached":
			m.Cached = get(fields)
		case "SwapTotal":
			m.SwapTotal = get(fields)
		case "SwapFree":
			m.SwapFree = get(fields)
		}
	}
	return m
}
