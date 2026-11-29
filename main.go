// Command systop is a terminal system monitor for Linux in the spirit of
// btop++/htop: CPU, memory, network, disks and processes, drawn with plain
// ANSI escapes and fed exclusively by /proc and /sys.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const version = "0.3.1"

func main() {
	os.Exit(run(os.Args[1:]))
}

// intervalFlag accepts milliseconds ("1000") or a duration ("1s", "500ms").
type intervalFlag time.Duration

func (f *intervalFlag) String() string { return time.Duration(*f).String() }

func (f *intervalFlag) Set(s string) error {
	if ms, err := strconv.Atoi(s); err == nil {
		if ms <= 0 {
			return fmt.Errorf("must be positive")
		}
		*f = intervalFlag(time.Duration(ms) * time.Millisecond)
		return nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("want milliseconds (1000) or a duration (1s, 500ms)")
	}
	if d <= 0 {
		return fmt.Errorf("must be positive")
	}
	*f = intervalFlag(d)
	return nil
}

func run(args []string) int {
	fs := flag.NewFlagSet("systop", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var interval = intervalFlag(500 * time.Millisecond)
	var noColor, showVersion, plain, dump bool

	fs.Var(&interval, "interval", "refresh interval, ms (500) or duration (500ms, 1s); default 500ms")
	fs.BoolVar(&noColor, "no-color", false, "disable colors")
	fs.BoolVar(&plain, "plain", false, "print one snapshot line per interval (no TUI)")
	fs.BoolVar(&dump, "dump", false, "print one static frame as plain text and exit")
	fs.BoolVar(&showVersion, "v", false, "print version and exit")
	fs.BoolVar(&showVersion, "version", false, "print version and exit")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "systop %s — terminal system monitor (btop/htop alternative)\n\n", version)
		fmt.Fprintf(os.Stderr, "Usage:\n  systop [options]\n\nOptions:\n")
		fs.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nKeys:\n"+
			"  q, Ctrl+C      quit          s              cycle sort\n"+
			"  ↑/↓, PgUp/PgDn navigate      r              reverse sort\n"+
			"  /              filter        x              kill process\n"+
			"  p              pause         [ ]            slower / faster\n"+
			"  h, ?           help\n")
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "systop: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if showVersion {
		fmt.Printf("%s %s\n", progName(), version)
		return 0
	}
	iv := time.Duration(interval)
	if iv < 100*time.Millisecond || iv > 30*time.Second {
		fmt.Fprintln(os.Stderr, "systop: -interval must be between 100ms and 30s")
		return 2
	}

	app := NewApp(iv, noColor)

	if dump {
		app.sampler.Sample()
		time.Sleep(150 * time.Millisecond)
		app.collect()
		app.width, app.height = 140, 40
		// COLUMNS/LINES let --dump show another terminal size:
		//   COLUMNS=120 LINES=35 systop --dump
		if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n >= 20 {
			app.width = n
		}
		if n, err := strconv.Atoi(os.Getenv("LINES")); err == nil && n >= 6 {
			app.height = n
		}
		c := app.buildCanvas()
		if os.Getenv("SYSTOP_DUMP_ANSI") != "" && !noColor {
			// Interior use: keep the escape codes so the frame can be turned
			// into a screenshot or an HTML preview.
			fmt.Print(c.Render(false))
			return 0
		}
		for _, line := range c.PlainText() {
			fmt.Println(strings.TrimRight(line, " "))
		}
		return 0
	}

	if plain || !isTTY(os.Stdin) || !isTTY(os.Stdout) {
		if !plain {
			fmt.Fprintln(os.Stderr, "systop: no TTY detected, falling back to plain output (use a terminal for the TUI)")
		}
		return runPlain(app, iv)
	}
	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "systop: %v\n", err)
		return 1
	}
	return 0
}

// runPlain prints one machine-readable line per interval.
func runPlain(app *App, interval time.Duration) int {
	_, _ = app.sampler.Sample()
	time.Sleep(120 * time.Millisecond)
	app.collect()

	quit := make(chan os.Signal, 2)
	notifyQuit(quit)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	printLine := func() {
		s := app.snap
		if s == nil {
			return
		}
		fmt.Printf("cpu=%.1f%% mem=%.1f%% swap=%.1f%% rx=%s tx=%s read=%s write=%s procs=%d load1=%.2f\n",
			s.CPU.Total, s.Mem.UsedPct(), s.Mem.SwapPct(),
			formatRate(s.Net.Rx), formatRate(s.Net.Tx),
			formatRate(s.Disk.Read), formatRate(s.Disk.Write),
			s.ProcsN, s.Load[0])
	}
	printLine()
	for {
		select {
		case <-quit:
			return 0
		case <-ticker.C:
			app.collect()
			printLine()
		}
	}
}

// progName is the name the binary was invoked as, so an install under a
// different name (systop -> systop2, netstat -> nstat) reports itself correctly.
func progName() string {
	if len(os.Args) > 0 {
		if base := filepath.Base(os.Args[0]); base != "" && base != "." {
			return base
		}
	}
	return "systop"
}
