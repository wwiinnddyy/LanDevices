//go:build darwin

package sysinfo

import (
	"runtime"

	"golang.org/x/sys/unix"
)

func platformDisplayName() string {
	return "macOS (" + runtime.GOARCH + ")"
}

func fillPlatformMetrics(info *Info) {
	if total, err := unix.SysctlUint64("hw.memsize"); err == nil {
		info.TotalMem = total
	}
	info.DiskPath = "/"
	var st unix.Statfs_t
	if err := unix.Statfs("/", &st); err == nil && st.Bsize > 0 {
		info.TotalDisk = st.Blocks * uint64(st.Bsize)
		info.FreeDisk = st.Bavail * uint64(st.Bsize)
	}
}
