package main

import (
	"testing"
	"time"
)

// TestSamplerReadsSystem is an integration test: it exercises the real /proc
// and /sys readers. It is skipped automatically on systems where the files
// are not available.
func TestSamplerReadsSystem(t *testing.T) {
	s := NewSampler()
	snap, err := s.Sample()
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if snap.Mem.Total == 0 {
		t.Skip("no /proc/meminfo in this environment")
	}
	time.Sleep(120 * time.Millisecond)
	snap, err = s.Sample()
	if err != nil {
		t.Fatalf("second Sample: %v", err)
	}
	if len(snap.CPU.PerCore) == 0 {
		t.Error("expected at least one core")
	}
	if snap.CPU.Total < 0 || snap.CPU.Total > 100 {
		t.Errorf("cpu total out of range: %v", snap.CPU.Total)
	}
	if snap.ProcsN == 0 || len(snap.Procs) == 0 {
		t.Error("expected processes in the snapshot")
	}
	if snap.Mem.UsedPct() < 0 || snap.Mem.UsedPct() > 100 {
		t.Errorf("mem used pct out of range: %v", snap.Mem.UsedPct())
	}
	if snap.Uptime <= 0 {
		t.Errorf("uptime = %v", snap.Uptime)
	}
	for _, p := range snap.Procs {
		if p.PID <= 0 {
			t.Fatalf("invalid pid in table: %+v", p)
		}
	}
}

func TestSortIfacesPutsLoLast(t *testing.T) {
	list := []IfaceRate{
		{Name: "lo", Rx: 1000, Tx: 1000},
		{Name: "eth0", Rx: 10, Tx: 10},
	}
	sortIfaces(list)
	if list[len(list)-1].Name != "lo" {
		t.Errorf("lo should sort last: %+v", list)
	}
}
