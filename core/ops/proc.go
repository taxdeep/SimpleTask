package ops

import (
	"strconv"
	"strings"
)

// The parsers of Linux's /proc files; kept apart so they are tested anywhere.

// cpuTimes reads the first line of /proc/stat: the ticks spent idle and in all.
func cpuTimes(stat string) (idle, all uint64, ok bool) {
	line, _, _ := strings.Cut(stat, "\n")
	f := strings.Fields(line)
	if len(f) < 6 || f[0] != "cpu" {
		return 0, 0, false
	}
	// user nice system idle iowait irq softirq steal; the guest times that
	// follow are already in user and nice.
	for i, s := range f[1:min(len(f), 9)] {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		all += n
		if i == 3 || i == 4 {
			idle += n
		}
	}
	return idle, all, true
}

// kilobytes reads the "Name:  123 kB" lines of /proc files, in bytes.
func kilobytes(text string) map[string]uint64 {
	out := map[string]uint64{}
	for _, l := range strings.Split(text, "\n") {
		name, rest, _ := strings.Cut(l, ":")
		f := strings.Fields(rest)
		if len(f) == 2 && f[1] == "kB" {
			if n, err := strconv.ParseUint(f[0], 10, 64); err == nil {
				out[name] = n * 1024
			}
		}
	}
	return out
}

// memory reads /proc/meminfo. Memory the system lends to its file cache is
// available, so it does not count as used.
func memory(meminfo string) (ram, swap *Usage) {
	m := kilobytes(meminfo)
	if total := m["MemTotal"]; total > 0 && m["MemAvailable"] <= total {
		ram = &Usage{Used: total - m["MemAvailable"], Total: total}
	}
	if total := m["SwapTotal"]; total > 0 && m["SwapFree"] <= total {
		swap = &Usage{Used: total - m["SwapFree"], Total: total}
	}
	return ram, swap
}
