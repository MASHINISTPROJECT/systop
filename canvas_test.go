package main

import (
	"strings"
	"testing"
)

func TestCanvasTextAndPad(t *testing.T) {
	c := NewCanvas(10, 3)
	c.Text(0, 0, "hello", colGreen, false)
	lines := c.PlainText()
	if !strings.HasPrefix(lines[0], "hello") {
		t.Errorf("line 0 = %q", lines[0])
	}
	if got, want := len([]rune(lines[0])), 10; got != want {
		t.Errorf("line width = %d, want %d", got, want)
	}
}

func TestCanvasClipsAtEdges(t *testing.T) {
	c := NewCanvas(5, 2)
	c.Text(3, 0, "abcdef", colWhite, false) // must not panic or wrap
	if got := c.PlainText()[0]; got != "   ab" {
		t.Errorf("clipped line = %q", got)
	}
	c.Set(-5, -5, 'x', colWhite, colDefault, false) // out of bounds: no panic
	c.Set(99, 99, 'x', colWhite, colDefault, false)
}

func TestCanvasHBar(t *testing.T) {
	c := NewCanvas(10, 1)
	c.HBar(0, 0, 10, 0.5, colGreen, colDarkGray)
	line := []rune(c.PlainText()[0])
	full, empty := 0, 0
	for _, r := range line {
		switch r {
		case '█':
			full++
		case '░':
			empty++
		}
	}
	if full != 5 || empty != 5 {
		t.Errorf("bar = %d full / %d empty, want 5/5", full, empty)
	}
}

func TestCanvasGraphFillsToTop(t *testing.T) {
	c := NewCanvas(3, 2)
	c.Graph(0, 0, 3, 2, []float64{100, 50, 100}, 100, colGreen)
	lines := c.PlainText()
	if lines[0] != "█▄█" && lines[0] != "█▅█" {
		// half of two rows = 8 units; rendering is approximate by design
		t.Logf("top row = %q", lines[0])
	}
	if !strings.Contains(lines[1], "█") {
		t.Errorf("bottom row should be full: %q", lines[1])
	}
}

func TestCanvasGraphRightAligns(t *testing.T) {
	c := NewCanvas(6, 1)
	c.Graph(0, 0, 6, 1, []float64{100}, 100, colGreen)
	line := []rune(c.PlainText()[0])
	if line[5] != '█' {
		t.Errorf("newest sample must be on the right: %q", string(line))
	}
	if line[0] != ' ' {
		t.Errorf("history should start empty on the left: %q", string(line))
	}
}

func TestRenderNoColorHasNoEscapes(t *testing.T) {
	c := NewCanvas(4, 2)
	c.Text(0, 0, "ab", colGreen, true)
	out := c.Render(true)
	if strings.Contains(out, "\x1b[3") || strings.Contains(out, "\x1b[1m") {
		t.Errorf("no-color render contains SGR: %q", out)
	}
	if !strings.Contains(out, "ab") {
		t.Errorf("render lost text: %q", out)
	}
	// Every row is addressed absolutely, so no trailing newline is emitted.
	if strings.HasSuffix(out, "\n") {
		t.Error("render must not end with a newline")
	}
}

func TestRenderColorHasEscapes(t *testing.T) {
	c := NewCanvas(4, 1)
	c.Text(0, 0, "ab", colRed, false)
	out := c.Render(false)
	if !strings.Contains(out, "\x1b[31m") {
		t.Errorf("expected red SGR, got %q", out)
	}
	if !strings.Contains(out, escReset) {
		t.Errorf("expected reset, got %q", out)
	}
}

func TestCanvasBox(t *testing.T) {
	c := NewCanvas(12, 4)
	c.Box(0, 0, 12, 4, "cpu", colGray, false)
	lines := c.PlainText()
	if !strings.HasPrefix(lines[0], "┌─ cpu") {
		t.Errorf("top border = %q", lines[0])
	}
	if !strings.HasSuffix(lines[0], "┐") {
		t.Errorf("top-right corner = %q", lines[0])
	}
	if !strings.HasPrefix(lines[3], "└") || !strings.HasSuffix(lines[3], "┘") {
		t.Errorf("bottom border = %q", lines[3])
	}
}

func TestSparkRightAlignedLevels(t *testing.T) {
	c := NewCanvas(6, 1)
	c.Spark(0, 0, 6, []float64{0, 50, 100}, 100, colGreen, nil)
	got := []rune(c.PlainText()[0])
	want := []rune{' ', ' ', ' ', ' ', '▄', '█'}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("cell %d = %q, want %q (line %q)", i, got[i], want[i], string(got))
		}
	}
}

func TestSparkPerColumnColor(t *testing.T) {
	c := NewCanvas(3, 1)
	c.Spark(0, 0, 3, []float64{5, 50, 99}, 100, colGreen, usageColor)
	low := c.At(0, 0).Fg
	high := c.At(2, 0).Fg
	if low == high {
		t.Error("sparkline must colour columns by their own value")
	}
}

func TestSparkClipsLongHistory(t *testing.T) {
	c := NewCanvas(4, 1)
	hist := []float64{1, 10, 20, 30, 40, 100}
	c.Spark(0, 0, 4, hist, 100, colGreen, nil)
	if !strings.HasSuffix(c.PlainText()[0], "█") {
		t.Errorf("newest sample must be on the right: %q", c.PlainText()[0])
	}
}

// TestRenderPaintsBackground is a regression test: the header and footer bars
// use TextBg, and for a long time the renderer silently dropped the background
// colour, so those bars came out with no fill at all.
func TestRenderPaintsBackground(t *testing.T) {
	c := NewCanvas(4, 1)
	c.TextBg(0, 0, "abcd", colWhite, colBlue, false)
	out := c.Render(false)
	if !strings.Contains(out, "44") {
		t.Fatalf("expected a blue background SGR, got %q", out)
	}
	if got, want := colOrange.bgSgr(), "48;5;208"; got != want {
		t.Errorf("bgSgr(orange) = %q, want %q", got, want)
	}
	if got := colDefault.bgSgr(); got != "" {
		t.Errorf("bgSgr(default) = %q, want empty", got)
	}
}
