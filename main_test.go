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
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
	"github.com/wwiinnddyy/LanDevices/internal/remote"
	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
)

type fakeRemoteBackend struct {
	det      remote.Detection
	status   remote.DeviceStatus
	turnSet  remote.TurnMode
	launched bool
}

func (f *fakeRemoteBackend) Detect(string) remote.Detection { return f.det }
func (f *fakeRemoteBackend) QueryStatus(context.Context, string) (remote.DeviceStatus, error) {
	return f.status, nil
}
func (f *fakeRemoteBackend) SetTurnMode(_ context.Context, _ string, mode remote.TurnMode) error {
	f.turnSet = mode
	return nil
}
func (f *fakeRemoteBackend) SetServer(context.Context, string, string) error   { return nil }
func (f *fakeRemoteBackend) SetPassword(context.Context, string, string) error { return nil }
func (f *fakeRemoteBackend) QueryService(context.Context, string) (remote.ServiceStatus, error) {
	return remote.ServiceStatus{Responds: true}, nil
}
func (f *fakeRemoteBackend) LaunchHost(string, bool) error {
	f.launched = true
	return nil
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
		DiskPath:     "C:\\",
		TotalDisk:    512 << 30,
		FreeDisk:     256 << 30,
		UsedDiskPct:  50,
		Uptime:       2 * time.Hour,
	}

	var minCalls, maxCalls, closeCalls int
	fakeRemote := &fakeRemoteBackend{
		det: remote.Detection{
			Found:      true,
			BinaryPath: "/fake/crossdesk",
			Source:     "custom",
			Settings:   remote.LocalSettings{HasConfig: true, TurnMode: remote.TurnOff},
		},
		status: remote.DeviceStatus{
			DeviceID: "012345678",
			Online:   false,
			Mode:     "stopped",
			TurnMode: remote.TurnOff,
		},
	}
	console := app.NewWithOptions(app.Options{
		Cleaner:     cleaner.NewWithProvider(testCleanerProvider{roots: []string{tmp}}),
		Remote:      fakeRemote,
		Auth:        auth.NewLogtoStub(),
		CollectInfo: func() sysinfo.Info { return fakeInfo },
		Window: app.WindowActions{
			Minimize:       func() { minCalls++ },
			ToggleMaximize: func() { maxCalls++ },
			Close:          func() { closeCalls++ },
		},
	})
	tt := ui.NewTester(console.View, 1200, 780)
	if !tt.HasText("阑山设备") || !tt.HasText("本机健康评分") {
		t.Fatalf("overview missing expected texts: %q", tt.Texts())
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

	// Antivirus UI preview page.
	if err := tt.Click("病毒查杀"); err != nil {
		t.Fatalf("nav antivirus: %v", err)
	}
	tt.Frame()
	if !tt.HasText("界面预览 · 待接后端") {
		t.Fatalf("antivirus preview missing badge; texts=%q", tt.Texts())
	}
	if err := tt.Click("快速扫描"); err != nil {
		t.Fatalf("click av preview scan: %v", err)
	}
	tt.Advance(2 * time.Second)
	if !tt.HasText("扫描完成，未发现威胁") {
		t.Errorf("expected av preview scan completion; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "antivirus")

	// Freeze / Restore UI preview page.
	if err := tt.Click("冰点还原"); err != nil {
		t.Fatalf("nav freeze: %v", err)
	}
	tt.Frame()
	if !tt.HasText("冰点还原 · 已解冻") {
		t.Fatalf("freeze page missing initial state; texts=%q", tt.Texts())
	}
	if err := tt.Click("开启冻结"); err != nil {
		t.Fatalf("click freeze toggle: %v", err)
	}
	tt.Frame()
	if !tt.HasText("系统已冻结（演示状态）") {
		t.Errorf("expected frozen preview state; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "freeze")

	// Remote control page (CrossDesk sidecar, no-relay default).
	if err := tt.Click("远程协助"); err != nil {
		t.Fatalf("nav remote: %v", err)
	}
	tt.Frame()
	if !tt.HasText("CrossDesk 已就绪") || !tt.HasText("192.168.1.10:52888") {
		t.Fatalf("remote page missing expected sidecar state; texts=%q", tt.Texts())
	}
	if err := tt.Click("关闭中转"); err != nil {
		t.Fatalf("click disable relay: %v", err)
	}
	waitForText(t, tt, "已关闭中继（TURN: off），仅允许直连")
	if fakeRemote.turnSet != remote.TurnOff {
		t.Errorf("expected TURN off call, got %q", fakeRemote.turnSet)
	}
	assertClean(t, tt, "remote")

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

	// Device info page.
	if err := tt.Click("本机信息"); err != nil {
		t.Fatalf("nav device: %v", err)
	}
	tt.Frame()
	if !tt.HasText("TEST-PC") || !tt.HasText("未连接集控平台") {
		t.Errorf("device page missing expected fields; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "device")

	// Protection page.
	if err := tt.Click("防护"); err != nil {
		t.Fatalf("nav policies: %v", err)
	}
	tt.Frame()
	if err := tt.Click("保存配置"); err != nil {
		t.Fatalf("save policies: %v", err)
	}
	tt.Frame()
	assertClean(t, tt, "policies")

	// Logs page.
	if err := tt.Click("日志"); err != nil {
		t.Fatalf("nav logs: %v", err)
	}
	tt.Frame()
	if !tt.HasText("本机操作与清理日志") {
		t.Errorf("logs page missing heading; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "logs")

	// Settings page and updates entry.
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("nav settings: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Logto 账户（OIDC 接口已预留）") || !tt.HasText("集控服务端接入（客户端预留）") {
		t.Errorf("settings page missing account/enrollment sections; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "settings")

	tt.Scroll(ui.Point{X: 600, Y: 400}, 0, 800)
	tt.Frame()
	if err := tt.Click("软件与更新"); err != nil {
		t.Fatalf("nav updates from settings: %v", err)
	}
	tt.Frame()
	if err := tt.Click("全部更新"); err != nil {
		t.Fatalf("install all updates: %v", err)
	}
	tt.Advance(2 * time.Second)
	if !tt.HasText("当前客户端组件均为最新状态") {
		t.Errorf("expected updates completed; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "updates")
}
