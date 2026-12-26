//go:build linux

package sysops

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
)

func parseProcNetFile(path, proto, wantState string) []ListeningPort {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []ListeningPort
	sc := bufio.NewScanner(f)
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 {
			continue
		}
		if wantState != "" && fields[3] != wantState {
			continue
		}
		ipHex, portHex, ok := strings.Cut(fields[1], ":")
		if !ok {
			continue
		}
		port, err := strconv.ParseUint(portHex, 16, 16)
		if err != nil {
			continue
		}
		ip := "0.0.0.0"
		if b, err := hex.DecodeString(ipHex); err == nil && len(b) == 4 {
			ip = net.IPv4(b[3], b[2], b[1], b[0]).String()
		}
		out = append(out, ListeningPort{
			Proto: proto,
			Addr:  fmt.Sprintf("%s:%d", ip, port),
			Port:  uint16(port),
		})
	}
	return out
}

func ListListeningPorts() ([]ListeningPort, error) {
	var out []ListeningPort
	out = append(out, parseProcNetFile("/proc/net/tcp", "TCP", "0A")...)
	out = append(out, parseProcNetFile("/proc/net/udp", "UDP", "")...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Proto < out[j].Proto
	})
	return out, nil
}

func ListKeyServices() []ServiceStatus {
	var out []ServiceStatus
	for _, s := range []struct{ file, name, display string }{
		{"/run/systemd/system", "systemd", "系统初始化服务"},
		{"/run/sshd.pid", "sshd", "远程登录服务"},
		{"/run/docker.pid", "dockerd", "容器引擎"},
	} {
		if _, err := os.Stat(s.file); err == nil {
			out = append(out, ServiceStatus{Name: s.name, DisplayName: s.display, State: "running", Label: "运行中"})
		} else {
			out = append(out, ServiceStatus{Name: s.name, DisplayName: s.display, State: "unknown", Label: "未检测到"})
		}
	}
	return out
}
