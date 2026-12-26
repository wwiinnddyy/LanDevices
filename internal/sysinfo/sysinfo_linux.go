//go:build linux

package sysinfo

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	cpuMu          sync.Mutex
	prevIdle       uint64
	prevTotal      uint64
	hasPrevCPU     bool
	prevSampleTime time.Time
	prevNetIn      uint64
	prevNetOut     uint64
	hasPrevNet     bool
	prevDiskRead   uint64
	prevDiskWrite  uint64
	hasPrevDisk    bool
	prevProcJiff   = map[uint32]uint64{}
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

	now := time.Now()
	cpuMu.Lock()
	elapsed := now.Sub(prevSampleTime).Seconds()
	prevSampleTime = now
	cpuMu.Unlock()

	var dTotalCPU uint64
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
					dTotalCPU = dTotal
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

	fillLinuxNetRates(info, elapsed)
	fillLinuxDiskRates(info, elapsed)
	info.TopProcesses = collectLinuxTopProcesses(dTotalCPU)
}

func fillLinuxNetRates(info *Info, elapsed float64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return
	}
	defer f.Close()
	var rxSum, txSum uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		iface, rest, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(iface) == "lo" {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) >= 9 {
			rx, _ := strconv.ParseUint(fields[0], 10, 64)
			tx, _ := strconv.ParseUint(fields[8], 10, 64)
			rxSum += rx
			txSum += tx
		}
	}
	cpuMu.Lock()
	if hasPrevNet && elapsed > 0.1 {
		if rxSum >= prevNetIn {
			info.NetDownBps = float64(rxSum-prevNetIn) / elapsed
		}
		if txSum >= prevNetOut {
			info.NetUpBps = float64(txSum-prevNetOut) / elapsed
		}
	}
	prevNetIn, prevNetOut = rxSum, txSum
	hasPrevNet = true
	cpuMu.Unlock()
}

func fillLinuxDiskRates(info *Info, elapsed float64) {
	f, err := os.Open("/proc/diskstats")
	if err != nil {
		return
	}
	defer f.Close()
	var readSec, writeSec uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 10 {
			continue
		}
		name := fields[2]
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") {
			continue
		}
		// Match whole block devices (sda, nvme0n1, vda) rather than partitions.
		if strings.HasPrefix(name, "nvme") && strings.Contains(name, "p") {
			continue
		}
		if !strings.HasPrefix(name, "nvme") && len(name) > 0 && name[len(name)-1] >= '0' && name[len(name)-1] <= '9' {
			continue
		}
		r, _ := strconv.ParseUint(fields[5], 10, 64)
		w, _ := strconv.ParseUint(fields[9], 10, 64)
		readSec += r
		writeSec += w
	}
	readBytes, writeBytes := readSec*512, writeSec*512
	info.DiskIOAvailable = true
	cpuMu.Lock()
	if hasPrevDisk && elapsed > 0.1 {
		if readBytes >= prevDiskRead {
			info.DiskReadBps = float64(readBytes-prevDiskRead) / elapsed
		}
		if writeBytes >= prevDiskWrite {
			info.DiskWriteBps = float64(writeBytes-prevDiskWrite) / elapsed
		}
	}
	prevDiskRead, prevDiskWrite = readBytes, writeBytes
	hasPrevDisk = true
	cpuMu.Unlock()
}

func collectLinuxTopProcesses(dTotalCPU uint64) []ProcessInfo {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	nextJiff := make(map[uint32]uint64, 128)
	cpuMu.Lock()
	oldJiff := prevProcJiff
	cpuMu.Unlock()

	var procs []ProcessInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid64, err := strconv.ParseUint(e.Name(), 10, 32)
		if err != nil || pid64 == 0 {
			continue
		}
		pid := uint32(pid64)
		dir := filepath.Join("/proc", e.Name())
		commBytes, err := os.ReadFile(filepath.Join(dir, "comm"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(commBytes))
		var memBytes uint64
		if stBytes, err := os.ReadFile(filepath.Join(dir, "status")); err == nil {
			for _, line := range strings.Split(string(stBytes), "\n") {
				if strings.HasPrefix(line, "VmRSS:") {
					f := strings.Fields(line)
					if len(f) >= 2 {
						kb, _ := strconv.ParseUint(f[1], 10, 64)
						memBytes = kb * 1024
					}
					break
				}
			}
		}
		var cpuPct float64
		if statBytes, err := os.ReadFile(filepath.Join(dir, "stat")); err == nil {
			if closeIdx := strings.LastIndexByte(string(statBytes), ')'); closeIdx > 0 && closeIdx+2 < len(statBytes) {
				f := strings.Fields(string(statBytes[closeIdx+2:]))
				if len(f) > 12 {
					ut, _ := strconv.ParseUint(f[11], 10, 64)
					st, _ := strconv.ParseUint(f[12], 10, 64)
					tot := ut + st
					nextJiff[pid] = tot
					if prev, ok := oldJiff[pid]; ok && dTotalCPU > 0 && tot >= prev {
						cpuPct = float64(tot-prev) / float64(dTotalCPU) * 100
					}
				}
			}
		}
		if memBytes > 0 || cpuPct > 0 {
			procs = append(procs, ProcessInfo{PID: pid, Name: name, MemBytes: memBytes, CPUPct: cpuPct})
		}
	}
	cpuMu.Lock()
	prevProcJiff = nextJiff
	cpuMu.Unlock()

	sort.Slice(procs, func(i, j int) bool { return procs[i].MemBytes > procs[j].MemBytes })
	if len(procs) > 16 {
		procs = procs[:16]
	}
	return procs
}
