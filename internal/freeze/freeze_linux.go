//go:build linux

package freeze

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type linuxProvider struct {
	ws *WorkspaceStore
}

func newPlatformProvider(baseDir string) Provider {
	return &linuxProvider{ws: NewWorkspaceStore(baseDir)}
}

func readLinuxPrettyName() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"'")
		}
	}
	return "Linux"
}

func rootIsOverlayMounted() bool {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[1] == "/" && strings.Contains(fields[2], "overlay") {
			return true
		}
	}
	return false
}

func overlayRootConfMode() (installed bool, active bool) {
	data, err := os.ReadFile("/etc/overlayroot.conf")
	if err != nil {
		return false, false
	}
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "overlayroot=") {
			val := strings.Trim(strings.TrimPrefix(t, "overlayroot="), "\"'")
			return true, val != "" && val != "disabled"
		}
	}
	return true, false
}

func (p *linuxProvider) Detect() Status {
	pretty := readLinuxPrettyName()
	cfg := p.ws.Config()
	mounted := rootIsOverlayMounted()
	installed, nextOn := overlayRootConfMode()

	if mounted || installed {
		mode := "thawed"
		switch {
		case mounted && nextOn:
			mode = "frozen"
		case mounted && !nextOn:
			mode = "once"
		}
		return Status{
			Backend:          BackendOverlayFS,
			BackendLabel:     "内核叠加层保护",
			Edition:          pretty,
			Active:           mounted,
			NextBootActive:   nextOn,
			Mode:             mode,
			NeedsAdmin:       os.Geteuid() != 0,
			NeedsReboot:      mounted != nextOn,
			ProtectedVolumes: []string{"/"},
			Exclusions:       cfg.Exclusions,
			Detail:           "基于 Linux 内核原生叠加层实现免证书重启还原。",
		}
	}

	mode := cfg.Mode
	if mode == "" {
		mode = "thawed"
	}
	return Status{
		Backend:        BackendWorkspace,
		BackendLabel:   "工作区快照还原",
		Edition:        pretty,
		Active:         mode == "frozen" && cfg.SnapshotCount > 0,
		NextBootActive: mode == "frozen" && cfg.AutoRestore,
		Mode:           mode,
		AutoRestore:    cfg.AutoRestore,
		ProtectedDirs:  cfg.ProtectedDirs,
		Exclusions:     cfg.Exclusions,
		LastSnapshotAt: cfg.LastSnapshot,
		SnapshotCount:  cfg.SnapshotCount,
		SnapshotBytes:  cfg.SnapshotBytes,
		Detail:         "当前未启用整盘叠加层，已提供免证书「工作区快照还原」；也可导出脚本一键开启内核级整盘保护。",
	}
}

func (p *linuxProvider) SetMode(mode string, exclusions []string) (Status, error) {
	st := p.Detect()
	if st.Backend == BackendOverlayFS {
		if os.Geteuid() != 0 {
			return st, errors.New("修改根分区叠加层保护需要管理员（root）权限")
		}
		val := `"disabled"`
		if mode == "frozen" {
			val = `"tmpfs:swap=1,recurse=0"`
		}
		content := fmt.Sprintf("# Managed by LanDevices\noverlayroot=%s\n", val)
		if err := os.WriteFile("/etc/overlayroot.conf", []byte(content), 0o644); err != nil {
			return st, err
		}
		_ = p.ws.SetExclusions(exclusions)
		_ = p.ws.SetMode(mode, false)
		return p.Detect(), nil
	}

	autoRestore := mode == "frozen" || mode == "once"
	if mode == "thawed" {
		autoRestore = false
	}
	if err := p.ws.SetExclusions(exclusions); err != nil {
		return st, err
	}
	if err := p.ws.SetMode(mode, autoRestore); err != nil {
		return st, err
	}
	return p.Detect(), nil
}

func (p *linuxProvider) SetProtectedDirs(dirs []string) error {
	return p.ws.SetProtectedDirs(dirs)
}

func (p *linuxProvider) SetExclusions(exclusions []string) error {
	return p.ws.SetExclusions(exclusions)
}

func (p *linuxProvider) CreateSnapshot() (SnapshotInfo, error) {
	return p.ws.CreateSnapshot()
}

func (p *linuxProvider) RestoreSnapshot() (RestoreResult, error) {
	return p.ws.RestoreSnapshot()
}

func (p *linuxProvider) SuggestedWorkspaceDirs() []struct{ Label, Path string } {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return []struct{ Label, Path string }{
		{"桌面", filepath.Join(home, "Desktop")},
		{"下载", filepath.Join(home, "Downloads")},
		{"文档", filepath.Join(home, "Documents")},
	}
}

func (p *linuxProvider) ExportSetupScript(exclusions []string) (string, string) {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\n")
	b.WriteString("# 阑山设备 - Linux 内核原生整盘还原配置脚本（免证书 OverlayFS / overlayroot）\n")
	b.WriteString("set -euo pipefail\n\n")
	b.WriteString("sudo apt-get update && sudo apt-get install -y overlayroot\n")
	b.WriteString("echo 'overlayroot=\"tmpfs:swap=1,recurse=0\"' | sudo tee /etc/overlayroot.conf\n")
	for _, ex := range uniqueCleanPaths(exclusions) {
		fmt.Fprintf(&b, "# 排除目录建议单独挂载到持久化分区：%s\n", ex)
	}
	b.WriteString("echo '配置完成，重启后根分区将进入只读冻结保护；维护时请使用 overlayroot-chroot 写入 overlayroot=\"disabled\"。'\n")
	return "landevices-overlayroot-setup.sh", b.String()
}
