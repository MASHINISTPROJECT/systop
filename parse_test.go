package main

import "testing"

const procStatSample = `cpu  12650 0 7963 173764 1213 0 1910 74 0 0
cpu0 5753 0 3974 87457 423 0 1164 38 0 0
cpu1 6897 0 3989 86307 790 0 746 36 0 0
intr 123456 0 0
ctxt 987654
`

func TestParseProcStat(t *testing.T) {
	cpus := parseProcStat([]byte(procStatSample))
	if len(cpus) != 3 {
		t.Fatalf("got %d cpu lines, want 3", len(cpus))
	}
	// Aggregate total is the sum of the first nine fields.
	if cpus[0].total == 0 || cpus[0].idle == 0 {
		t.Errorf("aggregate counters not parsed: %+v", cpus[0])
	}
	// Idle includes both idle and iowait.
	if want := uint64(87457 + 423); cpus[1].idle != want {
		t.Errorf("cpu0 idle = %d, want %d", cpus[1].idle, want)
	}
}

func TestCPUUsage(t *testing.T) {
	prev := cpuTimes{total: 1000, idle: 500}
	cur := cpuTimes{total: 2000, idle: 750}
	// 1000 jiffies elapsed, 250 idle -> 75% busy.
	if got := cpuUsage(prev, cur); got != 75 {
		t.Errorf("cpuUsage = %v, want 75", got)
	}
	if got := cpuUsage(cur, cur); got != 0 {
		t.Errorf("identical samples = %v, want 0", got)
	}
}

const meminfoSample = `MemTotal:        2030416 kB
MemFree:          659816 kB
MemAvailable:    1516032 kB
Buffers:           80312 kB
Cached:           781144 kB
SwapTotal:       2097148 kB
SwapFree:        2097148 kB
`

func TestParseMeminfo(t *testing.T) {
	m := parseMeminfo([]byte(meminfoSample))
	if m.Total != 2030416*1024 {
		t.Errorf("total = %d", m.Total)
	}
	// Used = total - available per the htop definition.
	if want := uint64((2030416 - 1516032) * 1024); m.Used() != want {
		t.Errorf("used = %d, want %d", m.Used(), want)
	}
	if m.SwapPct() != 0 {
		t.Errorf("swap pct = %v, want 0", m.SwapPct())
	}
}

const netDevSample = `Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo:   51443     431    0    0    0     0          0         0    51443     431    0    0    0     0       0          0
  eth0: 1444885284 1002016    0    0    0     0          0         0     5668      20    0    0    0     0       0          0
`

func TestParseNetDev(t *testing.T) {
	nets := parseNetDev([]byte(netDevSample))
	if len(nets) != 2 {
		t.Fatalf("got %d interfaces, want 2", len(nets))
	}
	if nets["eth0"].rx != 1444885284 || nets["eth0"].tx != 5668 {
		t.Errorf("eth0 counters = %+v", nets["eth0"])
	}
}

func TestRate(t *testing.T) {
	if got := rate(1000, 3000, 2); got != 1000 {
		t.Errorf("rate = %v, want 1000", got)
	}
	if got := rate(3000, 1000, 2); got != 0 {
		t.Errorf("counter reset rate = %v, want 0", got)
	}
	if got := rate(0, 100, 0); got != 0 {
		t.Errorf("zero elapsed rate = %v, want 0", got)
	}
}

const diskstatsSample = `   8       0 sda 1000 0 2000 0 500 0 4000 0 0 0 0 0 0 0 0 0
   8       1 sda1 100 0 200 0 50 0 400 0 0 0 0 0 0 0 0 0
   7       0 loop0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0
 259       0 nvme0n1 10 0 20 0 30 0 40 0 0 0 0 0 0 0 0 0
`

func TestParseDiskstats(t *testing.T) {
	io := parseDiskstats([]byte(diskstatsSample))
	if _, ok := io["sda1"]; ok {
		t.Error("partitions must be skipped")
	}
	if _, ok := io["loop0"]; ok {
		t.Error("loop devices must be skipped")
	}
	sda, ok := io["sda"]
	if !ok || sda.readSectors != 2000 || sda.writeSectors != 4000 {
		t.Errorf("sda = %+v, ok=%v", sda, ok)
	}
	if _, ok := io["nvme0n1"]; !ok {
		t.Error("nvme devices must be parsed")
	}
}

