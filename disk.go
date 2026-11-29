package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// Mount is one mounted filesystem and its usage.
type Mount struct {
	Source string
	Target string
	FSType string
	Total  uint64
	Free   uint64
	Used   uint64
}

func (m Mount) UsedPct() float64 {
	if m.Total == 0 {
		return 0
	}
	return float64(m.Used) / float64(m.Total) * 100
}

// diskIOCounters are cumulative sectors of one block device.
type diskIOCounters struct {
	readSectors  uint64
	writeSectors uint64
}

const sectorSize = 512

// physicalDevice matches real block devices and skips partitions/loops.
var physicalDevice = regexp.MustCompile(`^(sd[a-z]+|nvme\d+n\d+|vd[a-z]+|xvd[a-z]+|hd[a-z]+|mmcblk\d+)$`)

// parseDiskstats parses /proc/diskstats into per-device cumulative counters.
func parseDiskstats(data []byte) map[string]diskIOCounters {
	out := make(map[string]diskIOCounters)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 {
			continue
		}
		name := fields[2]
		if !physicalDevice.MatchString(name) {
			continue
		}
		read, _ := strconv.ParseUint(fields[5], 10, 64)  // sectors read
		wrote, _ := strconv.ParseUint(fields[9], 10, 64) // sectors written
		out[name] = diskIOCounters{readSectors: read, writeSectors: wrote}
	}
	return out
}

// realFS lists filesystems worth showing in the disk box.
var realFS = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true,
	"zfs": true, "vfat": true, "exfat": true, "ntfs": true, "ntfs3": true,
	"f2fs": true, "reiserfs": true, "jfs": true, "overlay": true,
	"nfs": true, "nfs4": true, "cifs": true, "fuseblk": true,
}

// readMounts reads /proc/mounts and returns real filesystems with usage.
func readMounts() []Mount {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []Mount
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		src := unescapeMount(fields[0])
		target := unescapeMount(fields[1])
		fstype := fields[2]
		if !realFS[fstype] {
			continue
		}
		if seen[src] || seen[target] {
			continue
		}
		if isPseudoMount(target) {
			continue
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(target, &st); err != nil {
			continue
		}
		total := st.Blocks * uint64(st.Bsize)
		free := st.Bavail * uint64(st.Bsize)
		if total == 0 {
			continue
		}
		seen[src] = true
		seen[target] = true
		out = append(out, Mount{
			Source: src, Target: target, FSType: fstype,
			Total: total, Free: free, Used: total - free,
		})
	}
	return out
}

// isPseudoMount filters container/system mounts that only add noise.
func isPseudoMount(target string) bool {
	for _, p := range []string{"/proc", "/sys", "/dev/pts", "/dev/shm", "/run", "/snap", "/var/lib/docker"} {
		if target == p || strings.HasPrefix(target, p+"/") {
			// Keep /run/media and /run/user out of the filter? They are
			// pseudo too, so skipping them is fine.
			return true
		}
	}
	return false
}

// unescapeMount decodes the octal escapes (\040 for space) used in /proc/mounts.
func unescapeMount(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// hostname is used in the header.
func hostname() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	if h := readTrim("/proc/sys/kernel/hostname"); h != "" {
		return h
	}
	return filepath.Base("/")
}
