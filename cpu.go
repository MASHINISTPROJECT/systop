package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// cpuTimes are the cumulative jiffies of one CPU line in /proc/stat.
type cpuTimes struct {
	total uint64
	idle  uint64
}

// parseProcStat parses /proc/stat CPU lines. Index 0 is the aggregate "cpu"
// line, the rest follow as cpu0, cpu1, ...
func parseProcStat(data []byte) []cpuTimes {
	var out []cpuTimes
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "cpu") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		var sum, idle uint64
		for i, f := range fields[1:] {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				v = 0
			}
			sum += v
			// field order: user nice system idle iowait irq softirq steal ...
			if i == 3 || i == 4 {
				idle += v
			}
		}
		out = append(out, cpuTimes{total: sum, idle: idle})
	}
	return out
}

// cpuUsage returns busy percentage between two samples.
func cpuUsage(prev, cur cpuTimes) float64 {
	if cur.total <= prev.total {
		return 0
	}
	dTotal := float64(cur.total - prev.total)
	dIdle := float64(0)
	if cur.idle > prev.idle {
		dIdle = float64(cur.idle - prev.idle)
	}
	usage := (dTotal - dIdle) / dTotal * 100
	if usage < 0 {
		usage = 0
	}
	if usage > 100 {
		usage = 100
	}
	return usage
}

// cpuModel returns the human-readable CPU name from /proc/cpuinfo.
func cpuModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "model name") || strings.HasPrefix(line, "Model") ||
			strings.HasPrefix(line, "Hardware") || strings.HasPrefix(line, "cpu model") {
			if i := strings.Index(line, ":"); i >= 0 {
				return strings.TrimSpace(line[i+1:])
			}
		}
	}
	return ""
}

// cpuFreqMHz returns the average current frequency across cores, or 0 when
// cpufreq is not exposed (VMs, containers).
func cpuFreqMHz() float64 {
	matches, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*/cpufreq/scaling_cur_freq")
	if len(matches) == 0 {
		matches, _ = filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*/cpufreq/cpuinfo_cur_freq")
	}
	var sum float64
	var n int
	for _, m := range matches {
		data, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		khz, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
		if err != nil || khz <= 0 {
			continue
		}
		sum += khz / 1000
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// readTempC looks for a CPU temperature in hwmon and thermal zones and
// returns the hottest reading with its label ("" when nothing is available).
func readTempC() (float64, string) {
	best := 0.0
	label := ""

	hwmons, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, hw := range hwmons {
		name := readTrim(hw + "/name")
		inputs, _ := filepath.Glob(hw + "/temp[0-9]*_input")
		for _, in := range inputs {
			milli, err := strconv.ParseFloat(readTrim(in), 64)
			if err != nil || milli <= 0 {
				continue
			}
			c := milli / 1000
			// Ignore implausible readings some virtual drivers expose.
			if c < -20 || c > 150 {
				continue
			}
			if c > best {
				best = c
				label = name
				if l := readTrim(strings.TrimSuffix(in, "_input") + "_label"); l != "" {
					label = l
				}
			}
		}
	}

	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	for _, z := range zones {
		milli, err := strconv.ParseFloat(readTrim(z+"/temp"), 64)
		if err != nil || milli <= 0 {
			continue
		}
		c := milli / 1000
		if c < -20 || c > 150 {
			continue
		}
		if c > best {
			best = c
			label = readTrim(z + "/type")
		}
	}
	return best, label
}

func readTrim(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
