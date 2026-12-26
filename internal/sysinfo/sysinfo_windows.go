//go:build windows

package sysinfo

import (
	"encoding/binary"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	iphlpapi                     = syscall.NewLazyDLL("iphlpapi.dll")
	procGlobalMemoryStatusEx     = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetDiskFreeSpaceExW      = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetTickCount64           = kernel32.NewProc("GetTickCount64")
	procGetSystemTimes           = kernel32.NewProc("GetSystemTimes")
	procDeviceIoControl          = kernel32.NewProc("DeviceIoControl")
	procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = kernel32.NewProc("Process32FirstW")
	procProcess32NextW           = kernel32.NewProc("Process32NextW")
	procOpenProcess              = kernel32.NewProc("OpenProcess")
	procCloseHandle              = kernel32.NewProc("CloseHandle")
	procK32GetProcessMemoryInfo  = kernel32.NewProc("K32GetProcessMemoryInfo")
	procGetProcessTimes          = kernel32.NewProc("GetProcessTimes")
	procGetIfTable               = iphlpapi.NewProc("GetIfTable")

	cpuMu          sync.Mutex
	prevIdle       uint64
	prevKernel     uint64
	prevUser       uint64
	hasPrevCPU     bool
	prevSampleTime time.Time
	prevNetIn      uint64
	prevNetOut     uint64
	hasPrevNet     bool
	prevDiskRead   uint64
	prevDiskWrite  uint64
	hasPrevDisk    bool
	prevProcTimes  = map[uint32]uint64{}
)

const (
	th32csSnapProcess              = 0x00000002
	processQueryLimitedInformation = 0x1000
	ioctlDiskPerformance           = 0x00070020
	ifTypeSoftwareLoopback         = 24
	ifOperStatusOperational        = 4
	mibIfRowSize                   = 860
	mibIfRowTypeOffset             = 516
	mibIfRowOperStatusOffset       = 544
	mibIfRowInOctetsOffset         = 552
	mibIfRowOutOctetsOffset        = 576
)

type processEntry32W struct {
	Size              uint32
	Usage             uint32
	ProcessID         uint32
	DefaultHeapID     uintptr
	ModuleID          uint32
	Threads           uint32
	ParentProcessID   uint32
	PriClassBase      int32
	Flags             uint32
	ExeFile           [260]uint16
}

type processMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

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

	now := time.Now()
	cpuMu.Lock()
	elapsed := now.Sub(prevSampleTime).Seconds()
	prevSampleTime = now
	cpuMu.Unlock()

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

	fillNetRates(info, elapsed)
	fillDiskRates(info, elapsed)
	info.TopProcesses = collectTopProcesses(elapsed, info.CPUCount)
}

func fillNetRates(info *Info, elapsed float64) {
	var size uint32
	_, _, _ = procGetIfTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size == 0 || size > 4<<20 {
		return
	}
	buf := make([]byte, size)
	ret, _, _ := procGetIfTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if ret != 0 || len(buf) < 4 {
		return
	}
	num := int(binary.LittleEndian.Uint32(buf[0:4]))
	var inSum, outSum uint64
	for i := 0; i < num; i++ {
		off := 4 + i*mibIfRowSize
		if off+mibIfRowSize > len(buf) {
			break
		}
		ifType := binary.LittleEndian.Uint32(buf[off+mibIfRowTypeOffset:])
		oper := binary.LittleEndian.Uint32(buf[off+mibIfRowOperStatusOffset:])
		if ifType == ifTypeSoftwareLoopback || oper < ifOperStatusOperational {
			continue
		}
		inSum += uint64(binary.LittleEndian.Uint32(buf[off+mibIfRowInOctetsOffset:]))
		outSum += uint64(binary.LittleEndian.Uint32(buf[off+mibIfRowOutOctetsOffset:]))
	}
	cpuMu.Lock()
	if hasPrevNet && elapsed > 0.1 {
		if inSum >= prevNetIn {
			info.NetDownBps = float64(inSum-prevNetIn) / elapsed
		}
		if outSum >= prevNetOut {
			info.NetUpBps = float64(outSum-prevNetOut) / elapsed
		}
	}
	prevNetIn, prevNetOut = inSum, outSum
	hasPrevNet = true
	cpuMu.Unlock()
}

