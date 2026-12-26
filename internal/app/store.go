package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// App holds the reactive state and actions for LanDevices.
type App struct {
	ctx *ui.Context

	// Navigation & notices
	activePage *ui.Signal[string]
	notice     *ui.Signal[string]
	noticeKind *ui.Signal[LogLevel]
	cancelNote func()

	// Core fleet state
	devices  *ui.Signal[[]Device]
	checks   *ui.Signal[[]CheckItem]
	policies *ui.Signal[[]Policy]
	patches  *ui.Signal[[]PatchItem]
	logs     *ui.Signal[[]LogEntry]
	logSeq   int

	// Overview scan state
	scanning     *ui.Signal[bool]
	scanProgress *ui.Signal[float64]
	scanStage    *ui.Signal[string]
	lastScan     *ui.Signal[string]
	cancelScan   func()

	// Devices page filters & selection
	deviceQuery    *ui.Signal[string]
	deviceFilter   *ui.Signal[string]
	selectedDevice *ui.Signal[string]

	// Policies dirty flag
	policiesDirty *ui.Signal[bool]

	// Logs page filters
	logQuery  *ui.Signal[string]
	logFilter *ui.Signal[string]

	// Patch deploy timers
	cancelPatch map[string]func()

	// Settings
	themeMode     *ui.Signal[string] // "system", "light", "dark"
	darkIconState *ui.Signal[bool]
	soundEnabled  *ui.Signal[bool]
	soundVolume   *ui.Signal[float64]
	serverURL     *ui.Signal[string]
	heartbeatSec  *ui.Signal[float64]
	autoScan      *ui.Signal[bool]

	// Derived memos
	healthScore      *ui.Memo[int]
	onlineCount      *ui.Memo[int]
	warningCount     *ui.Memo[int]
	offlineCount     *ui.Memo[int]
	issueCount       *ui.Memo[int]
	pendingPatches   *ui.Memo[int]
	enabledPolicies  *ui.Memo[int]
	filteredDevices  *ui.Memo[[]Device]
	filteredLogs     *ui.Memo[[]LogEntry]
	selectedDevValue *ui.Memo[Device]
}

