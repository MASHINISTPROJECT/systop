package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Proc is one row of the process table.
type Proc struct {
	PID     int
	PPID    int
	User    string
	Command string
	State   byte
	RSS     uint64
	CPU     float64 // percent of a single core
	MemPct  float64
	Threads int

	// cpuTicks is the cumulative CPU time in jiffies, kept for delta math.
	cpuTicks uint64
}

// clockTicks is USER_HZ. Linux exposes 100 on every mainstream
// architecture, and there is no portable way to read it without cgo.
const clockTicks = 100

// pageSize is cached because it is constant for the whole process lifetime.
var pageSize = uint64(os.Getpagesize())

// procEntry is the parsed subset of /proc/<pid>/stat we care about.
type procEntry struct {
	state   byte
	ppid    int
	utime   uint64
	stime   uint64
	threads int
	rss     uint64 // bytes
}

// parseProcStatLine parses one line of /proc/<pid>/stat. The command name can
// contain spaces and parentheses, so fields are read after the last ')'.
func parseProcStatLine(line string) (procEntry, bool) {
	var e procEntry
	open := strings.IndexByte(line, '(')
	close := strings.LastIndexByte(line, ')')
	if open < 0 || close < open {
		return e, false
	}
	rest := strings.Fields(line[close+1:])
	if len(rest) < 22 {
		return e, false
	}
	if len(rest[0]) > 0 {
		e.state = rest[0][0]
	}
	e.ppid, _ = strconv.Atoi(rest[1])
	e.utime, _ = strconv.ParseUint(rest[11], 10, 64)
	e.stime, _ = strconv.ParseUint(rest[12], 10, 64)
	e.threads, _ = strconv.Atoi(rest[17])
	rssPages, _ := strconv.ParseUint(rest[21], 10, 64)
	e.rss = rssPages * pageSize
	return e, true
}

// readUsers maps uid -> login name from /etc/passwd (no cgo, works statically).
func readUsers() map[string]string {
	users := make(map[string]string)
	data, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return users
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 3 {
			continue
		}
		users[fields[2]] = fields[0]
	}
	return users
}

// procStatusInfo reads Uid and VmRSS from /proc/<pid>/status.
func procStatusInfo(pid int) (uid string, rssKB uint64) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return "", 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, "Uid:"):
			if f := strings.Fields(line); len(f) > 1 {
				uid = f[1]
			}
		case strings.HasPrefix(line, "VmRSS:"):
			if f := strings.Fields(line); len(f) > 1 {
				v, _ := strconv.ParseUint(f[1], 10, 64)
				rssKB = v
			}
		}
	}
	return uid, rssKB
}

// procCommand returns the process command line, or the bracketed name for
// kernel threads which have an empty cmdline.
func procCommand(pid int, comm string) string {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err == nil && len(data) > 1 {
		s := strings.TrimRight(string(data), "\x00")
		s = strings.ReplaceAll(s, "\x00", " ")
		s = sanitizeText(s)
		return strings.TrimSpace(s)
	}
	return "[" + sanitizeText(comm) + "]"
}

// sanitizeText replaces control characters (including newlines from cmdlines
// like `node --eval "..."`) with spaces so a process can never break the table
// layout, and drops non-printable junk.
func sanitizeText(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r < 0x20 || r == 0x7f || r == 0x1b {
			out[i] = ' '
		}
	}
	return string(out)
}

// listPIDs returns the numeric directory names under /proc.
func listPIDs() []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	pids := make([]int, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		pids = append(pids, pid)
	}
	return pids
}

// readProcs samples the process table. prev holds pid -> cumulative jiffies
// from the previous sample (used to compute CPU%); elapsed is the time
// between samples, memTotal is used for the memory percentage.
func readProcs(prev map[int]uint64, elapsed time.Duration, memTotal uint64) ([]Proc, map[int]uint64, int, int) {
	users := readUsers()
	procs := make([]Proc, 0, 256)
	cur := make(map[int]uint64, 256)
	total, running := 0, 0
	secs := elapsed.Seconds()

	for _, pid := range listPIDs() {
		line, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil {
			continue
		}
		e, ok := parseProcStatLine(string(line))
		if !ok {
			continue
		}
		comm := ""
		if open := strings.IndexByte(string(line), '('); open >= 0 {
			if close := strings.LastIndexByte(string(line), ')'); close > open {
				comm = string(line)[open+1 : close]
			}
		}
		uid, rssKB := procStatusInfo(pid)
		rss := e.rss
		if rssKB > 0 {
			rss = rssKB * 1024
		}
		ticks := e.utime + e.stime
		cur[pid] = ticks

		var cpuPct float64
		if prevTicks, seen := prev[pid]; seen && secs > 0 && ticks >= prevTicks {
			cpuPct = float64(ticks-prevTicks) / clockTicks / secs * 100
		}
		var memPct float64
		if memTotal > 0 {
			memPct = float64(rss) / float64(memTotal) * 100
		}
		user := users[uid]
		if user == "" {
			user = uid
		}
		procs = append(procs, Proc{
			PID: pid, PPID: e.ppid, User: user, Command: procCommand(pid, comm),
			State: e.state, RSS: rss, CPU: cpuPct, MemPct: memPct, Threads: e.threads,
		})
		procs[len(procs)-1].cpuTicks = ticks
		total++
		if e.state == 'R' {
			running++
		}
	}
	return procs, cur, total, running
}
