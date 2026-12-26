//go:build linux

package sysinfo

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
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
}