// New initializes the LanDevices state store with realistic sample fleet data
// plus the real local host entry.
func New() *App {
	devs := initialDevices()
	a := &App{
		activePage:     ui.NewSignal(PageOverview),
		notice:         ui.NewSignal(""),
		noticeKind:     ui.NewSignal(LogInfo),
		devices:        ui.NewSignalFunc(devs, slices.Equal),
		checks:         ui.NewSignalFunc(initialChecks(), slices.Equal),
		policies:       ui.NewSignalFunc(initialPolicies(), slices.Equal),
		patches:        ui.NewSignalFunc(initialPatches(), slices.Equal),
		logs:           ui.NewSignalFunc(initialLogs(), slices.Equal),
		logSeq:         4,
		scanning:       ui.NewSignal(false),
		scanProgress:   ui.NewSignal(0.0),
		scanStage:      ui.NewSignal(""),
		lastScan:       ui.NewSignal("今日 09:05"),
		deviceQuery:    ui.NewSignal(""),
		deviceFilter:   ui.NewSignal("全部"),
		selectedDevice: ui.NewSignal(devs[0].ID),
		policiesDirty:  ui.NewSignal(false),
		logQuery:       ui.NewSignal(""),
		logFilter:      ui.NewSignal("全部"),
		cancelPatch:    map[string]func(){},
		themeMode:      ui.NewSignal("跟随系统"),
		darkIconState:  ui.NewSignal(false),
		soundEnabled:   ui.NewSignal(true),
		soundVolume:    ui.NewSignal(70.0),
		serverURL:      ui.NewSignal("https://console.lanmountain.local"),
		heartbeatSec:   ui.NewSignal(15.0),
		autoScan:       ui.NewSignal(true),
	}

	a.onlineCount = ui.NewMemo(func() int {
		n := 0
		for _, d := range a.devices.Get() {
			if d.Status == StatusOnline || d.Status == StatusLocked {
				n++
			}
		}
		return n
	})
	a.warningCount = ui.NewMemo(func() int {
		n := 0
		for _, d := range a.devices.Get() {
			if d.Status == StatusWarning {
				n++
			}
		}
		return n
	})
	a.offlineCount = ui.NewMemo(func() int {
		n := 0
		for _, d := range a.devices.Get() {
			if d.Status == StatusOffline {
				n++
			}
		}
		return n
	})
	a.issueCount = ui.NewMemo(func() int {
		n := 0
		for _, c := range a.checks.Get() {
			if c.Status == CheckIssue {
				n++
			}
		}
		return n
	})
	a.pendingPatches = ui.NewMemo(func() int {
		n := 0
		for _, p := range a.patches.Get() {
			if p.State != PatchDone {
				n++
			}
		}
		return n
	})
	a.enabledPolicies = ui.NewMemo(func() int {
		n := 0
		for _, p := range a.policies.Get() {
			if p.Enabled {
				n++
			}
		}
		return n
	})
	a.healthScore = ui.NewMemo(func() int {
		score := 100
		for _, c := range a.checks.Get() {
			if c.Status == CheckIssue {
				score -= c.Weight
			}
		}
		for _, p := range a.policies.Get() {
			if !p.Enabled && p.Weight >= 4 {
				score -= 2
			}
		}
		if score < 0 {
			return 0
		}
		if score > 100 {
			return 100
		}
		return score
	})
	a.filteredDevices = ui.NewMemoFunc(func() []Device {
		q := strings.ToLower(strings.TrimSpace(a.deviceQuery.Get()))
		filter := a.deviceFilter.Get()
		var out []Device
		for _, d := range a.devices.Get() {
			switch filter {
			case "在线":
				if d.Status != StatusOnline && d.Status != StatusLocked {
					continue
				}
			case "告警":
				if d.Status != StatusWarning {
					continue
				}
			case "离线":
				if d.Status != StatusOffline {
					continue
				}
			}
			if q != "" {
				hay := strings.ToLower(d.Name + " " + d.IP + " " + d.Group + " " + d.Owner + " " + d.OS)
				if !strings.Contains(hay, q) {
					continue
				}
			}
			out = append(out, d)
		}
		return out
	}, slices.Equal)
	a.filteredLogs = ui.NewMemoFunc(func() []LogEntry {
		q := strings.ToLower(strings.TrimSpace(a.logQuery.Get()))
		filter := a.logFilter.Get()
		var out []LogEntry
		for _, l := range a.logs.Get() {
			if filter != "全部" && l.Category != filter {
				continue
			}
			if q != "" {
				hay := strings.ToLower(l.Target + " " + l.Message + " " + l.Category)
				if !strings.Contains(hay, q) {
					continue
				}
			}
			out = append(out, l)
		}
		return out
	}, slices.Equal)
	a.selectedDevValue = ui.NewMemo(func() Device {
		id := a.selectedDevice.Get()
		all := a.devices.Get()
		for _, d := range all {
			if d.ID == id {
				return d
			}
		}
		if len(all) > 0 {
			return all[0]
		}
		return Device{}
	})

	sound.SetEnabled(true)
	sound.SetVolume(0.7)
	return a
}

func (a *App) showNotice(kind LogLevel, msg string) {
	if a.cancelNote != nil {
		a.cancelNote()
		a.cancelNote = nil
	}
	a.noticeKind.Set(kind)
	a.notice.Set(msg)
	if a.ctx != nil {
		a.cancelNote = a.ctx.After(3500*time.Millisecond, func() {
			a.notice.Set("")
		})
	}
}

func (a *App) appendLog(category string, level LogLevel, target, msg string) {
	a.logSeq++
	now := "刚刚"
	if a.ctx == nil {
		now = time.Now().Format("15:04:05")
	} else {
		now = time.Now().Format("15:04:05")
	}
	entry := LogEntry{
		ID:       fmt.Sprintf("log-%d", a.logSeq),
		Time:     now,
		Category: category,
		Level:    level,
		Target:   target,
		Message:  msg,
	}
	cur := a.logs.Peek()
	next := make([]LogEntry, 0, len(cur)+1)
	next = append(next, entry)
	next = append(next, cur...)
	if len(next) > 100 {
		next = next[:100]
	}
	a.logs.Set(next)
}

