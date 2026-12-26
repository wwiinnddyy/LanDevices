package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// RemoteHistoryEntry remembers a previously connected direct remote device.
type RemoteHistoryEntry struct {
	Addr        string `json:"addr"`
	Fingerprint string `json:"fingerprint,omitempty"`
	HostName    string `json:"host_name,omitempty"`
	LastAt      string `json:"last_at"`
}

func defaultRemoteHistoryPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "LanDevices", "remote_history.json")
}

func loadRemoteHistory(path string) []RemoteHistoryEntry {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []RemoteHistoryEntry
	if err := json.Unmarshal(data, &out); err != nil {
		return nil
	}
	return out
}

func saveRemoteHistory(path string, items []RemoteHistoryEntry) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// openLocalPath opens an existing file's parent folder (or the directory itself)
// via the OS file manager without invoking a shell.
func openLocalPath(rawPath string) error {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return errors.New("未找到可打开的目录")
	}
	// If the cleaner passes a semicolon/comma summary, take the first existing segment.
	for _, sep := range []string{"；", ";", "、", ","} {
		if strings.Contains(p, sep) {
			p = strings.TrimSpace(strings.Split(p, sep)[0])
		}
	}
	st, err := os.Stat(p)
	if err != nil {
		parent := filepath.Dir(p)
		if ps, pErr := os.Stat(parent); pErr == nil && ps.IsDir() {
			p = parent
		} else {
			return errors.New("目录暂不存在或无法访问")
		}
	} else if !st.IsDir() {
		p = filepath.Dir(p)
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", p)
	case "darwin":
		cmd = exec.Command("open", p)
	default:
		cmd = exec.Command("xdg-open", p)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法打开目录：%w", err)
	}
	return nil
}

func formatRateBps(bps float64) string {
	if bps < 0 {
		bps = 0
	}
	if bps < 1024 {
		return fmt.Sprintf("%.0f B/s", bps)
	}
	if bps < 1024*1024 {
		return fmt.Sprintf("%.1f KB/s", bps/1024)
	}
	if bps < 1024*1024*1024 {
		return fmt.Sprintf("%.2f MB/s", bps/(1024*1024))
	}
	return fmt.Sprintf("%.2f GB/s", bps/(1024*1024*1024))
}
