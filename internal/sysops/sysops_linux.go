//go:build linux

package sysops

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

type platformProvider struct{}

func autostartDesktopPath() string {
	cfg, err := os.UserConfigDir()
	if err != nil || cfg == "" {
		return ""
	}
	return filepath.Join(cfg, "autostart", "landevices.desktop")
}

func (platformProvider) AutostartEnabled() bool {
	p := autostartDesktopPath()
	if p == "" {
		return false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	return !strings.Contains(string(data), "Hidden=true")
}

func (platformProvider) SetAutostart(enabled bool) error {
	p := autostartDesktopPath()
	if p == "" {
		return errors.New("无法定位用户配置目录")
	}
	if !enabled {
		err := os.Remove(p)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=阑山设备\nExec=%q\nX-GNOME-Autostart-enabled=true\n", exe)
	return os.WriteFile(p, []byte(content), 0o644)
}

func (platformProvider) CheckFirewall() FirewallStatus {
	if data, err := os.ReadFile("/etc/ufw/ufw.conf"); err == nil {
		if strings.Contains(string(data), "ENABLED=yes") {
			return FirewallStatus{Available: true, Enabled: true, Summary: "系统防火墙（UFW）已开启"}
		}
		if strings.Contains(string(data), "ENABLED=no") {
			return FirewallStatus{Available: true, Enabled: false, Summary: "系统防火墙（UFW）未开启"}
		}
	}
	return FirewallStatus{Available: false, Summary: "暂未检测到可读的本机防火墙配置"}
}

func (platformProvider) ListStartupItems() ([]StartupItem, error) {
	cfg, err := os.UserConfigDir()
	if err != nil || cfg == "" {
		return nil, nil
	}
	dir := filepath.Join(cfg, "autostart")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []StartupItem
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".desktop") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		name, cmd := e.Name(), ""
		enabled := true
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(line, "Name="):
				name = strings.TrimPrefix(line, "Name=")
			case strings.HasPrefix(line, "Exec="):
				cmd = strings.TrimPrefix(line, "Exec=")
			case line == "Hidden=true":
				enabled = false
			}
		}
		out = append(out, StartupItem{
			ID:       full,
			Name:     name,
			Command:  cmd,
			Scope:    "user",
			Location: "当前用户",
			Enabled:  enabled,
			Writable: true,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (platformProvider) SetStartupEnabled(item StartupItem, enabled bool) error {
	if !item.Writable {
		return errors.New("当前启动项不支持修改")
	}
	data, err := os.ReadFile(item.ID)
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	var next []string
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "Hidden=") {
			continue
		}
		next = append(next, l)
	}
	if !enabled {
		next = append(next, "Hidden=true")
	}
	return os.WriteFile(item.ID, []byte(strings.Join(next, "\n")), 0o644)
}

func (platformProvider) ListSoftware() ([]SoftwareItem, error) {
	f, err := os.Open("/var/lib/dpkg/status")
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	var out []SoftwareItem
	var cur SoftwareItem
	installed := false
	sc := bufio.NewScanner(f)
	flush := func() {
		if installed && cur.Name != "" {
			out = append(out, cur)
		}
		cur = SoftwareItem{}
		installed = false
	}
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(line, "Package: "):
			cur.Name = strings.TrimSpace(strings.TrimPrefix(line, "Package: "))
		case strings.HasPrefix(line, "Version: "):
			cur.Version = strings.TrimSpace(strings.TrimPrefix(line, "Version: "))
		case strings.HasPrefix(line, "Maintainer: "):
			cur.Publisher = strings.TrimSpace(strings.TrimPrefix(line, "Maintainer: "))
		case strings.HasPrefix(line, "Status: ") && strings.Contains(line, "installed"):
			installed = true
		}
	}
	flush()
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (platformProvider) KillProcess(pid int, name string) error {
	if IsProtectedProcess(pid, name) {
		return errors.New("已保护关键系统进程或客户端自身，不允许结束")
	}
	return syscall.Kill(pid, syscall.SIGTERM)
}
