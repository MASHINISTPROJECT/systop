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

	// ShowDisk/ShowNet are false on terminals too small to fit four boxes.
	ShowDisk bool
	ShowNet  bool
}

// ComputeLayout splits the screen into the header, four system boxes and the
// process table. It degrades gracefully: on short terminals the network and
// disk boxes disappear and the process table keeps its minimum height.
func ComputeLayout(w, h int) Layout {
	if w < 20 {
		w = 20
	}
	if h < 6 {
		h = 6
	}
	avail := h - 2 // between header and footer

	// The process table gets a third of the screen, but the system boxes
	// must keep at least 8 rows so graphs stay visible.
	procH := avail / 3
	if procH < 4 {
		procH = 4
	}
	if procH > 24 {
		procH = 24
	}
	if avail-procH < 8 && avail >= 12 {
		procH = avail - 8
	}
	if procH < 3 {
		procH = 3
	}
	sysH := avail - procH
	if sysH < 0 {
		sysH = 0
	}

	lay := Layout{
		Header: Rect{X: 0, Y: 0, W: w, H: 1},
		Footer: Rect{X: 0, Y: h - 1, W: w, H: 1},
		Proc:   Rect{X: 0, Y: h - 1 - procH, W: w, H: procH},
	}

	// Two columns need ~36 cells each to be readable.
	twoCols := w >= 72

	if twoCols && sysH >= 8 {
		// One empty row/column between the boxes keeps them readable.
		leftW := (w - 1) / 2
		rightX := leftW + 1
		gap := 0
		if sysH >= 12 {
			gap = 1
		}
		topH := (sysH - gap) / 2
		lay.CPU = Rect{X: 0, Y: 1, W: leftW, H: topH}
		lay.Mem = Rect{X: 0, Y: 1 + topH + gap, W: leftW, H: sysH - topH - gap}
		lay.Net = Rect{X: rightX, Y: 1, W: w - rightX, H: topH}
		lay.Disk = Rect{X: rightX, Y: 1 + topH + gap, W: w - rightX, H: sysH - topH - gap}
		lay.ShowNet, lay.ShowDisk = true, true
		return lay
	}

	if twoCols && sysH >= 4 {
		// Very short: one row of two boxes, network and disk are dropped.
		leftW := (w - 1) / 2
		lay.CPU = Rect{X: 0, Y: 1, W: leftW, H: sysH}
		lay.Mem = Rect{X: leftW + 1, Y: 1, W: w - leftW - 1, H: sysH}
		return lay
	}

	// Single column: stack what fits.
	boxH := sysH
	if sysH >= 16 {
		boxH = sysH / 4
		lay.CPU = Rect{X: 0, Y: 1, W: w, H: boxH}
		lay.Mem = Rect{X: 0, Y: 1 + boxH, W: w, H: boxH}
		lay.Net = Rect{X: 0, Y: 1 + 2*boxH, W: w, H: boxH}
		lay.Disk = Rect{X: 0, Y: 1 + 3*boxH, W: w, H: sysH - 3*boxH}
		lay.ShowNet, lay.ShowDisk = true, true
		return lay
	}
	if sysH >= 8 {
		boxH = sysH / 2
		lay.CPU = Rect{X: 0, Y: 1, W: w, H: boxH}
		lay.Mem = Rect{X: 0, Y: 1 + boxH, W: w, H: sysH - boxH}
		return lay
	}
	lay.CPU = Rect{X: 0, Y: 1, W: w, H: sysH}
	return lay
}
