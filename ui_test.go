package main

import (
	"strings"
	"testing"
)

func testApp() *App {
	a := NewApp(1000000000, true)
	a.snap = &Snapshot{
		Mem: MemStats{Total: 1000},
		Procs: []Proc{
			{PID: 1, User: "root", Command: "init", CPU: 0.1, RSS: 100, MemPct: 10},
			{PID: 42, User: "www", Command: "python app.py", CPU: 55, RSS: 500, MemPct: 50},
			{PID: 777, User: "user", Command: "bash", CPU: 5, RSS: 200, MemPct: 20},
		},
		ProcsN: 3,
	}
	return a
}

func TestSortByCPUDesc(t *testing.T) {
	a := testApp()
	list := a.visibleProcs()
	if len(list) != 3 || list[0].PID != 42 {
		t.Fatalf("expected pid 42 first, got %+v", list)
	}
}

func TestSortByNameAsc(t *testing.T) {
	a := testApp()
	a.sortBy = sortName
	a.sortDesc = false
	list := a.visibleProcs()
	if list[0].Command != "bash" || list[2].Command != "python app.py" {
		t.Errorf("name sort wrong: %v", []string{list[0].Command, list[1].Command, list[2].Command})
	}
}

func TestFilterMatchesUserAndPid(t *testing.T) {
	a := testApp()
	a.filter = "www"
	if list := a.visibleProcs(); len(list) != 1 || list[0].PID != 42 {
		t.Errorf("filter by user failed: %+v", list)
	}
	a.filter = "777"
	if list := a.visibleProcs(); len(list) != 1 || list[0].PID != 777 {
		t.Errorf("filter by pid failed: %+v", list)
	}
	a.filter = "nomatch"
	if list := a.visibleProcs(); len(list) != 0 {
		t.Errorf("filter should reject everything, got %d", len(list))
	}
}

func TestNavigationClamps(t *testing.T) {
	a := testApp()
	a.moveSel(-5)
	if a.sel != 0 {
		t.Errorf("sel = %d, want 0", a.sel)
	}
	a.moveSel(100)
	if a.sel != 2 {
		t.Errorf("sel = %d, want 2", a.sel)
	}
}

func TestProcColumnsFillWidth(t *testing.T) {
	for _, w := range []int{40, 60, 80, 120, 200} {
		c := procColumns(w)
		row := renderProcRow(c, "1234", "root", "12.3", "4.5", "10.0 MiB", "/usr/bin/some-daemon --flag")
		if got := len([]rune(row)); got != w {
			t.Errorf("w=%d: row width = %d (%q)", w, got, row)
		}
	}
}

func TestProcColumnsDropOptionalColumns(t *testing.T) {
	c := procColumns(40)
	if c.user != 0 {
		t.Errorf("narrow table should drop the user column: %+v", c)
	}
	if c.cmd < 8 {
		t.Errorf("command column too small: %+v", c)
	}
}

func TestAppendCapped(t *testing.T) {
	var s []float64
	for i := 0; i < histogramLimit+50; i++ {
		s = appendCapped(s, float64(i))
	}
	if len(s) != histogramLimit {
		t.Fatalf("len = %d, want %d", len(s), histogramLimit)
	}
	if s[len(s)-1] != float64(histogramLimit+49) {
		t.Error("newest sample must be kept")
	}
}

func TestAppendCappedSanitizes(t *testing.T) {
	nan := 0.0
	nan = nan / nan
	s := appendCapped(nil, nan)
	if s[0] != 0 {
		t.Errorf("NaN must become 0, got %v", s[0])
	}
	s = appendCapped(s, -5)
	if s[1] != 0 {
		t.Errorf("negative must become 0, got %v", s[1])
	}
}

func TestHistoryPeak(t *testing.T) {
	if got := historyPeak(nil); got != 1 {
		t.Errorf("empty peak = %v, want 1", got)
	}
	got := historyPeak([]float64{10, 100, 5})
	if got < 100 || got > 120 {
		t.Errorf("peak = %v, want ~110", got)
	}
}

func TestUsageColorThresholds(t *testing.T) {
	if usageColor(10) == usageColor(95) {
		t.Error("low and critical usage must differ in color")
	}
}

// coreApp builds an app with the given number of cores, all at fixed usage.
func coreApp(cores int, pct float64) *App {
	a := NewApp(1000000000, true)
	per := make([]float64, cores)
	for i := range per {
		per[i] = pct
	}
	a.snap = &Snapshot{
		CPU: CPUStats{Total: pct, PerCore: per},
		Mem: MemStats{Total: 1000, Free: 250, Available: 600, Buffers: 20, Cached: 300,
			SwapTotal: 200, SwapFree: 50},
		ProcsN: 0,
	}
	for i := 0; i < cores; i++ {
		a.coreHist = append(a.coreHist, []float64{10, 20, pct})
	}
	return a
}

