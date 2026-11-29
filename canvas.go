package main

import (
	"fmt"
	"strings"
)

// Color is a small palette index; the zero value is the terminal's default
// foreground, which keeps --no-color output clean.
type Color uint8

const (
	colDefault Color = iota
	colGreen
	colRed
	colYellow
	colBlue
	colMagenta
	colCyan
	colWhite
	colGray
	colOrange
	colDarkGray
)

// sgr returns the ANSI SGR code for a color (0 means "use default").
func (c Color) sgr(bold bool) string {
	codes := map[Color]string{
		colGreen: "32", colRed: "31", colYellow: "33", colBlue: "34",
		colMagenta: "35", colCyan: "36", colWhite: "37", colGray: "90",
		colOrange: "38;5;208", colDarkGray: "38;5;238",
	}
	code, ok := codes[c]
	if !ok {
		if bold {
			return "1"
		}
		return ""
	}
	if bold {
		return "1;" + code
	}
	return code
}

// bgSgr returns the SGR code that paints the cell background with the same
// palette entry: 34 becomes 44, 90 becomes 100, 38;5;n becomes 48;5;n.
func (c Color) bgSgr() string {
	code := c.sgr(false)
	if code == "" {
		return ""
	}
	if rest, ok := strings.CutPrefix(code, "38;5;"); ok {
		return "48;5;" + rest
	}
	switch {
	case strings.HasPrefix(code, "9"):
		return "10" + code[1:]
	case strings.HasPrefix(code, "3"):
		return "4" + code[1:]
	}
	return ""
}

// Cell is one character position on the screen.
type Cell struct {
	Ch   rune
	Fg   Color
	Bg   Color
	Bold bool
}

// Canvas is an off-screen cell buffer. Every frame is drawn into a fresh
// canvas and then flushed in one write, which avoids tearing and makes the
// drawing code testable without a terminal.
type Canvas struct {
	W, H  int
	cells []Cell
}

func NewCanvas(w, h int) *Canvas {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	c := &Canvas{W: w, H: h, cells: make([]Cell, w*h)}
	for i := range c.cells {
		c.cells[i].Ch = ' '
	}
	return c
}

func (c *Canvas) At(x, y int) *Cell {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return nil
	}
	return &c.cells[y*c.W+x]
}

func (c *Canvas) Set(x, y int, ch rune, fg, bg Color, bold bool) {
	if cell := c.At(x, y); cell != nil {
		*cell = Cell{Ch: ch, Fg: fg, Bg: bg, Bold: bold}
	}
}

// Text draws s at (x,y), truncated to the canvas edge.
func (c *Canvas) Text(x, y int, s string, fg Color, bold bool) {
	for i, r := range []rune(s) {
		c.Set(x+i, y, r, fg, colDefault, bold)
	}
}

// TextBg is Text with an explicit background (used by the selected row).
func (c *Canvas) TextBg(x, y int, s string, fg, bg Color, bold bool) {
	for i, r := range []rune(s) {
		c.Set(x+i, y, r, fg, bg, bold)
	}
}

// Fill paints a rectangle with a character.
func (c *Canvas) Fill(x, y, w, h int, ch rune, fg, bg Color) {
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			c.Set(x+i, y+j, ch, fg, bg, false)
		}
	}
}

// Box draws a single-line frame with an optional title in the top border.
func (c *Canvas) Box(x, y, w, h int, title string, fg Color, focused bool) {
	if w < 2 || h < 2 {
		return
	}
	borderColor := fg
	if focused {
		borderColor = colCyan
	}
	for i := 1; i < w-1; i++ {
		c.Set(x+i, y, '─', borderColor, colDefault, false)
		c.Set(x+i, y+h-1, '─', borderColor, colDefault, false)
	}
	for j := 1; j < h-1; j++ {
		c.Set(x, y+j, '│', borderColor, colDefault, false)
		c.Set(x+w-1, y+j, '│', borderColor, colDefault, false)
	}
	c.Set(x, y, '┌', borderColor, colDefault, false)
	c.Set(x+w-1, y, '┐', borderColor, colDefault, false)
	c.Set(x, y+h-1, '└', borderColor, colDefault, false)
	c.Set(x+w-1, y+h-1, '┘', borderColor, colDefault, false)
	if title != "" {
		t := " " + truncate(title, w-4) + " "
		c.Text(x+2, y, t, borderColor, focused)
	}
}

