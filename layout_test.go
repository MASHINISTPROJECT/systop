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

// TestLayoutWideUsesTwoColumns documents the responsive breakpoint.
func TestLayoutWideUsesTwoColumns(t *testing.T) {
	lay := ComputeLayout(140, 40)
	if !lay.ShowNet || !lay.ShowDisk {
		t.Fatal("wide terminal should show all four boxes")
	}
	if lay.CPU.Y != lay.Net.Y || lay.CPU.X == lay.Net.X {
		t.Errorf("expected side-by-side cpu/net, got %+v / %+v", lay.CPU, lay.Net)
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
}
