//go:build windows

package sysops

import (
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi                = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
	procGetExtendedUdpTable = iphlpapi.NewProc("GetExtendedUdpTable")

	advapi32            = windows.NewLazySystemDLL("advapi32.dll")
	procOpenSCManagerW  = advapi32.NewProc("OpenSCManagerW")
	procOpenServiceW    = advapi32.NewProc("OpenServiceW")
	procQueryServiceSt  = advapi32.NewProc("QueryServiceStatus")
	procCloseServiceHnd = advapi32.NewProc("CloseServiceHandle")
)

const (
	afINET              = 2
	tcpTableOwnerPIDAll = 5
	udpTableOwnerPID    = 1
	mibTCPStateListen   = 2
)

type mibTCPRowOwnerPID struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
	OwningPID  uint32
}

type mibUDPRowOwnerPID struct {
	LocalAddr uint32
	LocalPort uint32
	OwningPID uint32
}

func netIPv4(raw uint32) string {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], raw)
	return net.IPv4(b[0], b[1], b[2], b[3]).String()
}

func netPort(raw uint32) uint16 {
	return uint16((raw&0xFF)<<8 | (raw>>8)&0xFF)
}

// ListListeningPorts enumerates active IPv4 TCP/UDP listening ports without spawning subprocesses.
func ListListeningPorts() ([]ListeningPort, error) {
	var out []ListeningPort

	// TCP listeners
	var size uint32
	_, _, _ = procGetExtendedTcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, afINET, tcpTableOwnerPIDAll, 0)
	if size > 0 {
		buf := make([]byte, size)
		r1, _, _ := procGetExtendedTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 1, afINET, tcpTableOwnerPIDAll, 0)
		if r1 == 0 && len(buf) >= 4 {
			count := int(binary.LittleEndian.Uint32(buf[0:4]))
			rowSize := int(unsafe.Sizeof(mibTCPRowOwnerPID{}))
			for i := 0; i < count && 4+(i+1)*rowSize <= len(buf); i++ {
				row := *(*mibTCPRowOwnerPID)(unsafe.Pointer(&buf[4+i*rowSize]))
				if row.State != mibTCPStateListen {
					continue
				}
				out = append(out, ListeningPort{
					Proto: "TCP",
					Addr:  fmt.Sprintf("%s:%d", netIPv4(row.LocalAddr), netPort(row.LocalPort)),
					Port:  netPort(row.LocalPort),
					PID:   row.OwningPID,
				})
			}
		}
	}

	// UDP listeners
	size = 0
	_, _, _ = procGetExtendedUdpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, afINET, udpTableOwnerPID, 0)
	if size > 0 {
		buf := make([]byte, size)
		r1, _, _ := procGetExtendedUdpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 1, afINET, udpTableOwnerPID, 0)
		if r1 == 0 && len(buf) >= 4 {
			count := int(binary.LittleEndian.Uint32(buf[0:4]))
			rowSize := int(unsafe.Sizeof(mibUDPRowOwnerPID{}))
			for i := 0; i < count && 4+(i+1)*rowSize <= len(buf); i++ {
				row := *(*mibUDPRowOwnerPID)(unsafe.Pointer(&buf[4+i*rowSize]))
				out = append(out, ListeningPort{
					Proto: "UDP",
					Addr:  fmt.Sprintf("%s:%d", netIPv4(row.LocalAddr), netPort(row.LocalPort)),
					Port:  netPort(row.LocalPort),
					PID:   row.OwningPID,
				})
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Proto < out[j].Proto
	})
	return out, nil
}

// ListKeyServices reads the status of essential Windows endpoint services (read-only, no admin required).
func ListKeyServices() []ServiceStatus {
	targets := []struct{ name, display string }{
		{"MpsSvc", "系统防火墙"},
		{"WinDefend", "系统安全防护"},
		{"wuauserv", "系统更新服务"},
		{"Dnscache", "DNS 客户端"},
		{"Dhcp", "DHCP 网络分配"},
		{"Spooler", "打印后台服务"},
		{"TermService", "远程桌面服务"},
		{"LanmanWorkstation", "局域网共享"},
	}

	scm, _, _ := procOpenSCManagerW.Call(0, 0, windows.SC_MANAGER_CONNECT)
	if scm == 0 {
		return nil
	}
	defer procCloseServiceHnd.Call(scm)

	out := make([]ServiceStatus, 0, len(targets))
	for _, t := range targets {
		namePtr, err := windows.UTF16PtrFromString(t.name)
		if err != nil {
			continue
		}
		sh, _, _ := procOpenServiceW.Call(scm, uintptr(unsafe.Pointer(namePtr)), windows.SERVICE_QUERY_STATUS)
		if sh == 0 {
			out = append(out, ServiceStatus{Name: t.name, DisplayName: t.display, State: "unknown", Label: "未安装"})
			continue
		}
		// QueryServiceStatus expects the 28-byte Win32 SERVICE_STATUS struct (CurrentState at offset 4).
		var st windows.SERVICE_STATUS
		r1, _, _ := procQueryServiceSt.Call(sh, uintptr(unsafe.Pointer(&st)))
		procCloseServiceHnd.Call(sh)
		if r1 == 0 {
			out = append(out, ServiceStatus{Name: t.name, DisplayName: t.display, State: "unknown", Label: "无法读取"})
			continue
		}
		switch st.CurrentState {
		case windows.SERVICE_RUNNING:
			out = append(out, ServiceStatus{Name: t.name, DisplayName: t.display, State: "running", Label: "运行中"})
		case windows.SERVICE_STOPPED:
			out = append(out, ServiceStatus{Name: t.name, DisplayName: t.display, State: "stopped", Label: "已停止"})
		default:
			out = append(out, ServiceStatus{Name: t.name, DisplayName: t.display, State: "unknown", Label: "过渡中"})
		}
	}
	return out
}
