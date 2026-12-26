package sysinfo

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"strings"
	"time"
)

// ProcessInfo summarizes a running local process's resource consumption.
type ProcessInfo struct {
	PID      uint32
	Name     string
	MemBytes uint64
	CPUPct   float64
}

// Info describes real runtime and hardware information of the local client device.
type Info struct {
	Hostname        string
	PlatformName    string
	OS              string
	Arch            string
	CPUCount        int
	UsedCPUPct      float64
	GoVersion       string
	HomeDir         string
	TempDir         string
	LocalIP         string
	TotalMem        uint64
	FreeMem         uint64
	UsedMemPct      float64
	DiskPath        string
	TotalDisk       uint64
	FreeDisk        uint64
	UsedDiskPct     float64
	NetDownBps      float64
	NetUpBps        float64
	DiskReadBps     float64
	DiskWriteBps    float64
	DiskIOAvailable bool
	TopProcesses    []ProcessInfo
	Uptime          time.Duration
}

// Collect reads local host telemetry using platform-specific pure-Go adapters.
func Collect() Info {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "LOCAL-DEVICE"
	}
	home, _ := os.UserHomeDir()

	info := Info{
		Hostname:     host,
		PlatformName: platformDisplayName(),
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		CPUCount:     runtime.NumCPU(),
		GoVersion:    runtime.Version(),
		HomeDir:      home,
		TempDir:      os.TempDir(),
		LocalIP:      primaryLocalIP(),
	}

	fillPlatformMetrics(&info)

	if info.TotalMem > 0 && info.FreeMem <= info.TotalMem {
		info.UsedMemPct = float64(info.TotalMem-info.FreeMem) / float64(info.TotalMem) * 100
	}
	if info.TotalDisk > 0 && info.FreeDisk <= info.TotalDisk {
		info.UsedDiskPct = float64(info.TotalDisk-info.FreeDisk) / float64(info.TotalDisk) * 100
	}
	return info
}

func primaryLocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() {
			continue
		}
		if v4 := ipNet.IP.To4(); v4 != nil {
			return v4.String()
		}
	}
	return "127.0.0.1"
}

// FormatUptime formats a duration into a compact Chinese label.
func FormatUptime(d time.Duration) string {
	if d <= 0 {
		return "暂不可用"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%d 天 %d 小时 %d 分", days, hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%d 小时 %d 分", hours, mins)
	}
	return fmt.Sprintf("%d 分钟", mins)
}
