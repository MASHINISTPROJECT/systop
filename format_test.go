package main

import (
	"testing"
	"time"
)

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.00 KiB"},
		{1536, "1.50 KiB"},
		{1024 * 1024, "1.00 MiB"},
		{3.5 * 1024 * 1024 * 1024, "3.50 GiB"},
	}
	for _, c := range cases {
		if got := formatBytes(c.in); got != c.want {
			t.Errorf("formatBytes(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFormatRate(t *testing.T) {
	if got := formatRate(0); got != "0 B/s" {
		t.Errorf("formatRate(0) = %q", got)
	}
	if got := formatRate(2048); got != "2.00 KiB/s" {
		t.Errorf("formatRate(2048) = %q", got)
	}
}

func TestFormatPct(t *testing.T) {
	cases := map[float64]string{0: "0.0%", 5.25: "5.2%", 42.4: "42%", 99.99: "100%"}
	for in, want := range cases {
		if got := formatPct(in); got != want {
			t.Errorf("formatPct(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatUptime(t *testing.T) {
	if got := formatUptime(3*time.Hour + 4*time.Minute + 5*time.Second); got != "03:04:05" {
		t.Errorf("uptime = %q", got)
	}
	if got := formatUptime(26 * time.Hour); got != "1d 02:00" {
		t.Errorf("uptime days = %q", got)
	}
}

func TestPadAndTruncate(t *testing.T) {
	if got := truncate("abcdef", 4); got != "abc…" {
		t.Errorf("truncate = %q", got)
	}
	if got := padRight("ab", 5); got != "ab   " {
		t.Errorf("padRight = %q", got)
	}
	if got := padLeft("ab", 4); got != "  ab" {
		t.Errorf("padLeft = %q", got)
	}
	if got := padRight("abcdef", 3); got != "ab…" {
		t.Errorf("padRight truncating = %q", got)
	}
}

func TestTrimModelTail(t *testing.T) {
	cases := map[string]string{
		"Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz": "Intel(R) Xeon(R) CPU E5-2680 v4",
		"AMD Ryzen 9 5900X 12-Core Processor":       "AMD Ryzen 9 5900X 12-Core Processor",
		"ARMv7 Processor rev 4 (v7l)":               "ARMv7 Processor rev 4 (v7l)",
		"some board @ 3.0GHz":                       "some board",
	}
	for in, want := range cases {
		if got := trimModelTail(in); got != want {
			t.Errorf("trimModelTail(%q) = %q, want %q", in, got, want)
		}
	}
}