func fillDiskRates(info *Info, elapsed float64) {
	drive := strings.TrimSuffix(info.DiskPath, `\`)
	if drive == "" {
		drive = "C:"
	}
	volPath, err := syscall.UTF16PtrFromString(`\\.\` + drive)
	if err != nil {
		return
	}
	h, err := syscall.CreateFile(
		volPath,
		0,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		0,
		0,
	)
	if err != nil || h == syscall.InvalidHandle {
		return
	}
	defer syscall.CloseHandle(h)

	var outBuf [128]byte
	var returned uint32
	ok, _, _ := procDeviceIoControl.Call(
		uintptr(h),
		ioctlDiskPerformance,
		0, 0,
		uintptr(unsafe.Pointer(&outBuf[0])), uintptr(len(outBuf)),
		uintptr(unsafe.Pointer(&returned)),
		0,
	)
	if ok == 0 || returned < 16 {
		return
	}
	bytesRead := binary.LittleEndian.Uint64(outBuf[0:8])
	bytesWrite := binary.LittleEndian.Uint64(outBuf[8:16])
	info.DiskIOAvailable = true

	cpuMu.Lock()
	if hasPrevDisk && elapsed > 0.1 {
		if bytesRead >= prevDiskRead {
			info.DiskReadBps = float64(bytesRead-prevDiskRead) / elapsed
		}
		if bytesWrite >= prevDiskWrite {
			info.DiskWriteBps = float64(bytesWrite-prevDiskWrite) / elapsed
		}
	}
	prevDiskRead, prevDiskWrite = bytesRead, bytesWrite
	hasPrevDisk = true
	cpuMu.Unlock()
}

func collectTopProcesses(elapsed float64, cpuCount int) []ProcessInfo {
	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == uintptr(syscall.InvalidHandle) {
		return nil
	}
	defer procCloseHandle.Call(snap)

	if cpuCount < 1 {
		cpuCount = 1
	}
	var entry processEntry32W
	entry.Size = uint32(unsafe.Sizeof(entry))
	r, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	if r == 0 {
		return nil
	}

	nextTimes := make(map[uint32]uint64, 128)
	cpuMu.Lock()
	oldTimes := prevProcTimes
	cpuMu.Unlock()

	var procs []ProcessInfo
	for {
		pid := entry.ProcessID
		if pid > 0 {
			name := syscall.UTF16ToString(entry.ExeFile[:])
			if h, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid)); h != 0 {
				var pmc processMemoryCounters
				pmc.CB = uint32(unsafe.Sizeof(pmc))
				var memBytes uint64
				if ok, _, _ := procK32GetProcessMemoryInfo.Call(h, uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.CB)); ok != 0 {
					memBytes = uint64(pmc.WorkingSetSize)
				}
				var cFT, eFT, kFT, uFT fileTime
				var cpuPct float64
				if ok, _, _ := procGetProcessTimes.Call(
					h,
					uintptr(unsafe.Pointer(&cFT)),
					uintptr(unsafe.Pointer(&eFT)),
					uintptr(unsafe.Pointer(&kFT)),
					uintptr(unsafe.Pointer(&uFT)),
				); ok != 0 {
					total := kFT.uint64() + uFT.uint64()
					nextTimes[pid] = total
					if prev, had := oldTimes[pid]; had && total >= prev && elapsed > 0.1 {
						// FILETIME units are 100ns intervals (1e7 per second).
						cpuPct = float64(total-prev) / (elapsed * 1e7 * float64(cpuCount)) * 100
						if cpuPct > 100 {
							cpuPct = 100
						}
					}
				}
				procCloseHandle.Call(h)
				if memBytes > 0 || cpuPct > 0 {
					procs = append(procs, ProcessInfo{
						PID:      pid,
						Name:     name,
						MemBytes: memBytes,
						CPUPct:   cpuPct,
					})
				}
			}
		}
		entry.Size = uint32(unsafe.Sizeof(entry))
		if ok, _, _ := procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&entry))); ok == 0 {
			break
		}
	}

	cpuMu.Lock()
	prevProcTimes = nextTimes
	cpuMu.Unlock()

	sort.Slice(procs, func(i, j int) bool { return procs[i].MemBytes > procs[j].MemBytes })
	if len(procs) > 16 {
		procs = procs[:16]
	}
	return procs
}