func TestParseProcStatLine(t *testing.T) {
	line := "1234 (my (weird) comm) S 1 1234 1234 0 -1 4194560 100 0 0 0 25 10 0 0 20 0 3 0 999 123456789 2500 18446744073709551615"
	e, ok := parseProcStatLine(line)
	if !ok {
		t.Fatal("failed to parse")
	}
	if e.state != 'S' || e.ppid != 1 {
		t.Errorf("state/ppid = %c/%d", e.state, e.ppid)
	}
	if e.utime != 25 || e.stime != 10 {
		t.Errorf("ticks = %d/%d", e.utime, e.stime)
	}
	if e.threads != 3 {
		t.Errorf("threads = %d", e.threads)
	}
	if e.rss != 2500*pageSize {
		t.Errorf("rss = %d", e.rss)
	}
}

func TestSanitizeText(t *testing.T) {
	if got := sanitizeText("a\nb\tc\x1b[31md"); got != "a b c [31md" {
		t.Errorf("sanitizeText = %q", got)
	}
}

func TestUnescapeMount(t *testing.T) {
	if got := unescapeMount(`/media/my\040disk`); got != "/media/my disk" {
		t.Errorf("unescapeMount = %q", got)
	}
	if got := unescapeMount("/plain"); got != "/plain" {
		t.Errorf("unescapeMount plain = %q", got)
	}
}

func TestMemFreeAndAvailPct(t *testing.T) {
	m := MemStats{Total: 2 << 30, Free: 1 << 29, Available: 3 << 29}
	if got := m.FreePct(); got < 24.9 || got > 25.1 {
		t.Errorf("FreePct = %v, want 25", got)
	}
	if got := m.AvailPct(); got < 74.9 || got > 75.1 {
		t.Errorf("AvailPct = %v, want 75", got)
	}
	if m.AvailPct() < m.FreePct() {
		t.Error("available is always >= free")
	}
	var empty MemStats
	if empty.FreePct() != 0 || empty.AvailPct() != 0 {
		t.Error("zero total must not divide by zero")
	}
}

func TestParseMeminfoFreeAndAvailable(t *testing.T) {
	data := []byte("MemTotal:       2048000 kB\nMemFree:         512000 kB\nMemAvailable:   1536000 kB\nBuffers:          10000 kB\nCached:          800000 kB\n")
	m := parseMeminfo(data)
	if m.Free != 512000*1024 || m.Available != 1536000*1024 {
		t.Fatalf("free=%d avail=%d", m.Free, m.Available)
	}
	if got := m.Used(); got != (2048000-1536000)*1024 {
		t.Errorf("Used = %d", got)
	}
}

// TestParseCPUInfo covers the two shapes that matter: x86 with a "model name"
// and per-core "cpu MHz" (the frequency fallback for VMs where cpufreq is not
// exposed), and an ARM board that reports the SoC under "Hardware".
func TestParseCPUInfo(t *testing.T) {
	x86 := []byte(`processor	: 0
vendor_id	: GenuineIntel
cpu family	: 6
model name	: Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz
cpu MHz		: 2400.000
cache size	: 35840 KB

processor	: 1
model name	: Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz
cpu MHz		: 2600.000

`)
	model, mhz := parseCPUInfo(x86)
	if want := "Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz"; model != want {
		t.Errorf("x86 model = %q, want %q", model, want)
	}
	if mhz != 2500 {
		t.Errorf("x86 average MHz = %v, want 2500", mhz)
	}

	arm := []byte("processor\t: 0\nmodel name\t: ARMv7 Processor rev 4 (v7l)\nHardware\t: BCM2835\n\nprocessor\t: 1\n")
	if model, _ := parseCPUInfo(arm); model != "ARMv7 Processor rev 4 (v7l)" {
		t.Errorf("arm model = %q", model)
	}
	onlyHW := []byte("processor\t: 0\nHardware\t: BCM2835\n")
	if model, mhz := parseCPUInfo(onlyHW); model != "BCM2835" || mhz != 0 {
		t.Errorf("hardware-only: model=%q mhz=%v", model, mhz)
	}

	// Garbage must not produce a model.
	if model, mhz := parseCPUInfo([]byte("no colons here\n")); model != "" || mhz != 0 {
		t.Errorf("garbage: model=%q mhz=%v", model, mhz)
	}
}