func (a *App) StartScan() {
	if a.scanning.Peek() {
		a.StopScan()
		return
	}
	a.activePage.Set(PageOverview)
	list := slices.Clone(a.checks.Peek())
	if len(list) == 0 {
		return
	}
	a.scanning.Set(true)
	a.scanProgress.Set(0)
	a.scanStage.Set("正在初始化体检任务…")
	a.appendLog("安全", LogInfo, "全网终端", "发起一键安全体检")

	idx := 0
	var step func()
	step = func() {
		if !a.scanning.Peek() {
			return
		}
		cur := slices.Clone(a.checks.Peek())
		if idx > 0 && idx-1 < len(cur) {
			prev := cur[idx-1]
			if prev.Status == CheckScanning {
				if prev.ID == "chk-firewall" || prev.ID == "chk-patch" || prev.ID == "chk-disk" {
					// Preserve already fixed state.
					if prev.FixLabel == "已处理" {
						prev.Status = CheckFixed
					} else {
						prev.Status = CheckIssue
					}
				} else {
					prev.Status = CheckOK
				}
				cur[idx-1] = prev
			}
		}
		if idx >= len(cur) {
			a.checks.Set(cur)
			a.scanning.Set(false)
			a.scanProgress.Set(1)
			a.scanStage.Set("体检完成")
			a.lastScan.Set(time.Now().Format("今日 15:04"))
			issues := 0
			for _, c := range cur {
				if c.Status == CheckIssue {
					issues++
				}
			}
			if issues == 0 {
				a.showNotice(LogOK, "体检完成：全部安全检查项均处于正常状态")
				a.appendLog("安全", LogOK, "全网终端", "安全体检完成，未发现风险项")
			} else {
				msg := fmt.Sprintf("体检完成：发现 %d 项待处理风险，建议一键修复", issues)
				a.showNotice(LogWarn, msg)
				a.appendLog("安全", LogWarn, "全网终端", msg)
			}
			a.cancelScan = nil
			return
		}
		if cur[idx].Status == CheckFixed {
			cur[idx].FixLabel = "已处理"
		}
		cur[idx].Status = CheckScanning
		stage := "正在检查：" + cur[idx].Title
		a.checks.Set(cur)
		a.scanStage.Set(stage)
		a.scanProgress.Set(float64(idx+1) / float64(len(cur)+1))
		idx++
		if a.ctx != nil {
			a.cancelScan = a.ctx.After(220*time.Millisecond, step)
		}
	}
	step()
}

func (a *App) StopScan() {
	if a.cancelScan != nil {
		a.cancelScan()
		a.cancelScan = nil
	}
	a.scanning.Set(false)
	cur := slices.Clone(a.checks.Peek())
	for i := range cur {
		if cur[i].Status == CheckScanning {
			if cur[i].ID == "chk-firewall" || cur[i].ID == "chk-patch" || cur[i].ID == "chk-disk" {
				if cur[i].FixLabel == "已处理" {
					cur[i].Status = CheckFixed
				} else {
					cur[i].Status = CheckIssue
				}
			} else {
				cur[i].Status = CheckOK
			}
		}
	}
	a.checks.Set(cur)
	a.scanStage.Set("体检已停止")
	a.showNotice(LogInfo, "已停止本次安全体检")
}

func (a *App) FixCheck(id string) {
	cur := slices.Clone(a.checks.Peek())
	var fixedTitle string
	for i := range cur {
		if cur[i].ID == id && cur[i].Status == CheckIssue {
			cur[i].Status = CheckFixed
			cur[i].Detail = "已完成自动修复与策略复核（本地模拟）"
			cur[i].FixLabel = "已处理"
			fixedTitle = cur[i].Title
			break
		}
	}
	if fixedTitle == "" {
		return
	}
	a.checks.Set(cur)
	a.syncDevicesAfterFix(id)
	a.appendLog("安全", LogOK, "全网终端", "已修复风险项："+fixedTitle)
	a.showNotice(LogOK, "已修复："+fixedTitle)
}

