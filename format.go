package main

import (
	"fmt"
	"strings"
	"time"
)

// formatBytes renders a byte count with IEC units (1024-based), the way
// htop/btop do: 1536 -> "1.50 KiB".
func formatBytes(b float64) string {
	if b < 0 {
		b = 0
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	u := 0
	for b >= 1024 && u < len(units)-1 {
		b /= 1024
		u++
	}
	if u == 0 {
		return fmt.Sprintf("%.0f %s", b, units[u])
	}
	return fmt.Sprintf("%s %s", trimNum(b), units[u])
}

// trimNum prints 1-2 decimals depending on magnitude.
func trimNum(v float64) string {
	switch {
	case v >= 100:
		return fmt.Sprintf("%.0f", v)
	case v >= 10:
		return fmt.Sprintf("%.1f", v)
	default:
		return fmt.Sprintf("%.2f", v)
	}
}

// formatRate renders bytes per second.
func formatRate(bps float64) string {
	if bps < 0 {
		bps = 0
	}
	// A dash reads better than "0 B/s" in narrow columns.
	if bps < 0.5 {
		return "0 B/s"
	}
	return formatBytes(bps) + "/s"
}

// formatPct renders a percentage with one decimal below 10%.
func formatPct(v float64) string {
	if v < 0 {
		v = 0
	}
	if v >= 99.95 {
		return "100%"
	}
	if v >= 10 {
		return fmt.Sprintf("%.0f%%", v)
	}
	return fmt.Sprintf("%.1f%%", v)
}

// formatUptime renders a duration as "3d 04:05".
func formatUptime(d time.Duration) string {
	s := int64(d.Seconds())
	days := s / 86400
	h := (s % 86400) / 3600
	m := (s % 3600) / 60
	if days > 0 {
		return fmt.Sprintf("%dd %02d:%02d", days, h, m)
	}
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s%60)
}

// trimModelTail drops the " @ 2.60GHz" tail some /proc/cpuinfo model names
// carry: systop shows the live frequency next to it, so repeating the nominal
// one is just noise.
func trimModelTail(model string) string {
	if i := strings.Index(model, " @ "); i > 0 {
		if strings.HasSuffix(strings.TrimSpace(model[i+3:]), "Hz") {
			return strings.TrimSpace(model[:i])
		}
	}
	return model
}

// formatMHz renders a CPU frequency.
func formatMHz(mhz float64) string {
	if mhz <= 0 {
		return ""
	}
	if mhz >= 1000 {
		return fmt.Sprintf("%.2f GHz", mhz/1000)
	}
	return fmt.Sprintf("%.0f MHz", mhz)
}

// truncate cuts s to at most w cells (runes, so UTF-8 graphs survive).
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	return string(r[:w-1]) + "…"
}

// padRight pads s with spaces to exactly w cells (truncating if needed).
func padRight(s string, w int) string {
	s = truncate(s, w)
	n := w - len([]rune(s))
	if n <= 0 {
		return s
	}
	return s + strings.Repeat(" ", n)
}

// padLeft right-aligns s in w cells.
func padLeft(s string, w int) string {
	s = truncate(s, w)
	n := w - len([]rune(s))
	if n <= 0 {
		return s
	}
	return strings.Repeat(" ", n) + s
}
