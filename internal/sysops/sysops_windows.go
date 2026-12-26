//go:build windows

package sysops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	winRunKey         = `Software\Microsoft\Windows\CurrentVersion\Run`
	winDisabledRunKey = `Software\LanDevices\DisabledRun`
	winAutostartName  = "LanDevices"
)

type platformProvider struct{}

func (platformProvider) AutostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, winRunKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(winAutostartName)
	return err == nil && strings.TrimSpace(val) != ""
}

func (platformProvider) SetAutostart(enabled bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, winRunKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("无法写入启动项注册表：%w", err)
	}
	defer k.Close()
	if !enabled {
		err := k.DeleteValue(winAutostartName)
		if err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("取消开机自启失败：%w", err)
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败：%w", err)
	}
	if abs, aErr := filepath.Abs(exe); aErr == nil {
		exe = abs
	}
	if err := k.SetStringValue(winAutostartName, `"`+exe+`"`); err != nil {
		return fmt.Errorf("设置开机自启失败：%w", err)
	}
	return nil
}

func (platformProvider) CheckFirewall() FirewallStatus {
	profiles := []struct {
		label string
		path  string
	}{
		{"域", `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\DomainProfile`},
		{"专用", `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\StandardProfile`},
		{"公用", `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\PublicProfile`},
	}
	var checked int
	var disabled []string
	var enabled []string
	for _, pr := range profiles {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, pr.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		val, _, vErr := k.GetIntegerValue("EnableFirewall")
		k.Close()
		if vErr != nil {
			continue
		}
		checked++
		if val == 0 {
			disabled = append(disabled, pr.label)
		} else {
			enabled = append(enabled, pr.label)
		}
	}
	if checked == 0 {
		return FirewallStatus{Available: false, Summary: "无法读取系统防火墙状态"}
	}
	if len(disabled) > 0 {
		return FirewallStatus{
			Available: true,
			Enabled:   false,
			Summary:   "防火墙未全部开启（已关闭：" + strings.Join(disabled, "、") + "）",
		}
	}
	return FirewallStatus{
		Available: true,
		Enabled:   true,
		Summary:   "系统防火墙已开启（" + strings.Join(enabled, "、") + "）",
	}
}

func (platformProvider) ListStartupItems() ([]StartupItem, error) {
	var out []StartupItem
	readRunKey := func(root registry.Key, subPath, scope, loc string, enabled, writable bool) {
		k, err := registry.OpenKey(root, subPath, registry.QUERY_VALUE)
		if err != nil {
			return
		}
		defer k.Close()
		names, err := k.ReadValueNames(-1)
		if err != nil {
			return
		}
		for _, n := range names {
			cmd, _, gErr := k.GetStringValue(n)
			if gErr != nil || strings.TrimSpace(cmd) == "" {
				continue
			}
			out = append(out, StartupItem{
				ID:       scope + ":" + loc + ":" + n,
				Name:     n,
				Command:  cmd,
				Scope:    scope,
				Location: loc,
				Enabled:  enabled,
				Writable: writable,
			})
		}
	}

	readRunKey(registry.CURRENT_USER, winRunKey, "user", "当前用户", true, true)
	readRunKey(registry.CURRENT_USER, winDisabledRunKey, "user", "当前用户", false, true)
	readRunKey(registry.LOCAL_MACHINE, winRunKey, "system", "系统全局", true, false)

	sort.Slice(out, func(i, j int) bool {
		if out[i].Writable != out[j].Writable {
			return out[i].Writable
		}
		if out[i].Enabled != out[j].Enabled {
			return out[i].Enabled
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (platformProvider) SetStartupEnabled(item StartupItem, enabled bool) error {
	if !item.Writable || item.Scope != "user" {
		return errors.New("系统全局启动项需管理员权限修改")
	}
	srcPath, dstPath := winRunKey, winDisabledRunKey
	if enabled {
		srcPath, dstPath = winDisabledRunKey, winRunKey
	}
	src, err := registry.OpenKey(registry.CURRENT_USER, srcPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开启动项失败：%w", err)
	}
	defer src.Close()
	cmd, _, err := src.GetStringValue(item.Name)
	if err != nil {
		return fmt.Errorf("未找到启动项：%s", item.Name)
	}
	dst, _, err := registry.CreateKey(registry.CURRENT_USER, dstPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("写入启动项状态失败：%w", err)
	}
	defer dst.Close()
	if err := dst.SetStringValue(item.Name, cmd); err != nil {
		return fmt.Errorf("保存启动项状态失败：%w", err)
	}
	if err := src.DeleteValue(item.Name); err != nil {
		return fmt.Errorf("更新原启动项失败：%w", err)
	}
	return nil
}

func (platformProvider) ListSoftware() ([]SoftwareItem, error) {
	seen := map[string]struct{}{}
	var out []SoftwareItem

	sources := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	}

	for _, src := range sources {
		k, err := registry.OpenKey(src.root, src.path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		subs, err := k.ReadSubKeyNames(-1)
		k.Close()
		if err != nil {
			continue
		}
		for _, sub := range subs {
			sk, err := registry.OpenKey(src.root, src.path+`\`+sub, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			sysComp, _, scErr := sk.GetIntegerValue("SystemComponent")
			if scErr == nil && sysComp == 1 {
				sk.Close()
				continue
			}
			name, _, nErr := sk.GetStringValue("DisplayName")
			ver, _, _ := sk.GetStringValue("DisplayVersion")
			pub, _, _ := sk.GetStringValue("Publisher")
			dt, _, _ := sk.GetStringValue("InstallDate")
			sk.Close()
			name = strings.TrimSpace(name)
			if nErr != nil || name == "" {
				continue
			}
			dedupeKey := strings.ToLower(name) + "|" + strings.ToLower(strings.TrimSpace(ver))
			if _, ok := seen[dedupeKey]; ok {
				continue
			}
			seen[dedupeKey] = struct{}{}
			out = append(out, SoftwareItem{
				Name:        name,
				Version:     strings.TrimSpace(ver),
				Publisher:   strings.TrimSpace(pub),
				InstallDate: formatWinDate(strings.TrimSpace(dt)),
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func formatWinDate(s string) string {
	if len(s) == 8 {
		return s[:4] + "-" + s[4:6] + "-" + s[6:8]
	}
	return s
}

func (platformProvider) KillProcess(pid int, name string) error {
	if IsProtectedProcess(pid, name) {
		return errors.New("已保护关键系统进程或客户端自身，不允许结束")
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("无法结束进程（可能权限不足或已退出）：%w", err)
	}
	defer windows.CloseHandle(h)
	if err := windows.TerminateProcess(h, 1); err != nil {
		return fmt.Errorf("结束进程失败：%w", err)
	}
	return nil
}