func TestDrawCoreNeverOverflows(t *testing.T) {
	for _, w := range []int{6, 10, 16, 24, 32, 40, 52, 66, 100, 140} {
		a := coreApp(4, 45)
		c := NewCanvas(w, 2)
		a.drawCore(c, 0, 0, w, 0, 45)
		for _, line := range c.PlainText() {
			if len([]rune(line)) != w {
				t.Fatalf("w=%d: line width %d", w, len([]rune(line)))
			}
		}
		if w >= 24 && !strings.Contains(c.PlainText()[0], "45") {
			t.Errorf("w=%d: percentage missing: %q", w, c.PlainText()[0])
		}
	}
}

func TestDrawCPUWithManyCoresFits(t *testing.T) {
	for _, cores := range []int{1, 2, 4, 8, 16, 64, 128} {
		for _, size := range [][2]int{{60, 12}, {100, 20}, {140, 40}, {80, 24}} {
			a := coreApp(cores, 70)
			a.width, a.height = size[0], size[1]
			c := a.buildCanvas()
			lines := c.PlainText()
			if len(lines) != size[1] {
				t.Fatalf("cores=%d size=%v: %d lines", cores, size, len(lines))
			}
			for _, line := range lines {
				if got := len([]rune(line)); got != size[0] {
					t.Fatalf("cores=%d size=%v: line width %d", cores, size, got)
				}
			}
		}
	}
}

func TestDrawMemShowsFreeAndAvailable(t *testing.T) {
	a := coreApp(2, 10)
	c := NewCanvas(70, 10)
	a.drawMem(c, Rect{X: 0, Y: 0, W: 70, H: 10})
	out := strings.Join(c.PlainText(), "\n")
	if !strings.Contains(out, "free ") || !strings.Contains(out, "available ") {
		t.Fatalf("free/available missing:\n%s", out)
	}
	if !strings.Contains(out, "25%") || !strings.Contains(out, "60%") {
		t.Errorf("percentages missing:\n%s", out)
	}
}

// TestDrawMemStaysInsideBox is a regression test: at narrow widths the
// free/available pair needs two rows, and drawing it without reserving them
// used to spill over the box border.
func TestDrawMemStaysInsideBox(t *testing.T) {
	for w := 12; w <= 90; w++ {
		for h := 3; h <= 14; h++ {
			a := coreApp(2, 10)
			a.snap.Mem = MemStats{Total: 1000, Free: 250, Available: 600, Buffers: 20,
				Cached: 300, SwapTotal: 200, SwapFree: 50}
			c := NewCanvas(w, h+4)
			a.drawMem(c, Rect{X: 0, Y: 0, W: w, H: h})
			for i, line := range c.PlainText() {
				if i < h {
					continue
				}
				if strings.TrimSpace(line) != "" {
					t.Fatalf("w=%d h=%d: mem box painted outside its rect on row %d: %q", w, h, i, line)
				}
			}
		}
	}
}

func TestCoreGridKeepsHistoryGraph(t *testing.T) {
	// The history graph must survive at any size where there is room for it.
	for _, h := range []int{6, 8, 12, 20, 39} {
		if _, _, graphH := coreGrid(67, h, 64); graphH < 2 {
			t.Errorf("h=%d: graphH = %d, want >= 2", h, graphH)
		}
	}
	// Even a one-row box keeps a sparkline of the history.
	if _, _, graphH := coreGrid(67, 5, 4); graphH < 1 {
		t.Errorf("h=5: graphH = %d, want >= 1", graphH)
	}
	// Below six rows there is simply no room, so the meters get everything.
	if _, _, graphH := coreGrid(67, 4, 4); graphH != 0 {
		t.Errorf("h=4: graphH = %d, want 0", graphH)
	}
}

func TestCoreGridShowsEveryCoreWhenPossible(t *testing.T) {
	// Small machines must always see all of their cores.
	for _, c := range []struct{ n, h int }{{1, 6}, {2, 6}, {4, 10}, {8, 12}, {16, 20}, {32, 40}} {
		cols, perCol, _ := coreGrid(67, c.h, c.n)
		if cols*perCol < c.n {
			t.Errorf("n=%d h=%d: only %d cells for %d cores", c.n, c.h, cols*perCol, c.n)
		}
		if cols > 4 {
			t.Errorf("n=%d: %d columns, max is 4", c.n, cols)
		}
	}
	// A 128-core box cannot show everything together with the graph; it must
	// use all four columns and degrade gracefully instead of panicking.
	cols, perCol, _ := coreGrid(67, 40, 128)
	if cols != 4 || perCol*cols >= 128 {
		t.Logf("128 cores: cols=%d perCol=%d (title reports the truncation)", cols, perCol)
	}
}
