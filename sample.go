package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// CPUStats is everything the CPU box needs.
type CPUStats struct {
	Total   float64   // 0..100
	PerCore []float64 // 0..100 each
	FreqMHz float64
	TempC   float64
	TempAt  string
	Model   string
}

// NetRates are aggregate traffic rates in bytes/sec.
type NetRates struct{ Rx, Tx float64 }

// IfaceRate is per-interface traffic.
type IfaceRate struct {
	Name string
	Rx   float64
	Tx   float64
}

// DiskRates are aggregate block-device rates in bytes/sec.
type DiskRates struct{ Read, Write float64 }

// Snapshot is one complete sample of the system.
type Snapshot struct {
	Time    time.Time
	Uptime  time.Duration
	Load    [3]float64
	CPU     CPUStats
	Mem     MemStats
	Mounts  []Mount
	Net     NetRates
	Ifaces  []IfaceRate
	Disk    DiskRates
	Procs   []Proc
	ProcsN  int
	Running int
	Threads int
}

// Sampler keeps the previous counters needed to turn them into rates.
type Sampler struct {
	prevCPU     []cpuTimes
	prevNet     map[string]netCounters
	prevDisk    map[string]diskIOCounters
	prevProcCPU map[int]uint64
	prevTime    time.Time
	model       string
}

func NewSampler() *Sampler {
	return &Sampler{
		prevNet:     map[string]netCounters{},
		prevDisk:    map[string]diskIOCounters{},
		prevProcCPU: map[int]uint64{},
		model:       cpuModel(),
	}
}

// Sample reads all counters and computes rates against the previous call.
func (s *Sampler) Sample() (*Snapshot, error) {
	now := time.Now()
	elapsed := 0.0
	if !s.prevTime.IsZero() {
		elapsed = now.Sub(s.prevTime).Seconds()
	}
	snap := &Snapshot{Time: now}

	// Uptime and load average.
	if data, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(data)); len(f) > 0 {
			if v, err := strconv.ParseFloat(f[0], 64); err == nil {
				snap.Uptime = time.Duration(v * float64(time.Second))
			}
		}
	}
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		if f := strings.Fields(string(data)); len(f) >= 3 {
			for i := 0; i < 3; i++ {
				snap.Load[i], _ = strconv.ParseFloat(f[i], 64)
			}
		}
	}

	// CPU.
	if data, err := os.ReadFile("/proc/stat"); err == nil {
		cur := parseProcStat(data)
		snap.CPU.PerCore = make([]float64, 0, len(cur))
		for i, c := range cur {
			if i == 0 {
				if i < len(s.prevCPU) {
					snap.CPU.Total = cpuUsage(s.prevCPU[0], c)
				}
				continue
			}
			u := 0.0
			if i < len(s.prevCPU) {
				u = cpuUsage(s.prevCPU[i], c)
			}
			snap.CPU.PerCore = append(snap.CPU.PerCore, u)
		}
		s.prevCPU = cur
	}
	snap.CPU.FreqMHz = cpuFreqMHz()
	snap.CPU.TempC, snap.CPU.TempAt = readTempC()
	snap.CPU.Model = s.model

	// Memory.
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		snap.Mem = parseMeminfo(data)
	}

	// Disks.
	if data, err := os.ReadFile("/proc/diskstats"); err == nil {
		cur := parseDiskstats(data)
		if elapsed > 0 {
			for name, c := range cur {
				if p, ok := s.prevDisk[name]; ok {
					snap.Disk.Read += rate(p.readSectors, c.readSectors, elapsed) * sectorSize
					snap.Disk.Write += rate(p.writeSectors, c.writeSectors, elapsed) * sectorSize
				}
			}
		}
		s.prevDisk = cur
	}
	snap.Mounts = readMounts()

	// Network.
	if data, err := os.ReadFile("/proc/net/dev"); err == nil {
		cur := parseNetDev(data)
		names := make([]string, 0, len(cur))
		for name, c := range cur {
			names = append(names, name)
			p := s.prevNet[name]
			rx := rate(p.rx, c.rx, elapsed)
			tx := rate(p.tx, c.tx, elapsed)
			snap.Ifaces = append(snap.Ifaces, IfaceRate{Name: name, Rx: rx, Tx: tx})
			// Totals cover every interface, loopback included, so the
			// number always matches the sum of the rows above it.
			snap.Net.Rx += rx
			snap.Net.Tx += tx
		}
		s.prevNet = cur
		sortIfaces(snap.Ifaces)
	}

	// Processes (CPU% needs the previous per-pid jiffies).
	if elapsed > 0 {
		procs, cur, total, running := readProcs(s.prevProcCPU, now.Sub(s.prevTime), snap.Mem.Total)
		s.prevProcCPU = cur
		snap.Procs = procs
		snap.ProcsN = total
		snap.Running = running
		for _, p := range procs {
			snap.Threads += p.Threads
		}
	} else {
		// First sample: read the table so the UI is not empty.
		procs, cur, total, running := readProcs(nil, time.Second, snap.Mem.Total)
		s.prevProcCPU = cur
		snap.Procs = procs
		snap.ProcsN = total
		snap.Running = running
		for _, p := range procs {
			snap.Threads += p.Threads
		}
	}

	s.prevTime = now
	return snap, nil
}

// sortIfaces lists the busiest interfaces first and keeps lo last.
func sortIfaces(list []IfaceRate) {
	busy := func(i int) float64 { return list[i].Rx + list[i].Tx }
	for i := 1; i < len(list); i++ {
		for j := i; j > 0; j-- {
			if busy(j) > busy(j-1) || (list[j].Name != "lo" && list[j-1].Name == "lo") {
				list[j], list[j-1] = list[j-1], list[j]
			}
		}
	}
}
