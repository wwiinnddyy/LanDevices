package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/app"
)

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

func TestLanDevicesViewsAndFlows(t *testing.T) {
	console := app.New()
	tt := ui.NewTester(console.View, 1200, 780)
	if !tt.HasText("阑山设备") || !tt.HasText("安全体检") || !tt.HasText("集群健康评分") {
		t.Fatalf("overview missing expected texts: %q", tt.Texts())
	}

	// Run scan flow and advance clock past all scan steps.
	if err := tt.Click("一键体检"); err != nil {
		t.Fatalf("click scan: %v", err)
	}
	tt.Advance(2 * time.Second)
	if !tt.HasText("一键修复全部") {
		t.Errorf("expected fix-all button after scan; texts=%q", tt.Texts())
	}

	// Fix all risks and verify healthy summary appears.
	if err := tt.Click("一键修复全部"); err != nil {
		t.Fatalf("click fix all: %v", err)
	}
	tt.Frame()
	if !tt.HasText("全部通过") {
		t.Errorf("expected all checks passed after fix all; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "overview")

	// Navigate to devices page and test selection + lock action.
	if err := tt.Click("设备终端"); err != nil {
		t.Fatalf("nav devices: %v", err)
	}
	tt.Frame()
	if !tt.HasText("受控终端列表") || !tt.HasText("教室-A301-主控台") {
		t.Errorf("devices page missing expected items; texts=%q", tt.Texts())
	}
	if err := tt.Click("教室-A301-主控台"); err != nil {
		t.Fatalf("select device: %v", err)
	}
	if err := tt.Click("锁定屏幕"); err != nil {
		t.Fatalf("lock device: %v", err)
	}
	tt.Frame()
	if !tt.HasText("解除锁屏") {
		t.Errorf("expected unlock label after lock; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "devices")

	// Navigate to policies page and deploy.
	if err := tt.Click("防护策略"); err != nil {
		t.Fatalf("nav policies: %v", err)
	}
	tt.Frame()
	if err := tt.Click("全部开启"); err != nil {
		t.Fatalf("enable all policies: %v", err)
	}
	if err := tt.Click("保存并下发"); err != nil {
		t.Fatalf("deploy policies: %v", err)
	}
	tt.Frame()
	assertClean(t, tt, "policies")

	// Navigate to patches page and deploy one.
	if err := tt.Click("软件与补丁"); err != nil {
		t.Fatalf("nav patches: %v", err)
	}
	tt.Frame()
	if err := tt.Click("全部下发"); err != nil {
		t.Fatalf("deploy patches: %v", err)
	}
	tt.Advance(2 * time.Second)
	if !tt.HasText("所有受控终端补丁与组件均已完成部署") {
		t.Errorf("expected all patches deployed; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "patches")

	// Navigate to logs page.
	if err := tt.Click("操作日志"); err != nil {
		t.Fatalf("nav logs: %v", err)
	}
	tt.Frame()
	if !tt.HasText("操作与安全审计日志") {
		t.Errorf("logs page missing heading; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "logs")

	// Navigate to settings page.
	if err := tt.Click("系统设置"); err != nil {
		t.Fatalf("nav settings: %v", err)
	}
	tt.Frame()
	if !tt.HasText("外观与交互") || !tt.HasText("关于阑山设备") {
		t.Errorf("settings page missing sections; texts=%q", tt.Texts())
	}
	assertClean(t, tt, "settings")
}
