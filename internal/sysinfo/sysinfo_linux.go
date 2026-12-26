//go:build linux

package sysinfo

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	cpuMu      sync.Mutex
	prevIdle   uint64
	prevTotal  uint64
	hasPrevCPU bool
)

func platformDisplayName() string {
	return "Linux (" + runtime.GOARCH + ")"
}

func fillPlatformMetrics(info *Info) {
	if f, err := os.Open("/proc/meminfo"); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 2 {
				continue
			}
			valKB, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				continue
			}
			switch fields[0] {
			case "MemTotal:":
				info.TotalMem = valKB * 1024
			case "MemAvailable:":
				info.FreeMem = valKB * 1024
			}
		}
	}

	info.DiskPath = "/"
	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err == nil && st.Bsize > 0 {
		info.TotalDisk = st.Blocks * uint64(st.Bsize)
		info.FreeDisk = st.Bavail * uint64(st.Bsize)
	}

	if raw, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) > 0 {
			if secs, err := strconv.ParseFloat(fields[0], 64); err == nil && secs > 0 {
				info.Uptime = time.Duration(secs * float64(time.Second))
			}
		}
	}

	if raw, err := os.ReadFile("/proc/stat"); err == nil {
		if nl := strings.IndexByte(string(raw), '\n'); nl > 0 {
			fields := strings.Fields(string(raw[:nl]))
			if len(fields) >= 5 && fields[0] == "cpu" {
				var total, idle uint64
				for i := 1; i < len(fields); i++ {
					v, err := strconv.ParseUint(fields[i], 10, 64)
					if err != nil {
						continue
					}
					total += v
					if i == 4 || i == 5 {
						idle += v
					}
				}
				cpuMu.Lock()
				if hasPrevCPU && total > prevTotal {
					dTotal := total - prevTotal
					dIdle := idle - prevIdle
					if dIdle <= dTotal {
						info.UsedCPUPct = float64(dTotal-dIdle) / float64(dTotal) * 100
					}
				}
				prevIdle, prevTotal = idle, total
				hasPrevCPU = true
				cpuMu.Unlock()
			}
		}
	}
}
