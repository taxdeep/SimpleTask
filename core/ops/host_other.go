//go:build !linux

package ops

import (
	"context"
	"os"
	"runtime"
)

// readHost tells little here: Citus is deployed on Linux.
func readHost(_ context.Context, _ string) Host {
	h := Host{Cores: runtime.NumCPU(), OS: runtime.GOOS}
	h.Name, _ = os.Hostname()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	h.AppMemory = m.Sys
	return h
}

func diskUsage(string) *Usage { return nil }