func (a *App) FixAllChecks() {
	cur := slices.Clone(a.checks.Peek())
	count := 0
	for i := range cur {
		if cur[i].Status == CheckIssue {
			cur[i].Status = CheckFixed
			cur[i].Detail = "已完成自动修复与策略复核（本地模拟）"
			cur[i].FixLabel = "已处理"
			a.syncDevicesAfterFix(cur[i].ID)
			count++
		}
	}
	if count == 0 {
		return
	}
	a.checks.Set(cur)
	msg := fmt.Sprintf("已批量修复 %d 项安全风险", count)
	a.appendLog("安全", LogOK, "全网终端", msg)
	a.showNotice(LogOK, msg)
}

func (a *App) syncDevicesAfterFix(checkID string) {
	devs := slices.Clone(a.devices.Peek())
	changed := false
	for i := range devs {
		if checkID == "chk-firewall" && devs[i].ID == "dev-dev02" && devs[i].Status == StatusWarning {
			devs[i].Status = StatusOnline
			devs[i].AlertNote = ""
			changed = true
		}
		if checkID == "chk-disk" && devs[i].ID == "dev-a301" {
			devs[i].Disk = 58
			if devs[i].Pending == 0 && devs[i].Status == StatusWarning {
				devs[i].Status = StatusOnline
				devs[i].AlertNote = ""
			}
			changed = true
		}
		if checkID == "chk-patch" && devs[i].Pending > 0 {
			devs[i].Pending = 0
			if devs[i].ID == "dev-a301" && devs[i].Disk < 80 {
				devs[i].Status = StatusOnline
				devs[i].AlertNote = ""
			}
			changed = true
		}
	}
	if changed {
		a.devices.Set(devs)
	}
}

