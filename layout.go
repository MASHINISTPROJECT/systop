package main

// Rect is a rectangle on the canvas.
type Rect struct {
	X, Y, W, H int
}

// Empty reports whether the rect has no drawable area.
func (r Rect) Empty() bool { return r.W < 3 || r.H < 3 }

// Layout holds the geometry of every panel for one terminal size.
type Layout struct {
	Header Rect
	Footer Rect
	CPU    Rect
	Mem    Rect
	Net    Rect
	Disk   Rect
	Proc   Rect

	// ShowDisk/ShowNet are false on terminals too small to fit every box.
	ShowDisk bool
	ShowNet  bool
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ComputeLayout arranges the panels the way btop does on a wide terminal:
//
//	+--------------------------------------------------------------+
//	| cpu: graph + one meter per core, across the whole width       |
//	+-------------------------------+------------------------------+
//	| mem            | disk          |                              |
//	+-------------------------------+  processes                   |
//	| net                           |                              |
//	+-------------------------------+------------------------------+
//
// The process table is the right column and keeps the full height of the body,
// memory and disk share the top of the left column side by side, the network
// box sits under them at the bottom left.
//
// Narrow and short terminals degrade step by step: memory and disk stop being
// side by side, then the process table moves under the system boxes and the
// network/disk boxes are dropped.
func ComputeLayout(w, h int) Layout {
	if w < 20 {
		w = 20
	}
	if h < 6 {
		h = 6
	}
	avail := h - 2 // between header and footer

	lay := Layout{
		Header: Rect{X: 0, Y: 0, W: w, H: 1},
		Footer: Rect{X: 0, Y: h - 1, W: w, H: 1},
	}

	// Very short terminal: cpu on top, processes below, nothing else.
	if avail < 12 {
		cpuH := clampInt(avail/2, 3, avail)
		lay.CPU = Rect{X: 0, Y: 1, W: w, H: cpuH}
		lay.Proc = Rect{X: 0, Y: 1 + cpuH, W: w, H: avail - cpuH}
		return lay
	}

	// The cpu box always spans the full width; it takes 40% of the body so the
	// history graph and the per-core meters have room to breathe.
	cpuH := clampInt(avail*2/5, 6, 14)
	if avail-cpuH < 6 {
		cpuH = avail - 6
	}
	rest := avail - cpuH
	lay.CPU = Rect{X: 0, Y: 1, W: w, H: cpuH}

	// Narrow: one column. Processes go to the bottom, the system boxes above.
	if w < 72 {
		procH := clampInt(rest/2, 5, 14)
		above := rest - procH
		lay.Proc = Rect{X: 0, Y: 1 + cpuH + above, W: w, H: procH}

		netH := 0
		if above >= 9 {
			netH = clampInt(above/4, 4, 5)
		}
		if netH > 0 {
			lay.Net = Rect{X: 0, Y: 1 + cpuH + above - netH, W: w, H: netH}
			lay.ShowNet = true
		}
		boxH := above - netH

		switch {
		case w >= 52 && boxH >= 5:
			memW := (w - 1) / 2
			lay.Mem = Rect{X: 0, Y: 1 + cpuH, W: memW, H: boxH}
			lay.Disk = Rect{X: memW + 1, Y: 1 + cpuH, W: w - memW - 1, H: boxH}
			lay.ShowDisk = true
		case boxH >= 8:
			h1 := (boxH - 1) / 2
			if h1 < 5 && boxH >= 9 {
				h1 = 5
			}
			lay.Mem = Rect{X: 0, Y: 1 + cpuH, W: w, H: h1}
			lay.Disk = Rect{X: 0, Y: 1 + cpuH + h1 + 1, W: w, H: boxH - h1 - 1}
			lay.ShowDisk = true
		default:
			lay.Mem = Rect{X: 0, Y: 1 + cpuH, W: w, H: boxH}
		}
		return lay
	}

	// Wide: processes are the right column, the rest is stacked on the left.
	rightW := w * 35 / 100
	if rightW < 40 {
		rightW = 40
	}
	if w-1-rightW < 40 {
		rightW = w - 41
	}
	if rightW > w-24 {
		rightW = w - 24
	}
	leftW := w - 1 - rightW

	lay.Proc = Rect{X: leftW + 1, Y: 1 + cpuH, W: rightW, H: rest}

	// Network takes the bottom of the left column, memory and disk the rest.
	// Fewer than four rows (border, one interface, the total, border) cannot
	// say anything useful, so the box is dropped instead of drawn empty.
	netH := clampInt(rest/4, 4, 6)
	if rest-netH < 6 {
		netH = rest - 6
	}
	if netH < 4 {
		netH = 0
	}
	if netH > 0 {
		lay.Net = Rect{X: 0, Y: 1 + cpuH + rest - netH, W: leftW, H: netH}
		lay.ShowNet = true
	}
	topH := rest
	if lay.ShowNet {
		topH = rest - netH
	}

	// Memory and disk side by side when each of them gets ~28 columns,
	// otherwise one above the other inside the left column.
	if (leftW-1)/2 >= 28 && topH >= 5 {
		memW := (leftW - 1) / 2
		lay.Mem = Rect{X: 0, Y: 1 + cpuH, W: memW, H: topH}
		lay.Disk = Rect{X: memW + 1, Y: 1 + cpuH, W: leftW - memW - 1, H: topH}
		lay.ShowDisk = true
		return lay
	}
	if topH >= 8 {
		// Memory keeps at least five rows (used line, free and available), the
		// disk box gets what is left.
		h1 := (topH - 1) / 2
		if h1 < 5 && topH >= 9 {
			h1 = 5
		}
		lay.Mem = Rect{X: 0, Y: 1 + cpuH, W: leftW, H: h1}
		lay.Disk = Rect{X: 0, Y: 1 + cpuH + h1 + 1, W: leftW, H: topH - h1 - 1}
		lay.ShowDisk = true
		return lay
	}
	lay.Mem = Rect{X: 0, Y: 1 + cpuH, W: leftW, H: topH}
	return lay
}
