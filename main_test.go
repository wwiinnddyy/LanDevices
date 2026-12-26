package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/app"
	"github.com/wwiinnddyy/LanDevices/internal/auth"
	"github.com/wwiinnddyy/LanDevices/internal/av"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
	"github.com/wwiinnddyy/LanDevices/internal/freeze"
	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
	"github.com/wwiinnddyy/LanDevices/internal/sysops"
	"github.com/wwiinnddyy/LanDevices/internal/usb"
)

type fakeSysOps struct {
	autostart bool
	startup   []sysops.StartupItem
	software  []sysops.SoftwareItem
	killedPID int
}

func (f *fakeSysOps) AutostartEnabled() bool    { return f.autostart }
func (f *fakeSysOps) SetAutostart(on bool) error { f.autostart = on; return nil }
func (f *fakeSysOps) CheckFirewall() sysops.FirewallStatus {
	return sysops.FirewallStatus{Available: true, Enabled: true, Summary: "系统防火墙已开启（域、专用、公用）"}
}
func (f *fakeSysOps) ListStartupItems() ([]sysops.StartupItem, error) { return f.startup, nil }
func (f *fakeSysOps) SetStartupEnabled(item sysops.StartupItem, on bool) error {
	for i := range f.startup {
		if f.startup[i].ID == item.ID {
			f.startup[i].Enabled = on
		}
	}
	return nil
}
func (f *fakeSysOps) ListSoftware() ([]sysops.SoftwareItem, error) { return f.software, nil }
func (f *fakeSysOps) KillProcess(pid int, _ string) error          { f.killedPID = pid; return nil }

type fakeUSBProvider struct {
	drives []usb.Drive
}

func (f *fakeUSBProvider) ListDrives() []usb.Drive { return f.drives }
func (f *fakeUSBProvider) Eject(string) error {
	f.drives = nil
	return nil
}

type fakeAVEngine struct{}

func (fakeAVEngine) Name() string { return "内置查杀引擎" }
func (fakeAVEngine) Status(context.Context) av.Status {
	return av.Status{
		EngineName:       "内置查杀引擎",
		Available:        true,
		Enabled:          true,
		RealTime:         false,
		SignatureVersion: "v0.5.5",
		SignatureUpdated: "基础防护规则（脚本木马、挖矿与后门特征）",
		Detail:           "本地查杀引擎已就绪，可随时执行扫描",
	}
}
func (fakeAVEngine) Scan(_ context.Context, typ av.ScanType, target string) (av.ScanResult, error) {
	return av.ScanResult{
		Type:       typ,
		Target:     target,
		Clean:      true,
		Output:     "扫描完成，未发现威胁",
		DurationMs: 120,
	}, nil
}
func (fakeAVEngine) UpdateSignatures(context.Context) (string, error) {
	return "特征库已最新", nil
}
func (fakeAVEngine) ListThreats(context.Context) ([]av.Threat, error) {
	return nil, nil
}

type testCleanerProvider struct {
	roots []string
}

func (p testCleanerProvider) PlatformName() string { return "TestOS (amd64)" }
func (p testCleanerProvider) Targets() []cleaner.Target {
	return []cleaner.Target{
		{
			ID:              "test-temp",
			Name:            "测试临时文件",
			Description:     "仅用于单元测试的临时目录",
			Icon:            "folder",
			Risk:            cleaner.RiskSafe,
			DefaultSelected: true,
			MinAge:          0,
			Roots:           p.roots,
		},
		{
			ID:              "test-caution",
			Name:            "测试谨慎缓存",
			Description:     "用于测试删除前确认弹窗",
			Icon:            "code",
			Risk:            cleaner.RiskCaution,
			DefaultSelected: false,
			MinAge:          0,
			Roots:           p.roots,
		},
	}
}
func (p testCleanerProvider) QuerySpecial(context.Context, cleaner.Target) (int, int64, error) {
	return 0, 0, nil
}
func (p testCleanerProvider) CleanSpecial(context.Context, cleaner.Target) (int, int64, error) {
	return 0, 0, nil
}