func (a *App) DeviceAction(id, action string) {
	devs := slices.Clone(a.devices.Peek())
	var dev Device
	idx := -1
	for i := range devs {
		if devs[i].ID == id {
			dev = devs[i]
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	switch action {
	case "scan":
		if dev.Status == StatusOffline {
			a.showNotice(LogWarn, dev.Name+" 当前离线，无法立即体检")
			return
		}
		dev.Heartbeat = "刚刚"
		a.appendLog("设备", LogOK, dev.Name, "完成单机快速体检，状态已刷新")
		a.showNotice(LogOK, "已完成 "+dev.Name+" 快速体检")
	case "lock":
		if dev.Status == StatusOffline {
			a.showNotice(LogWarn, dev.Name+" 当前离线，锁屏指令无法送达")
			return
		}
		if dev.Status == StatusLocked {
			dev.Status = StatusOnline
			dev.Heartbeat = "刚刚"
			a.appendLog("设备", LogInfo, dev.Name, "已下发解除锁屏指令")
			a.showNotice(LogInfo, "已解除 "+dev.Name+" 锁屏")
		} else {
			dev.Status = StatusLocked
			dev.Heartbeat = "刚刚"
			a.appendLog("设备", LogWarn, dev.Name, "已下发远程锁屏指令")
			a.showNotice(LogWarn, "已锁定 "+dev.Name+" 屏幕")
		}
	case "patch":
		if dev.Status == StatusOffline {
			a.showNotice(LogWarn, dev.Name+" 当前离线，补丁将在上线后推送")
			return
		}
		dev.Pending = 0
		dev.Heartbeat = "刚刚"
		if dev.Status == StatusWarning && dev.ID == "dev-a301" {
			dev.Status = StatusOnline
			dev.AlertNote = ""
		}
		a.appendLog("补丁", LogOK, dev.Name, "已推送并完成终端待装补丁更新")
		a.showNotice(LogOK, "已向 "+dev.Name+" 推送待装补丁")
	case "copy_ip":
		if a.ctx != nil {
			a.ctx.WriteClipboard(dev.IP)
		}
		a.showNotice(LogInfo, "已复制 IP 地址："+dev.IP)
		return
	case "reboot":
		if dev.Status == StatusOffline {
			a.showNotice(LogWarn, dev.Name+" 当前离线，无法下发重启指令")
			return
		}
		dev.CPU = 12
		dev.Memory = 28
		dev.Heartbeat = "刚刚"
		a.appendLog("设备", LogWarn, dev.Name, "已下发计划重启指令（本地模拟）")
		a.showNotice(LogWarn, "已向 "+dev.Name+" 下发重启指令")
	}
	devs[idx] = dev
	a.devices.Set(devs)
}

func (a *App) RefreshDevices() {
	devs := slices.Clone(a.devices.Peek())
	for i := range devs {
		if devs[i].Status != StatusOffline {
			devs[i].Heartbeat = "刚刚"
		}
	}
	a.devices.Set(devs)
	a.appendLog("设备", LogInfo, "全网终端", "已刷新设备在线心跳状态")
	a.showNotice(LogInfo, "已刷新终端集群心跳状态")
}

func (a *App) TogglePolicy(id string, enabled bool) {
	cur := slices.Clone(a.policies.Peek())
	changed := false
	for i := range cur {
		if cur[i].ID == id && cur[i].Enabled != enabled {
			cur[i].Enabled = enabled
			changed = true
			break
		}
	}
	if changed {
		a.policies.Set(cur)
		a.policiesDirty.Set(true)
	}
}

func (a *App) EnableAllPolicies() {
	cur := slices.Clone(a.policies.Peek())
	for i := range cur {
		cur[i].Enabled = true
	}
	a.policies.Set(cur)
	a.policiesDirty.Set(true)
	a.showNotice(LogInfo, "已启用全部防护策略，请点击“保存并下发”生效")
}

func (a *App) DeployPolicies() {
	a.policiesDirty.Set(false)
	n := a.enabledPolicies.Peek()
	total := len(a.policies.Peek())
	msg := fmt.Sprintf("防护策略已保存并下发（%d/%d 项启用）", n, total)
	a.appendLog("策略", LogOK, "全网终端", msg)
	a.showNotice(LogOK, msg)
}

func (a *App) DeployPatch(id string) {
	cur := slices.Clone(a.patches.Peek())
	idx := -1
	for i := range cur {
		if cur[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 || cur[idx].State != PatchPending {
		return
	}
	cur[idx].State = PatchDeploying
	cur[idx].Progress = 0.2
	name := cur[idx].Name
	a.patches.Set(cur)
	a.appendLog("补丁", LogInfo, "受影响终端", "开始分发补丁："+name)

	var tick func(float64)
	tick = func(next float64) {
		items := slices.Clone(a.patches.Peek())
		pos := -1
		for i := range items {
			if items[i].ID == id {
				pos = i
				break
			}
		}
		if pos < 0 {
			return
		}
		if next >= 1 {
			items[pos].Progress = 1
			items[pos].State = PatchDone
			items[pos].Affected = 0
			a.patches.Set(items)
			delete(a.cancelPatch, id)
			a.appendLog("补丁", LogOK, "全网终端", "补丁分发完成："+name)
			a.showNotice(LogOK, "补丁已分发完成："+name)
			return
		}
		items[pos].Progress = next
		a.patches.Set(items)
		if a.ctx != nil {
			a.cancelPatch[id] = a.ctx.After(200*time.Millisecond, func() { tick(next + 0.28) })
		}
	}
	if a.ctx != nil {
		a.cancelPatch[id] = a.ctx.After(200*time.Millisecond, func() { tick(0.5) })
	} else {
		tick(1)
	}
}

func (a *App) DeployAllPatches() {
	started := 0
	for _, p := range a.patches.Peek() {
		if p.State == PatchPending {
			a.DeployPatch(p.ID)
			started++
		}
	}
	if started > 0 {
		a.showNotice(LogInfo, fmt.Sprintf("正在批量分发 %d 项待安装补丁", started))
	}
}

func (a *App) ClearLogs() {
	a.logs.Set([]LogEntry{})
	a.showNotice(LogInfo, "已清空当前会话操作日志")
}

func (a *App) SetThemeMode(mode string) {
	a.themeMode.Set(mode)
	switch mode {
	case "浅色":
		mygo.Theme.SetSource(mygo.ThemeLight)
		a.darkIconState.Set(false)
	case "深色":
		mygo.Theme.SetSource(mygo.ThemeDark)
		a.darkIconState.Set(true)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (a *App) ToggleDarkQuick(dark bool) {
	if dark {
		a.SetThemeMode("深色")
	} else {
		a.SetThemeMode("浅色")
	}
}

func (a *App) ApplySound() {
	sound.SetEnabled(a.soundEnabled.Peek())
	sound.SetVolume(a.soundVolume.Peek() / 100)
}
