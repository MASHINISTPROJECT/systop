package main

import (
	"strconv"
	"strings"
)

// netCounters are cumulative per-interface byte counters.
type netCounters struct {
	rx, tx uint64
}

// parseNetDev parses /proc/net/dev.
//
//	Inter-|   Receive                                                |  Transmit
//	 face |bytes    packets errs drop fifo frame compressed multicast|bytes ...
//	    lo:  123456     789    0    0    0     0          0         0   123456 ...
func parseNetDev(data []byte) map[string]netCounters {
	out := make(map[string]netCounters)
	for _, line := range strings.Split(string(data), "\n") {
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		name := strings.TrimSpace(line[:idx])
		if name == "" {
			continue
		}
		fields := strings.Fields(line[idx+1:])
		if len(fields) < 9 {
			continue
		}
		rx, err1 := strconv.ParseUint(fields[0], 10, 64)
		tx, err2 := strconv.ParseUint(fields[8], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		out[name] = netCounters{rx: rx, tx: tx}
	}
	return out
}

// rate returns per-second deltas between two counter samples.
func rate(prev, cur uint64, seconds float64) float64 {
	if seconds <= 0 || cur < prev {
		return 0
	}
	return float64(cur-prev) / seconds
}
