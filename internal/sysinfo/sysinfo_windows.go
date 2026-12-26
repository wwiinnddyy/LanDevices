//go:build windows

package sysinfo

import (
	"os"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetDiskFreeSpaceExW  = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetTickCount64       = kernel32.NewProc("GetTickCount64")
	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")

	cpuMu       sync.Mutex
	prevIdle    uint64
	prevKernel  uint64
	prevUser    uint64
	hasPrevCPU  bool
)

type fileTime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

func (ft fileTime) uint64() uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

type memoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

func platformDisplayName() string {
	return "Windows (" + runtime.GOARCH + ")"
}

func fillPlatformMetrics(info *Info) {
	var mem memoryStatusEx
	mem.dwLength = uint32(unsafe.Sizeof(mem))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&mem))); r != 0 {
		info.TotalMem = mem.ullTotalPhys
		info.FreeMem = mem.ullAvailPhys
	}

	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	if !strings.HasSuffix(drive, `\`) {
		drive += `\`
	}
	info.DiskPath = drive
	if p, err := syscall.UTF16PtrFromString(drive); err == nil {
		var freeAvail, totalBytes, totalFree uint64
		if r, _, _ := procGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(p)),
			uintptr(unsafe.Pointer(&freeAvail)),
			uintptr(unsafe.Pointer(&totalBytes)),
			uintptr(unsafe.Pointer(&totalFree)),
		); r != 0 {
			info.TotalDisk = totalBytes
			info.FreeDisk = freeAvail
		}
	}

	if ms, _, _ := procGetTickCount64.Call(); ms > 0 {
		info.Uptime = time.Duration(ms) * time.Millisecond
	}

	var idleFT, kernelFT, userFT fileTime
	if r, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idleFT)),
		uintptr(unsafe.Pointer(&kernelFT)),
		uintptr(unsafe.Pointer(&userFT)),
	); r != 0 {
		idle, kernel, user := idleFT.uint64(), kernelFT.uint64(), userFT.uint64()
		cpuMu.Lock()
		if hasPrevCPU {
			dIdle := idle - prevIdle
			dKernel := kernel - prevKernel
			dUser := user - prevUser
			total := dKernel + dUser
			if total > 0 && dIdle <= total {
				info.UsedCPUPct = float64(total-dIdle) / float64(total) * 100
			}
		}
		prevIdle, prevKernel, prevUser = idle, kernel, user
		hasPrevCPU = true
		cpuMu.Unlock()
	}
}
