package sysops

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

// ListeningPort describes a local TCP or UDP listening endpoint.
type ListeningPort struct {
	Proto string `json:"proto"` // "TCP" | "UDP"
	Addr  string `json:"addr"`
	Port  uint16 `json:"port"`
	PID   uint32 `json:"pid"`
}

// ServiceStatus describes a key OS background service.
type ServiceStatus struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	State       string `json:"state"` // "running" | "stopped" | "unknown"
	Label       string `json:"label"`
}

// DiagCheck reports a single DNS or TCP connectivity diagnostic probe.
type DiagCheck struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Target  string `json:"target"`
	OK      bool   `json:"ok"`
	Latency string `json:"latency"`
	Detail  string `json:"detail"`
}

// RunNetworkDiag probes DNS resolution, public reachability, and an optional server URL.
func RunNetworkDiag(ctx context.Context, serverURL string) []DiagCheck {
	var out []DiagCheck

	// 1. DNS resolution check
	dnsCtx, cancelDNS := context.WithTimeout(ctx, 3*time.Second)
	t0 := time.Now()
	addrs, err := net.DefaultResolver.LookupHost(dnsCtx, "auth.lincube.top")
	cancelDNS()
	if err != nil || len(addrs) == 0 {
		msg := "域名解析失败"
		if err != nil {
			msg = err.Error()
		}
		out = append(out, DiagCheck{
			ID: "dns", Title: "域名解析（DNS）", Target: "auth.lincube.top",
			OK: false, Latency: "-", Detail: msg,
		})
	} else {
		out = append(out, DiagCheck{
			ID: "dns", Title: "域名解析（DNS）", Target: "auth.lincube.top",
			OK: true, Latency: fmt.Sprintf("%d ms", time.Since(t0).Milliseconds()),
			Detail: "解析成功：" + addrs[0],
		})
	}

	// 2. Public TCP connectivity probes
	for _, pr := range []struct {
		id, title, addr string
	}{
		{"net-cn", "公网连通性（国内节点）", "223.5.5.5:53"},
		{"net-intl", "公网连通性（备选节点）", "1.1.1.1:53"},
		{"auth", "灵方账号认证服务", "auth.lincube.top:443"},
	} {
		out = append(out, probeTCP(ctx, pr.id, pr.title, pr.addr))
	}

	// 3. Optional configured management/discovery server
	if raw := strings.TrimSpace(serverURL); raw != "" {
		hostPort := raw
		if u, uErr := url.Parse(raw); uErr == nil && u.Host != "" {
			hostPort = u.Host
			if !strings.Contains(hostPort, ":") {
				if u.Scheme == "http" || u.Scheme == "ws" {
					hostPort += ":80"
				} else {
					hostPort += ":443"
				}
			}
		}
		out = append(out, probeTCP(ctx, "server", "集控 / 发现服务", hostPort))
	}
	return out
}

func probeTCP(ctx context.Context, id, title, addr string) DiagCheck {
	d := net.Dialer{Timeout: 3 * time.Second}
	t0 := time.Now()
	conn, err := d.DialContext(ctx, "tcp", addr)
	ms := time.Since(t0).Milliseconds()
	if err != nil {
		return DiagCheck{ID: id, Title: title, Target: addr, OK: false, Latency: "-", Detail: "连接失败：" + err.Error()}
	}
	_ = conn.Close()
	return DiagCheck{ID: id, Title: title, Target: addr, OK: true, Latency: fmt.Sprintf("%d ms", ms), Detail: "TCP 连通正常"}
}