// HBar draws a horizontal gauge of w cells for frac in [0,1].
func (c *Canvas) HBar(x, y, w int, frac float64, fg, bg Color) {
	if w <= 0 {
		return
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	filled := int(frac*float64(w) + 0.5)
	if filled > w {
		filled = w
	}
	for i := 0; i < w; i++ {
		if i < filled {
			c.Set(x+i, y, '█', fg, colDefault, false)
		} else {
			c.Set(x+i, y, '░', bg, colDefault, false)
		}
	}
}

// blockChars gives 8 sub-row levels plus empty.
var blockChars = []rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// Graph draws hist as a scrolling bar graph, newest sample on the right.
// Values are normalized against peak (bytes/sec, percent, whatever).
func (c *Canvas) Graph(x, y, w, h int, hist []float64, peak float64, fg Color) {
	c.GraphFn(x, y, w, h, hist, peak, func(float64) Color { return fg })
}

// GraphFn is Graph with a per-cell colour: color receives the height of the
// cell inside the column (0 = bottom row, 1 = top row), which is what gives
// btop-like graphs their cyan→green→yellow→red gradient.
func (c *Canvas) GraphFn(x, y, w, h int, hist []float64, peak float64, color func(float64) Color) {
	if w <= 0 || h <= 0 {
		return
	}
	if peak <= 0 {
		peak = 1
	}
	start := 0
	if len(hist) > w {
		start = len(hist) - w
	}
	samples := hist[start:]
	offset := w - len(samples) // right-align while history fills up
	for i, v := range samples {
		frac := v / peak
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		units := int(frac*float64(h*8) + 0.5)
		for row := 0; row < h; row++ {
			cell := units - (h-1-row)*8
			if cell < 0 {
				cell = 0
			}
			if cell > 8 {
				cell = 8
			}
			fg := colDefault
			if color != nil {
				fg = color(float64(row+1) / float64(h))
			}
			c.Set(x+offset+i, y+row, blockChars[cell], fg, colDefault, false)
		}
	}
}

// Spark draws a one-row sparkline of vals, newest sample at the right edge.
// color may be nil, in which case fg is used for every column.
func (c *Canvas) Spark(x, y, w int, vals []float64, peak float64, fg Color, color func(float64) Color) {
	if w <= 0 {
		return
	}
	if peak <= 0 {
		peak = 1
	}
	start := 0
	if len(vals) > w {
		start = len(vals) - w
	}
	samples := vals[start:]
	offset := w - len(samples) // right-align while history fills up
	for i, v := range samples {
		frac := v / peak
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		level := int(frac*8 + 0.5)
		if level < 0 {
			level = 0
		}
		if level > 8 {
			level = 8
		}
		f := fg
		if color != nil {
			f = color(v)
		}
		c.Set(x+offset+i, y, blockChars[level], f, colDefault, false)
	}
}

// Render serializes the canvas into one string ready for os.Stdout.
// With noColor, no SGR sequences are emitted at all.
func (c *Canvas) Render(noColor bool) string {
	var b strings.Builder
	b.Grow(c.W * c.H * 2)
	for y := 0; y < c.H; y++ {
		// Absolute positioning per row: no newlines, so writing the last
		// cell of the last row can never scroll the screen.
		fmt.Fprintf(&b, "\x1b[%d;1H", y+1)
		b.WriteString(escClrEnd)
		if noColor {
			for x := 0; x < c.W; x++ {
				b.WriteRune(c.cells[y*c.W+x].Ch)
			}
			continue
		}
		var curFg, curBg Color
		var curBold bool
		open := false
		for x := 0; x < c.W; x++ {
			cell := c.cells[y*c.W+x]
			if !open || cell.Fg != curFg || cell.Bg != curBg || cell.Bold != curBold {
				if open {
					b.WriteString(escReset)
				}
				// One SGR sequence per change: bold, foreground, background.
				parts := make([]string, 0, 3)
				if cell.Bold {
					parts = append(parts, "1")
				}
				if code := cell.Fg.sgr(false); code != "" {
					parts = append(parts, code)
				}
				if code := cell.Bg.bgSgr(); code != "" {
					parts = append(parts, code)
				}
				if len(parts) > 0 {
					b.WriteString("\x1b[" + strings.Join(parts, ";") + "m")
					open = true
				}
				curFg, curBg, curBold = cell.Fg, cell.Bg, cell.Bold
			}
			b.WriteRune(cell.Ch)
		}
		if open {
			b.WriteString(escReset)
		}
	}
	return b.String()
}

// PlainText returns the canvas as plain text lines (for tests and --dump).
func (c *Canvas) PlainText() []string {
	out := make([]string, c.H)
	for y := 0; y < c.H; y++ {
		var b strings.Builder
		for x := 0; x < c.W; x++ {
			b.WriteRune(c.cells[y*c.W+x].Ch)
		}
		out[y] = b.String()
	}
	return out
}
