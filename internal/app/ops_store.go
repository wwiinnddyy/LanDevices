package app

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
	"github.com/wwiinnddyy/LanDevices/internal/sysops"
)

func defaultLogsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "LanDevices", "logs.json")
}

func defaultPoliciesPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "LanDevices", "policies.json")
}

func writeJSONFileAtomic(path string, v any) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadLogs(path string) []LogEntry {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []LogEntry
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	if len(out) > 300 {
		out = out[:300]
	}
	return out
}

func saveLogs(path string, logs []LogEntry) {
	if len(logs) > 300 {
		logs = logs[:300]
	}
	_ = writeJSONFileAtomic(path, logs)
}

func loadPolicyStates(path string) map[string]bool {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m map[string]bool
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	return m
}

func savePolicyStates(path string, policies []Policy) error {
	m := make(map[string]bool, len(policies))
	for _, p := range policies {
		m[p.ID] = p.Enabled
	}
	return writeJSONFileAtomic(path, m)
}

func formatLogsExport(info sysinfo.Info, logs []LogEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "阑山设备 - 本机运维日志导出\n")
	fmt.Fprintf(&b, "导出时间：%s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "主机：%s | 平台：%s | IP：%s\n", info.Hostname, info.PlatformName, info.LocalIP)
	fmt.Fprintf(&b, "--------------------------------------------------\n")
	for _, l := range logs {
		fmt.Fprintf(&b, "[%s] [%s] [%s] %s — %s\n", l.Time, levelLabel(l.Level), l.Category, l.Target, l.Message)
	}
	return b.String()
}

func levelLabel(lv LogLevel) string {
	switch lv {
	case LogOK:
		return "成功"
	case LogWarn:
		return "警告"
	case LogErr:
		return "错误"
	default:
		return "信息"
	}
}

func formatSoftwareCSV(items []sysops.SoftwareItem) ([]byte, error) {
	var b strings.Builder
	// UTF-8 BOM ensures Excel opens Chinese software names without mojibake.
	b.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"软件名称", "版本", "发布者", "安装日期"})
	for _, it := range items {
		_ = w.Write([]string{it.Name, it.Version, it.Publisher, it.InstallDate})
	}
	w.Flush()
	return []byte(b.String()), w.Error()
}

func buildDiagnosticZip(
	info sysinfo.Info,
	fw sysops.FirewallStatus,
	startup []sysops.StartupItem,
	software []sysops.SoftwareItem,
	ports []sysops.ListeningPort,
	services []sysops.ServiceStatus,
	logs []LogEntry,
	policies []Policy,
) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addJSON := func(name string, v any) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	addText := func(name, content string) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write([]byte(content))
		return err
	}

	if err := addJSON("system_info.json", info); err != nil {
		return nil, err
	}
	if err := addJSON("firewall.json", fw); err != nil {
		return nil, err
	}
	if err := addJSON("startup_items.json", startup); err != nil {
		return nil, err
	}
	if err := addJSON("software_inventory.json", software); err != nil {
		return nil, err
	}
	if err := addJSON("listening_ports.json", ports); err != nil {
		return nil, err
	}
	if err := addJSON("services.json", services); err != nil {
		return nil, err
	}
	if err := addJSON("policies.json", policies); err != nil {
		return nil, err
	}
	if err := addText("logs.txt", formatLogsExport(info, logs)); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
