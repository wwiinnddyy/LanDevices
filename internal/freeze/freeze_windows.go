//go:build windows

package freeze

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type windowsProvider struct {
	ws *WorkspaceStore
}

func newPlatformProvider(baseDir string) Provider {
	return &windowsProvider{ws: NewWorkspaceStore(baseDir)}
}

func readWinEdition() (editionID, productName string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "", "Windows"
	}
	defer k.Close()
	editionID, _, _ = k.GetStringValue("EditionID")
	productName, _, _ = k.GetStringValue("ProductName")
	if productName == "" {
		productName = "Windows"
	}
	// Windows 11 reports "Windows 10 ..." in ProductName unless CurrentBuild >= 22000.
	if buildStr, _, bErr := k.GetStringValue("CurrentBuild"); bErr == nil {
		if build, err := strconv.Atoi(strings.TrimSpace(buildStr)); err == nil && build >= 22000 {
			productName = strings.Replace(productName, "Windows 10", "Windows 11", 1)
		}
	}
	return strings.TrimSpace(editionID), strings.TrimSpace(productName)
}

func isUWFSupportedEdition(editionID string) bool {
	switch strings.ToLower(strings.TrimSpace(editionID)) {
	case "enterprise", "enterprises", "enterprisesn", "enterpriseg",
		"education", "educationn", "iotenterprise", "iotenterprises", "cloudedition":
		return true
	default:
		return false
	}
}

func uwfMgrPath() (string, bool) {
	sysRoot := os.Getenv("SystemRoot")
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	p := filepath.Join(sysRoot, "System32", "uwfmgr.exe")
	if _, err := os.Stat(p); err == nil {
		return p, true
	}
	if found, err := exec.LookPath("uwfmgr.exe"); err == nil {
		return found, true
	}
	return "", false
}

func isElevated() bool {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer token.Close()
	return token.IsElevated()
}

