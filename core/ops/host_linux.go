package ops

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// cpuSample is how long the processors are watched to say how busy they are.
const cpuSample = 400 * time.Millisecond

func readHost(ctx context.Context, dir string) Host {
	h := Host{Cores: runtime.NumCPU(), OS: osName()}
	h.Name, _ = os.Hostname()

	idle0, all0, ok := cpuTimes(read("/proc/stat"))
	if ok {
		select {
		case <-ctx.Done():
		case <-time.After(cpuSample):
		}
		if idle1, all1, ok := cpuTimes(read("/proc/stat")); ok && all1 > all0 && idle1 >= idle0 {
			busy := 100 * (1 - float64(idle1-idle0)/float64(all1-all0))
			busy = max(0, min(100, busy))
			h.CPU = &busy
		}
	}
	if f := strings.Fields(read("/proc/loadavg")); len(f) >= 3 {
		h.Load = &[3]string{f[0], f[1], f[2]}
	}
	h.Memory, h.Swap = memory(read("/proc/meminfo"))
	h.AppMemory = kilobytes(read("/proc/self/status"))["VmRSS"]
	if f := strings.Fields(read("/proc/uptime")); len(f) > 0 {
		s, _ := strconv.ParseFloat(f[0], 64)
		h.Uptime = int64(s)
	}
	h.Disk = diskUsage(dir)
	return h
}

func read(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func osName() string {
	for _, l := range strings.Split(read("/etc/os-release"), "\n") {
		if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return "Linux"
}

func diskUsage(dir string) *Usage {
	var st syscall.Statfs_t
	if dir == "" || syscall.Statfs(dir, &st) != nil {
		if syscall.Statfs("/", &st) != nil {
			return nil
		}
	}
	bs := uint64(st.Bsize)
	// As df does: what only root may still use counts as neither.
	used := (st.Blocks - st.Bfree) * bs
	return &Usage{Used: used, Total: used + st.Bavail*bs}
}
