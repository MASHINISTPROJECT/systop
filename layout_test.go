package main

import "testing"

func overlap(a, b Rect) bool {
	if a.Empty() || b.Empty() {
		return false
	}
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// TestLayoutInvariants checks that every panel fits on screen and that panels
// never overlap, for a wide range of terminal sizes.
func TestLayoutInvariants(t *testing.T) {
	for w := 20; w <= 240; w += 4 {
		for h := 6; h <= 80; h += 2 {
			lay := ComputeLayout(w, h)
			rects := map[string]Rect{
				"header": lay.Header, "footer": lay.Footer,
				"cpu": lay.CPU, "mem": lay.Mem, "proc": lay.Proc,
			}
			if lay.ShowNet {
				rects["net"] = lay.Net
			}
			if lay.ShowDisk {
				rects["disk"] = lay.Disk
			}
			for name, r := range rects {
				if r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
					t.Fatalf("%dx%d: %s %+v is outside the screen", w, h, name, r)
				}
			}
			names := make([]string, 0, len(rects))
			for name := range rects {
				names = append(names, name)
			}
			for i := 0; i < len(names); i++ {
				for j := i + 1; j < len(names); j++ {
					if overlap(rects[names[i]], rects[names[j]]) {
						t.Fatalf("%dx%d: %s overlaps %s", w, h, names[i], names[j])
					}
				}
			}
			if h >= 16 && lay.Proc.H < 3 {
				t.Fatalf("%dx%d: process table too short: %d", w, h, lay.Proc.H)
			}
		}
	}
}

// TestLayoutBtopWide documents the btop-like arrangement on a wide terminal:
// cpu across the whole width, mem and disk side by side on the left, processes
// as the right column, net at the bottom left under mem/disk.
func TestLayoutBtopWide(t *testing.T) {
	lay := ComputeLayout(140, 40)
	if !lay.ShowNet || !lay.ShowDisk {
		t.Fatal("wide terminal should show every box")
	}
	if lay.CPU.X != 0 || lay.CPU.W != 140 || lay.CPU.Y != 1 {
		t.Errorf("cpu should span the full width at the top, got %+v", lay.CPU)
	}
	if lay.CPU.Y+lay.CPU.H > lay.Mem.Y {
		t.Errorf("cpu must be above mem: cpu %+v mem %+v", lay.CPU, lay.Mem)
	}
	if lay.Mem.Y != lay.Disk.Y || lay.Mem.X == lay.Disk.X {
		t.Errorf("mem and disk should be side by side, got %+v / %+v", lay.Mem, lay.Disk)
	}
	if lay.Proc.X <= lay.Mem.X+lay.Mem.W || lay.Proc.X <= lay.Disk.X+lay.Disk.W {
		t.Errorf("processes should be the right column, got proc %+v", lay.Proc)
	}
	if lay.Proc.Y != lay.Mem.Y || lay.Proc.H < lay.Mem.H+lay.Net.H {
		t.Errorf("processes should run the full body height: proc %+v mem %+v net %+v", lay.Proc, lay.Mem, lay.Net)
	}
	if lay.Net.Y < lay.Mem.Y+lay.Mem.H {
		t.Errorf("net should sit under mem/disk: net %+v mem %+v", lay.Net, lay.Mem)
	}
	if lay.Net.X+lay.Net.W > lay.Proc.X {
		t.Errorf("net should stay in the left column: net %+v proc %+v", lay.Net, lay.Proc)
	}
}

// TestLayoutCPUTakesFullWidth checks the cpu box for every wide size.
func TestLayoutCPUTakesFullWidth(t *testing.T) {
	for w := 72; w <= 240; w += 4 {
		for h := 12; h <= 60; h += 2 {
			lay := ComputeLayout(w, h)
			if lay.CPU.X != 0 || lay.CPU.W != w {
				t.Fatalf("%dx%d: cpu should be full width, got %+v", w, h, lay.CPU)
			}
			if lay.Proc.X+lay.Proc.W != w {
				t.Fatalf("%dx%d: process table should touch the right edge, got %+v", w, h, lay.Proc)
			}
		}
	}
}

func TestLayoutNarrowDropsBoxes(t *testing.T) {
	lay := ComputeLayout(50, 20)
	if lay.ShowNet || lay.ShowDisk {
		t.Errorf("narrow terminal should hide net/disk, got show=%v/%v", lay.ShowNet, lay.ShowDisk)
	}
	if lay.CPU.W != 50 {
		t.Errorf("single column expected, cpu width = %d", lay.CPU.W)
	}
	if lay.Proc.Y <= lay.CPU.Y+lay.CPU.H {
		t.Errorf("narrow: processes go below the system boxes, got %+v / %+v", lay.CPU, lay.Proc)
	}
}

func TestLayoutMidWidthStacksMemDisk(t *testing.T) {
	// 80 columns is wide enough for the right-hand process column but too
	// narrow for mem and disk next to each other.
	lay := ComputeLayout(80, 30)
	if !lay.ShowDisk {
		t.Fatal("disk should be visible at 80x30")
	}
	if lay.Mem.X != lay.Disk.X {
		t.Errorf("expected mem above disk at 80 columns, got %+v / %+v", lay.Mem, lay.Disk)
	}
	if lay.Proc.X <= lay.Mem.W {
		t.Errorf("processes should still be the right column, got %+v", lay.Proc)
	}
}