func assertClean(t *testing.T, tt *ui.Tester, where string) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("%s: untracked signal reads at %v", where, u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("%s: owned writes at %v", where, w)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("%s: static effects at %v", where, e)
	}
	if sw := tt.StoreWrites(); len(sw) > 0 {
		t.Errorf("%s: store writes at %v", where, sw)
	}
}

func waitForText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText(text) {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for text %q; got %q", text, tt.Texts())
}

func TestLanDevicesClientFlows(t *testing.T) {
	tmp := t.TempDir()
	metaDir := t.TempDir()
	junk := filepath.Join(tmp, "cache.tmp")
	if err := os.WriteFile(junk, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}

	fakeInfo := sysinfo.Info{
		Hostname:     "TEST-PC",
		PlatformName: "TestOS (amd64)",
		OS:           "test",
		Arch:         "amd64",
		CPUCount:     8,
		LocalIP:      "192.168.1.10",
		TotalMem:     16 << 30,
		FreeMem:      8 << 30,
		UsedMemPct:   50,
		DiskPath:        "C:\\",
		TotalDisk:       512 << 30,
		FreeDisk:        256 << 30,
		UsedDiskPct:     50,
		NetDownBps:      128 * 1024,
		NetUpBps:        32 * 1024,
		DiskIOAvailable: true,
		DiskReadBps:     4 * 1024 * 1024,
		DiskWriteBps:    512 * 1024,
		TopProcesses: []sysinfo.ProcessInfo{
			{PID: 1024, Name: "explorer.exe", MemBytes: 256 << 20, CPUPct: 2.4},
			{PID: 2048, Name: "chrome.exe", MemBytes: 512 << 20, CPUPct: 8.1},
		},
		Uptime: 2 * time.Hour,
	}

	fakeOps := &fakeSysOps{
		startup: []sysops.StartupItem{
			{ID: "u-1", Name: "TestHelper", Command: `C:\Apps\helper.exe`, Scope: "user", Location: "当前用户", Enabled: true, Writable: true},
		},
		software: []sysops.SoftwareItem{
			{Name: "Example Tool", Version: "2.3.1", Publisher: "LanDevices Org", InstallDate: "2026-12-01"},
		},
	}

	var minCalls, maxCalls, closeCalls int
	var popupShowCalls, popupHideCalls int
	console := app.NewWithOptions(app.Options{
		Cleaner:           cleaner.NewWithProvider(testCleanerProvider{roots: []string{tmp}}),
		AV:                fakeAVEngine{},
		Auth:              auth.NewLogtoStub(),
		SysOps:            fakeOps,
		Freeze:            freeze.NewWithBaseDir(filepath.Join(metaDir, "freeze")),
		USB: &fakeUSBProvider{drives: []usb.Drive{
			{MountPath: `E:\`, Label: "KINGSTON", FileSystem: "exFAT", TotalBytes: 32 << 30, FreeBytes: 20 << 30, UsedPct: 37.5},
		}},
		AgentConfigPath:   filepath.Join(metaDir, "agent_config.json"),
		RemoteHistoryPath: filepath.Join(metaDir, "remote_history.json"),
		P2PPrefsPath:      filepath.Join(metaDir, "p2p_prefs.json"),
		PrefsPath:         filepath.Join(metaDir, "ui_prefs.json"),
		LogsPath:          filepath.Join(metaDir, "logs.json"),
		PoliciesPath:      filepath.Join(metaDir, "policies.json"),
		CollectInfo:       func() sysinfo.Info { return fakeInfo },
		Window: app.WindowActions{
			Minimize:       func() { minCalls++ },
			ToggleMaximize: func() { maxCalls++ },
			Close:          func() { closeCalls++ },
		},
		USBPopup: app.USBPopupActions{
			Show: func() { popupShowCalls++ },
			Hide: func() { popupHideCalls++ },
		},
	})
	tt := ui.NewTester(console.View, 1200, 780)
	if !tt.HasText("阑山设备") || !tt.HasText("本机健康评分") || !tt.HasText("系统防火墙已开启（域、专用、公用）") {
		t.Fatalf("overview missing expected texts or real firewall status: %q", tt.Texts())
	}
	if tt.HasText("切换明暗主题") || tt.HasText("切换音效") {
		t.Errorf("top-right theme/sound toggles should be removed; texts=%q", tt.Texts())
	}
	if err := tt.Click("最小化"); err != nil {
		t.Fatalf("click minimize: %v", err)
	}
	if err := tt.Click("最大化"); err != nil {
		t.Fatalf("click maximize: %v", err)
	}
	console.SetMaximized(true)
	tt.Frame()
	if !tt.HasText("还原窗口") {
		t.Errorf("expected restore button label when maximized; texts=%q", tt.Texts())
	}
	if err := tt.Click("关闭窗口"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	if minCalls != 1 || maxCalls != 1 || closeCalls != 1 {
		t.Errorf("window controls called min=%d max=%d close=%d, want 1/1/1", minCalls, maxCalls, closeCalls)
	}

	// Overview scan flow.
	if err := tt.Click("一键体检"); err != nil {
		t.Fatalf("click overview scan: %v", err)
	}
	tt.Advance(2 * time.Second)
	assertClean(t, tt, "overview")

	// Antivirus page backed solely by built-in ZAV engine (Defender disabled).
	if err := tt.Click("病毒查杀"); err != nil {
		t.Fatalf("nav antivirus: %v", err)
	}
	waitForText(t, tt, "引擎已就绪")
	if tt.HasText("Windows 安全中心") || tt.HasText("切换杀毒引擎") {
		t.Errorf("Defender engine switcher should be removed; texts=%q", tt.Texts())
	}
	if err := tt.Click("快速扫描"); err != nil {
		t.Fatalf("click av scan: %v", err)
	}
	waitForText(t, tt, "本轮扫描未发现威胁")
	if err := tt.Click("隔离区"); err != nil {
		t.Fatalf("nav av quarantine tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("隔离区为空") {
		t.Errorf("expected empty quarantine state; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "antivirus")

	// Freeze / Restore UI preview page via 工具箱 secondary menu.
	if err := tt.Click("工具箱"); err != nil {
		t.Fatalf("open tools submenu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("冰点还原"); err != nil {
		t.Fatalf("nav freeze: %v", err)
	}
	tt.Frame()
	if !tt.HasText("冰点还原 · 已解冻") || !tt.HasText("导出整盘部署脚本") {
		t.Fatalf("freeze page missing initial state; texts=%q", tt.Texts())
	}
	if tt.HasText("演示状态") || tt.HasText("待接入驱动") {
		t.Errorf("freeze page must not contain preview/mock labels; texts=%q", tt.Texts())
	}
	if err := tt.Click("自动还原保护"); err != nil {
		t.Fatalf("click freeze mode card: %v", err)
	}
	tt.Frame()
	if !tt.HasText("冰点还原 · 待创建快照") && !tt.HasText("冰点还原 · 保护已开启") {
		t.Errorf("expected frozen state after mode toggle; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "freeze")

	// Built-in remote control page via 工具箱 secondary menu.
	if err := tt.Click("工具箱"); err != nil {
		t.Fatalf("open tools submenu for remote: %v", err)
	}
	tt.Frame()
	if err := tt.Click("远程协助"); err != nil {
		t.Fatalf("nav remote: %v", err)
	}
	tt.Frame()
	if !tt.HasText("加密直连") || !tt.HasText("192.168.1.10:52888") || !tt.HasText("绑定灵方账号后自动发现设备") {
		t.Fatalf("remote page missing expected same-account binding state; texts=%q", tt.Texts())
	}
	if err := tt.Click("手动直连"); err != nil {
		t.Fatalf("tab remote manual direct: %v", err)
	}
	tt.Frame()
	if !tt.HasText("目标设备地址") {
		t.Fatalf("remote manual direct tab missing address field; texts=%q", tt.Texts())
	}
	if err := tt.Click("被控设置"); err != nil {
		t.Fatalf("tab remote host settings: %v", err)
	}
	tt.Frame()
	if !tt.HasText("允许远程键鼠控制") {
		t.Fatalf("remote host settings missing control switch; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "remote")

	// USB Assistant page & floating popup via 工具箱 secondary menu.
	if err := tt.Click("工具箱"); err != nil {
		t.Fatalf("open tools submenu for usb: %v", err)
	}
	tt.Frame()
	if err := tt.Click("U盘助手"); err != nil {
		t.Fatalf("nav usb: %v", err)
	}
	tt.Frame()
	if !tt.HasText("U盘助手") || !tt.HasText("KINGSTON (E:\\)") {
		t.Fatalf("usb page missing expected drive; texts=%q", tt.Texts())
	}
	if err := tt.Click("预览悬浮弹窗"); err != nil {
		t.Fatalf("open usb popup preview: %v", err)
	}
	tt.Frame()
	if popupShowCalls != 1 {
		t.Fatalf("expected standalone USB popup Show callback once, got %d", popupShowCalls)
	}
	if tt.HasText("示例 U 盘 (E:\\)") {
		t.Fatalf("USB popup must NOT be rendered inside the main window; texts=%q", tt.Texts())
	}
	ptt := ui.NewTester(console.USBPopupView, 376, 170)
	if !ptt.HasText("示例 U 盘 (E:)") || !ptt.HasText("关闭U盘弹窗") || !ptt.HasText("安全查杀") {
		t.Fatalf("standalone usb popup window missing expected content; texts=%q", ptt.Texts())
	}
	// Verify true per-pixel transparency outside the rounded card in both light and dark modes.
	for _, dark := range []bool{false, true} {
		ptt.SetDark(dark)
		ptt.Frame()
		img := ptt.Image()
		b := img.Bounds()
		for _, pt := range [][2]int{{b.Min.X, b.Min.Y}, {b.Max.X - 1, b.Min.Y}, {b.Min.X, b.Max.Y - 1}, {b.Max.X - 1, b.Max.Y - 1}} {
			if a := img.RGBAAt(pt[0], pt[1]).A; a != 0 {
				t.Fatalf("usb popup dark=%v corner (%d,%d) alpha=%d, want 0 (transparent background)", dark, pt[0], pt[1], a)
			}
		}
		if a := img.RGBAAt(b.Dx()/2, b.Dy()/2).A; a != 255 {
			t.Fatalf("usb popup dark=%v card center alpha=%d, want 255 (opaque card)", dark, a)
		}
	}
	ptt.SetDark(false)
	ptt.Frame()
	if err := ptt.Click("关闭U盘弹窗"); err != nil {
		t.Fatalf("close standalone usb popup: %v", err)
	}
	if popupHideCalls != 1 {
		t.Fatalf("expected standalone USB popup Hide callback once, got %d", popupHideCalls)
	}
	assertClean(t, ptt, "usb_popup_window")
	assertClean(t, tt, "usb")

	// Network & service diagnostics page via 工具箱 submenu.
	if err := tt.Click("工具箱"); err != nil {
		t.Fatalf("open tools submenu for netdiag: %v", err)
	}
	tt.Frame()
	if err := tt.Click("网络排障"); err != nil {
		t.Fatalf("nav netdiag: %v", err)
	}
	tt.Frame()
	if !tt.HasText("网络与服务排障") || !tt.HasText("导出诊断包") {
		t.Fatalf("netdiag page missing expected controls; texts=%q", tt.Texts())
	}
	if err := tt.Click("监听端口"); err != nil {
		t.Fatalf("tab netdiag ports: %v", err)
	}
	tt.Frame()
	if err := tt.Click("关键服务"); err != nil {
		t.Fatalf("tab netdiag services: %v", err)
	}
	tt.Frame()
	assertClean(t, tt, "netdiag")

	// Cleaner page real scan & clean on isolated temp dir.
	if err := tt.Click("垃圾清理"); err != nil {
		t.Fatalf("nav cleaner: %v", err)
	}
	tt.Frame()
	if !tt.HasText("测试临时文件") {
		t.Fatalf("cleaner missing test target; texts=%q", tt.Texts())
	}
	if err := tt.Click("开始扫描"); err != nil {
		t.Fatalf("click cleaner scan: %v", err)
	}
	waitForText(t, tt, "共发现 2 个可清理文件（4.0 KB）")
	if err := tt.Click("立即清理 (2.0 KB)"); err != nil {
		t.Fatalf("click clean now: %v", err)
	}
	waitForText(t, tt, "已删除 1 个文件，释放 2.0 KB")
	if _, err := os.Stat(junk); !os.IsNotExist(err) {
		t.Errorf("expected temp junk file to be removed")
	}
	assertClean(t, tt, "cleaner")

	// Verify DangerDialog triggers when a caution item is selected.
	if err := os.WriteFile(junk, make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("重新扫描"); err != nil {
		t.Fatalf("click rescan: %v", err)
	}
	waitForText(t, tt, "共发现 2 个可清理文件（2.0 KB）")
	if err := tt.Click("选择测试谨慎缓存"); err != nil {
		t.Fatalf("select caution item: %v", err)
	}
	if err := tt.Click("立即清理 (2.0 KB)"); err != nil {
		t.Fatalf("click clean caution: %v", err)
	}
	tt.Frame()
	if !tt.HasText("确认清理谨慎项") {
		t.Fatalf("expected DangerDialog when caution item selected; texts=%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("cancel caution dialog: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(junk); err != nil {
		t.Errorf("expected junk file to remain after cancelling DangerDialog: %v", err)
	}

	// Performance dashboard page + startup items + software inventory + safe kill confirm.
	if err := tt.Click("性能看板"); err != nil {
		t.Fatalf("nav perf dashboard: %v", err)
	}
	tt.Frame()
	if !tt.HasText("性能看板") || !tt.HasText("CPU 占用") || !tt.HasText("网络下行") || !tt.HasText("进程占用排行") || !tt.HasText("chrome.exe") {
		t.Errorf("perf dashboard page missing expected fields; texts=%q", tt.Texts())
	}
	if err := tt.Click("结束进程 chrome.exe"); err != nil {
		t.Fatalf("click kill process button: %v", err)
	}
	tt.Frame()
	if !tt.HasText("确认结束进程？") {
		t.Fatalf("expected kill confirm dialog; texts=%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("cancel kill dialog: %v", err)
	}
	if fakeOps.killedPID != 0 {
		t.Errorf("process should not be killed after cancel; got pid=%d", fakeOps.killedPID)
	}
	if err := tt.Click("启动项管理"); err != nil {
		t.Fatalf("open startup items tab: %v", err)
	}
	waitForText(t, tt, "TestHelper")
	if err := tt.Click("已安装软件"); err != nil {
		t.Fatalf("open software tab: %v", err)
	}
	waitForText(t, tt, "Example Tool")
	if !tt.HasText("导出清单") {
		t.Errorf("expected software export button; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "device")

	// Protection page via 更多 secondary menu.
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("open more submenu for policies: %v", err)
	}
	tt.Frame()
	if err := tt.Click("防护"); err != nil {
		t.Fatalf("nav policies: %v", err)
	}
	tt.Frame()
	if err := tt.Click("保存配置"); err != nil {
		t.Fatalf("save policies: %v", err)
	}
	tt.Frame()
	assertClean(t, tt, "policies")

	// Logs page via 更多 secondary menu.
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("open more submenu for logs: %v", err)
	}
	tt.Frame()
	if err := tt.Click("日志"); err != nil {
		t.Fatalf("nav logs: %v", err)
	}
	tt.Frame()
	if !tt.HasText("本机操作与运维日志") || !tt.HasText("导出日志") {
		t.Errorf("logs page missing heading or export button; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "logs")

	// Settings page via 更多 secondary menu.
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("open more submenu for settings: %v", err)
	}
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("nav settings: %v", err)
	}
	tt.Frame()
	if !tt.HasText("灵方账号") || !tt.HasText("立即登录") || !tt.HasText("集控服务") || !tt.HasText("主题色") || !tt.HasText("深海蓝") {
		t.Errorf("settings page missing account/enrollment/theme sections; texts=%q", tt.Texts())
	}
	if err := tt.Click("主题色：翡翠绿"); err != nil {
		t.Fatalf("select emerald accent preset: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已切换主题色：翡翠绿") {
		t.Errorf("expected emerald theme notice; texts=%q", tt.Texts())
	}
	// Verify custom hex validation, application, and persistence across restarts.
	if err := tt.Click("自定义主题色值"); err != nil {
		t.Fatalf("focus custom accent input: %v", err)
	}
	tt.Type("zzz")
	if err := tt.Click("应用"); err != nil {
		t.Fatalf("click apply invalid hex: %v", err)
	}
	tt.Frame()
	if !tt.HasText("请输入 6 位十六进制色值") {
		t.Errorf("expected invalid hex warning; texts=%q", tt.Texts())
	}
	// Re-focus input, replace text via SelectAll+Type, and apply valid hex #7C3AED.
	if err := tt.Click("自定义主题色值"); err != nil {
		t.Fatalf("refocus custom accent input: %v", err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("#7C3AED")
	if err := tt.Click("应用"); err != nil {
		t.Fatalf("click apply valid hex: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已应用自定义主题色：#7C3AED") || !tt.HasText("自定义 #7C3AED") || !tt.HasText("恢复默认") {
		t.Errorf("expected applied custom accent state; texts=%q", tt.Texts())
	}
	reloaded := app.NewWithOptions(app.Options{
		Cleaner:           cleaner.NewWithProvider(testCleanerProvider{roots: []string{tmp}}),
		AV:                fakeAVEngine{},
		Auth:              auth.NewLogtoStub(),
		SysOps:            fakeOps,
		Freeze:            freeze.NewWithBaseDir(filepath.Join(metaDir, "freeze")),
		USB:               &fakeUSBProvider{},
		AgentConfigPath:   filepath.Join(metaDir, "agent_config.json"),
		RemoteHistoryPath: filepath.Join(metaDir, "remote_history.json"),
		P2PPrefsPath:      filepath.Join(metaDir, "p2p_prefs.json"),
		PrefsPath:         filepath.Join(metaDir, "ui_prefs.json"),
		LogsPath:          filepath.Join(metaDir, "logs.json"),
		PoliciesPath:      filepath.Join(metaDir, "policies.json"),
		CollectInfo:       func() sysinfo.Info { return fakeInfo },
	})
	rtt := ui.NewTester(reloaded.View, 1200, 780)
	if err := rtt.Click("更多"); err != nil {
		t.Fatalf("reloaded open more menu: %v", err)
	}
	rtt.Frame()
	if err := rtt.Click("设置"); err != nil {
		t.Fatalf("reloaded nav settings: %v", err)
	}
	rtt.Frame()
	if !rtt.HasText("自定义 #7C3AED") {
		t.Errorf("expected persisted custom accent after reload; texts=%q", rtt.Texts())
	}
	assertClean(t, rtt, "settings_reloaded")
	assertClean(t, tt, "settings")

	tt.Scroll(ui.Point{X: 600, Y: 400}, 0, 800)
	tt.Frame()
	if err := tt.Click("软件与更新"); err != nil {
		t.Fatalf("nav updates from settings: %v", err)
	}
	tt.Frame()
	if !tt.HasText("当前客户端组件均为最新状态") || !tt.HasText("检查更新") {
		t.Errorf("expected real honest updates view; texts=%q", tt.Texts())
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click check real updates: %v", err)
	}
	tt.Frame()
	if !tt.HasText("尚未配置更新服务地址") {
		t.Errorf("expected honest unconfigured update server message; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "updates")
}