func (p *windowsProvider) Detect() Status {
	edID, prod := readWinEdition()
	uwfOK := isUWFSupportedEdition(edID)
	uwfBin, uwfInstalled := uwfMgrPath()
	cfg := p.ws.Config()

	if uwfOK && uwfInstalled {
		st := Status{
			Backend:          BackendUWF,
			BackendLabel:     "系统原生写入保护",
			Edition:          prod,
			UWFSupported:     true,
			UWFInstalled:     true,
			NeedsAdmin:       !isElevated(),
			Mode:             "thawed",
			ProtectedVolumes: []string{`C:\`},
			Exclusions:       cfg.Exclusions,
			Detail:           "当前系统支持免证书原生整盘保护，重启后自动丢弃改动。",
		}
		if out, err := exec.Command(uwfBin, "get-config").CombinedOutput(); err == nil {
			parseUWFConfig(string(out), &st)
		} else {
			st.Detail = "已检测到系统写入保护组件，读取实时状态需以管理员身份运行。"
		}
		return st
	}

	detail := "当前系统版本不支持内置整盘写入保护；已启用免证书「工作区快照还原」，也可导出差分磁盘引导脚本用于机房整盘部署。"
	if uwfOK && !uwfInstalled {
		detail = "当前系统支持原生写入保护，但尚未启用「统一写入筛选器」可选功能；可先使用「工作区快照还原」或导出配置脚本一键开启。"
	}
	mode := cfg.Mode
	if mode == "" {
		mode = "thawed"
	}
	return Status{
		Backend:        BackendWorkspace,
		BackendLabel:   "工作区快照还原",
		Edition:        prod,
		UWFSupported:   uwfOK,
		UWFInstalled:   uwfInstalled,
		Active:         mode == "frozen" && cfg.SnapshotCount > 0,
		NextBootActive: mode == "frozen" && cfg.AutoRestore,
		Mode:           mode,
		AutoRestore:    cfg.AutoRestore,
		ProtectedDirs:  cfg.ProtectedDirs,
		Exclusions:     cfg.Exclusions,
		LastSnapshotAt: cfg.LastSnapshot,
		SnapshotCount:  cfg.SnapshotCount,
		SnapshotBytes:  cfg.SnapshotBytes,
		Detail:         detail,
	}
}

func parseUWFConfig(raw string, st *Status) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	section := ""
	var vols []string
	var excls []string
	for _, line := range lines {
		t := strings.TrimSpace(line)
		low := strings.ToLower(t)
		switch {
		case strings.Contains(low, "current session"):
			section = "cur"
		case strings.Contains(low, "next session"):
			section = "next"
		case strings.Contains(low, "file exclusions"):
			section = "excl"
		case strings.Contains(low, "volume settings"):
			section = "vol"
		}
		if strings.Contains(low, "filter state:") {
			on := strings.Contains(low, "on")
			if section == "cur" {
				st.Active = on
			} else if section == "next" {
				st.NextBootActive = on
			}
		}
		if section == "vol" && len(t) >= 2 && t[1] == ':' && ((t[0] >= 'A' && t[0] <= 'Z') || (t[0] >= 'a' && t[0] <= 'z')) {
			vols = append(vols, strings.ToUpper(t[:2])+`\`)
		}
		if section == "excl" && strings.Contains(t, `:\`) {
			excls = append(excls, t)
		}
		if strings.Contains(low, "maximum size") || strings.Contains(low, "max size") {
			if n := firstInt64(t); n > 0 {
				st.OverlayMaxMB = n
			}
		}
		if strings.Contains(low, "consumption") || strings.Contains(low, "used") {
			if n := firstInt64(t); n >= 0 && strings.Contains(low, "mb") {
				st.OverlayUsedMB = n
			}
		}
	}
	if len(vols) > 0 {
		st.ProtectedVolumes = uniqueCleanPaths(vols)
	}
	if len(excls) > 0 {
		st.Exclusions = uniqueCleanPaths(excls)
	}
	switch {
	case st.Active && st.NextBootActive:
		st.Mode = "frozen"
	case st.Active && !st.NextBootActive:
		st.Mode = "once"
		st.NeedsReboot = true
	default:
		st.Mode = "thawed"
		if st.NextBootActive {
			st.NeedsReboot = true
		}
	}
}

func firstInt64(s string) int64 {
	var cur strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			break
		}
	}
	if cur.Len() == 0 {
		return -1
	}
	n, err := strconv.ParseInt(cur.String(), 10, 64)
	if err != nil {
		return -1
	}
	return n
}

func (p *windowsProvider) SetMode(mode string, exclusions []string) (Status, error) {
	st := p.Detect()
	if st.Backend == BackendUWF {
		uwfBin, ok := uwfMgrPath()
		if !ok {
			return st, errors.New("未找到系统写入保护组件")
		}
		if !isElevated() {
			return st, errors.New("修改系统级保护状态需要以管理员权限运行阑山设备")
		}
		switch mode {
		case "frozen":
			if err := runUWF(uwfBin, "filter", "enable"); err != nil {
				return st, err
			}
			_ = runUWF(uwfBin, "volume", "protect", "C:")
			for _, ex := range uniqueCleanPaths(exclusions) {
				_ = runUWF(uwfBin, "file", "add-exclusion", ex)
			}
		case "thawed", "once":
			if err := runUWF(uwfBin, "filter", "disable"); err != nil {
				return st, err
			}
		default:
			return st, fmt.Errorf("不支持的模式：%s", mode)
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

func runUWF(bin string, args ...string) error {
	var buf bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(buf.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("系统保护操作失败：%s", msg)
	}
	return nil
}

func (p *windowsProvider) SetProtectedDirs(dirs []string) error {
	return p.ws.SetProtectedDirs(dirs)
}

func (p *windowsProvider) SetExclusions(exclusions []string) error {
	return p.ws.SetExclusions(exclusions)
}

func (p *windowsProvider) CreateSnapshot() (SnapshotInfo, error) {
	return p.ws.CreateSnapshot()
}

func (p *windowsProvider) RestoreSnapshot() (RestoreResult, error) {
	return p.ws.RestoreSnapshot()
}

func (p *windowsProvider) SuggestedWorkspaceDirs() []struct{ Label, Path string } {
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

func (p *windowsProvider) ExportSetupScript(exclusions []string) (string, string) {
	st := p.Detect()
	if st.UWFSupported {
		var b strings.Builder
		b.WriteString("# 阑山设备 - Windows 教育版/企业版 原生整盘写入保护配置脚本（免证书）\r\n")
		b.WriteString("# 请以管理员身份在 PowerShell 中运行\r\n\r\n")
		b.WriteString("Enable-WindowsOptionalFeature -Online -FeatureName Client-UnifiedWriteFilter -All -NoRestart\r\n")
		b.WriteString("Write-Host '启用功能后请先重启一次，然后继续执行下列命令：'\r\n")
		b.WriteString("# uwfmgr.exe volume protect C:\r\n")
		b.WriteString("# uwfmgr.exe overlay set-size 4096\r\n")
		for _, ex := range uniqueCleanPaths(exclusions) {
			fmt.Fprintf(&b, "# uwfmgr.exe file add-exclusion \"%s\"\r\n", ex)
		}
		b.WriteString("# uwfmgr.exe filter enable\r\n")
		return "LanDevices-UWF-Setup.ps1", b.String()
	}

	var b strings.Builder
	b.WriteString("# 阑山设备 - Windows 家庭版/专业版 免证书整盘还原方案（原生启动差分 VHDX 向导脚本）\r\n")
	b.WriteString("# 无需购买 EV 证书、无需开启测试模式、无需关闭 Secure Boot。\r\n")
	b.WriteString("# 注意：父磁盘与差分磁盘必须位于同一本地 NTFS 分区同一目录；适合新装机或机房批量部署。\r\n\r\n")
	b.WriteString("$BaseDir = 'C:\\LanDevicesVHD'\r\n")
	b.WriteString("$ParentVHD = Join-Path $BaseDir 'BaseOS.vhdx'\r\n")
	b.WriteString("$ChildVHD  = Join-Path $BaseDir 'DiffOS.vhdx'\r\n\r\n")
	b.WriteString("New-Item -ItemType Directory -Force -Path $BaseDir | Out-Null\r\n")
	b.WriteString("# 1) 将干净系统镜像（BaseOS.vhdx）放入 $ParentVHD 后执行：\r\n")
	b.WriteString("# New-VHD -Path $ChildVHD -ParentPath $ParentVHD -Differencing\r\n")
	b.WriteString("# Mount-VHD -Path $ChildVHD\r\n")
	b.WriteString("# bcdboot V:\\Windows /d /s C:   # 将 V: 替换为实际挂载盘符\r\n")
	b.WriteString("# Dismount-VHD -Path $ChildVHD\r\n\r\n")
	b.WriteString("# 2) 还原方法（在 WinPE 或备用维护启动项中运行）：\r\n")
	b.WriteString("# Remove-Item -Force $ChildVHD\r\n")
	b.WriteString("# New-VHD -Path $ChildVHD -ParentPath $ParentVHD -Differencing\r\n")
	return "LanDevices-VHDX-Freeze-Guide.ps1", b.String()
}
