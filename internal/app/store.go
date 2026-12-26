package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/auth"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
	"github.com/wwiinnddyy/LanDevices/internal/remote"
	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
)

// WindowActions connects custom-drawn window controls to the host window.
type WindowActions struct {
	Minimize       func()
	ToggleMaximize func()
	Close          func()
}

// Options lets tests inject custom backends or host info collectors.
type Options struct {
	Cleaner     cleaner.Cleaner
	Remote      remote.Backend
	Auth        auth.Provider
	CollectInfo func() sysinfo.Info
	Window      WindowActions
}

// App holds the reactive state and actions for the LanDevices desktop client.
type App struct {
	ctx           *ui.Context
	cleaner       cleaner.Cleaner
	remoteBackend remote.Backend
	authProvider  auth.Provider
	collectInfo   func() sysinfo.Info
	winActions  WindowActions
	maximized   *ui.Signal[bool]

	// Navigation & notices
	activePage *ui.Signal[string]
	notice     *ui.Signal[string]
	noticeKind *ui.Signal[LogLevel]
	cancelNote func()

	// Real local device telemetry
	hostInfo *ui.Signal[sysinfo.Info]

	// Real cross-platform junk cleaner state
	cleanItems       *ui.Signal[[]CleanTargetView]
	cleanSnapshot    *cleaner.ScanSnapshot
	cleanPhase       *ui.Signal[string] // "idle", "scanning", "scanned", "cleaning", "done"
	cleanProgress    *ui.Signal[float64]
	cleanStage       *ui.Signal[string]
	cleanFilter      *ui.Signal[string] // "全部", "安全", "谨慎", "有垃圾"
	cleanConfirmOpen *ui.Signal[bool]
	cleanLastFreed   *ui.Signal[int64]
	cleanLastFiles   *ui.Signal[int]
	cleanLastSkip    *ui.Signal[int]
	cancelCleanOp    context.CancelFunc

	// Antivirus UI preview state (no backend wired yet)
	avPhase    *ui.Signal[string] // "idle", "scanning", "clean"
	avProgress *ui.Signal[float64]
	avStage    *ui.Signal[string]
	avLastScan *ui.Signal[string]
	avScanned  *ui.Signal[int]
	avTab      *ui.Signal[string]
	cancelAV   func()

	// Freeze / Restore UI preview state (no backend wired yet)
	freezeMode        *ui.Signal[string] // "thawed", "frozen", "once"
	freezeSysEnabled  *ui.Signal[bool]
	freezeDataEnabled *ui.Signal[bool]

	// Remote control (CrossDesk out-of-process sidecar, no-relay default)
	remoteTab         *ui.Signal[string]
	remoteCustomPath  *ui.Signal[string]
	remoteDet         *ui.Signal[remote.Detection]
	remoteStatus      *ui.Signal[remote.DeviceStatus]
	remoteStatusOK    *ui.Signal[bool]
	remotePeerAddr    *ui.Signal[string]
	remotePeerResult  *ui.Signal[string]
	remoteNewPwd      *ui.Signal[string]
	remoteServerInput *ui.Signal[string]
	remoteTurnMode    *ui.Signal[string]
	remoteRefreshing  *ui.Signal[bool]
	remoteHeadless    *ui.Signal[bool]
	remoteServiceMsg  *ui.Signal[string]

	// Logto account configuration & state layer (OIDC PKCE wired later)
	authState      *ui.Signal[string]
	logtoEndpoint  *ui.Signal[string]
	logtoAppID     *ui.Signal[string]
	logtoRedirect  *ui.Signal[string]
	logtoDiscovery *ui.Signal[string]
	logtoStatusMsg *ui.Signal[string]

	// Dialog & refresh indicators
	clearLogsConfirm *ui.Signal[bool]
	refreshingInfo   *ui.Signal[bool]

	// Overview health checks, local policies, updates, logs
	checks       *ui.Signal[[]CheckItem]
	policies     *ui.Signal[[]Policy]
	updates      *ui.Signal[[]UpdateItem]
	logs         *ui.Signal[[]LogEntry]
	logSeq       int
	scanning     *ui.Signal[bool]
	scanProgress *ui.Signal[float64]
	scanStage    *ui.Signal[string]
	lastScan     *ui.Signal[string]
	cancelScan   func()

	// Policies dirty flag
	policiesDirty *ui.Signal[bool]

	// Logs page filters
	logQuery  *ui.Signal[string]
	logFilter *ui.Signal[string]

	// Update timers
	cancelUpdate map[string]func()

	// Client settings
	themeMode     *ui.Signal[string]
	darkIconState *ui.Signal[bool]
	soundEnabled  *ui.Signal[bool]
	soundVolume   *ui.Signal[float64]
	serverURL     *ui.Signal[string]
	deviceAlias   *ui.Signal[string]
	heartbeatSec  *ui.Signal[float64]
	autoScan      *ui.Signal[bool]

	// Derived memos
	healthScore      *ui.Memo[int]
	issueCount       *ui.Memo[int]
	pendingUpdates   *ui.Memo[int]
	enabledPolicies  *ui.Memo[int]
	cleanTotalSize   *ui.Memo[int64]
	cleanTotalFiles  *ui.Memo[int]
	cleanSelSize     *ui.Memo[int64]
	cleanSelFiles    *ui.Memo[int]
	cleanSelCount    *ui.Memo[int]
	cleanSafeSelSize *ui.Memo[int64]
	cleanCautSelSize *ui.Memo[int64]
	cleanCautionSel  *ui.Memo[bool]
	filteredClean    *ui.Memo[[]CleanTargetView]
	filteredLogs     *ui.Memo[[]LogEntry]
}

// New initializes the LanDevices client using the real platform cleaner and sysinfo adapters.
func New() *App {
	return NewWithOptions(Options{})
}

// NewWithOptions initializes the LanDevices client with optional injected backends (for testing).
func NewWithOptions(opts Options) *App {
	cl := opts.Cleaner
	if cl == nil {
		cl = cleaner.New()
	}
	rb := opts.Remote
	if rb == nil {
		rb = remote.New()
	}
	ap := opts.Auth
	if ap == nil {
		ap = auth.NewLogtoStub()
	}
	collect := opts.CollectInfo
	if collect == nil {
		collect = sysinfo.Collect
	}
	info := collect()
	det := rb.Detect("")
	initTurn := string(remote.TurnOff)
	if det.Settings.HasConfig && det.Settings.TurnMode != "" {
		initTurn = string(det.Settings.TurnMode)
	}
	authCfg := ap.Config()

	a := &App{
		cleaner:        cl,
		remoteBackend:  rb,
		authProvider:   ap,
		collectInfo:    collect,
		winActions:     opts.Window,
		maximized:      ui.NewSignal(false),
		activePage:     ui.NewSignal(PageOverview),
		notice:         ui.NewSignal(""),
		noticeKind:     ui.NewSignal(LogInfo),
		hostInfo:       ui.NewSignal(info),
		cleanItems:       ui.NewSignalFunc(initialCleanerItems(cl), slices.Equal),
		cleanPhase:       ui.NewSignal("idle"),
		cleanProgress:    ui.NewSignal(0.0),
		cleanStage:       ui.NewSignal(""),
		cleanFilter:      ui.NewSignal("全部"),
		cleanConfirmOpen:  ui.NewSignal(false),
		avPhase:           ui.NewSignal("idle"),
		avProgress:        ui.NewSignal(0.0),
		avStage:           ui.NewSignal(""),
		avLastScan:        ui.NewSignal(""),
		avScanned:         ui.NewSignal(0),
		avTab:             ui.NewSignal("扫描记录"),
		freezeMode:        ui.NewSignal("thawed"),
		freezeSysEnabled:  ui.NewSignal(true),
		freezeDataEnabled: ui.NewSignal(false),
		remoteTab:         ui.NewSignal("IP 直连"),
		remoteCustomPath:  ui.NewSignal(""),
		remoteDet:         ui.NewSignal(det),
		remoteStatus:      ui.NewSignal(remote.DeviceStatus{}),
		remoteStatusOK:    ui.NewSignal(false),
		remotePeerAddr:    ui.NewSignal(""),
		remotePeerResult:  ui.NewSignal(""),
		remoteNewPwd:      ui.NewSignal(""),
		remoteServerInput: ui.NewSignal(""),
		remoteTurnMode:    ui.NewSignal(initTurn),
		remoteRefreshing:  ui.NewSignal(false),
		remoteHeadless:    ui.NewSignal(false),
		remoteServiceMsg:  ui.NewSignal(""),
		authState:         ui.NewSignal(string(ap.State())),
		logtoEndpoint:     ui.NewSignal(authCfg.Endpoint),
		logtoAppID:        ui.NewSignal(authCfg.AppID),
		logtoRedirect:     ui.NewSignal(authCfg.RedirectURI),
		logtoDiscovery:    ui.NewSignal(ap.DiscoveryURL()),
		logtoStatusMsg:    ui.NewSignal(""),
		cleanLastFreed:    ui.NewSignal(int64(0)),
		cleanLastFiles:   ui.NewSignal(0),
		cleanLastSkip:    ui.NewSignal(0),
		clearLogsConfirm: ui.NewSignal(false),
		refreshingInfo:   ui.NewSignal(false),
		checks:         ui.NewSignalFunc(initialChecks(info), slices.Equal),
		policies:       ui.NewSignalFunc(initialPolicies(), slices.Equal),
		updates:        ui.NewSignalFunc(initialUpdates(), slices.Equal),
		logs:           ui.NewSignalFunc(initialLogs(info), slices.Equal),
		logSeq:         1,
		scanning:       ui.NewSignal(false),
		scanProgress:   ui.NewSignal(0.0),
		scanStage:      ui.NewSignal(""),
		lastScan:       ui.NewSignal("尚未体检"),
		policiesDirty:  ui.NewSignal(false),
		logQuery:       ui.NewSignal(""),
		logFilter:      ui.NewSignal("全部"),
		cancelUpdate:   map[string]func(){},
		themeMode:      ui.NewSignal("跟随系统"),
		darkIconState:  ui.NewSignal(false),
		soundEnabled:   ui.NewSignal(true),
		soundVolume:    ui.NewSignal(70.0),
		serverURL:      ui.NewSignal(""),
		deviceAlias:    ui.NewSignal(info.Hostname),
		heartbeatSec:   ui.NewSignal(30.0),
		autoScan:       ui.NewSignal(true),
	}

	a.issueCount = ui.NewMemo(func() int {
		n := 0
		for _, c := range a.checks.Get() {
			if c.Status == CheckIssue {
				n++
			}
		}
		return n
	})
	a.pendingUpdates = ui.NewMemo(func() int {
		n := 0
		for _, u := range a.updates.Get() {
			if u.State != UpdateInstalled {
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
	a.cleanTotalSize = ui.NewMemo(func() int64 {
		var s int64
		for _, it := range a.cleanItems.Get() {
			s += it.Size
		}
		return s
	})
	a.cleanTotalFiles = ui.NewMemo(func() int {
		var n int
		for _, it := range a.cleanItems.Get() {
			n += it.Files
		}
		return n
	})
	a.cleanSelSize = ui.NewMemo(func() int64 {
		var s int64
		for _, it := range a.cleanItems.Get() {
			if it.Selected {
				s += it.Size
			}
		}
		return s
	})
	a.cleanSelFiles = ui.NewMemo(func() int {
		var n int
		for _, it := range a.cleanItems.Get() {
			if it.Selected {
				n += it.Files
			}
		}
		return n
	})
	a.cleanSelCount = ui.NewMemo(func() int {
		var n int
		for _, it := range a.cleanItems.Get() {
			if it.Selected {
				n++
			}
		}
		return n
	})
	a.cleanSafeSelSize = ui.NewMemo(func() int64 {
		var s int64
		for _, it := range a.cleanItems.Get() {
			if it.Selected && it.Risk != cleaner.RiskCaution {
				s += it.Size
			}
		}
		return s
	})
	a.cleanCautSelSize = ui.NewMemo(func() int64 {
		var s int64
		for _, it := range a.cleanItems.Get() {
			if it.Selected && it.Risk == cleaner.RiskCaution {
				s += it.Size
			}
		}
		return s
	})
	a.cleanCautionSel = ui.NewMemo(func() bool {
		for _, it := range a.cleanItems.Get() {
			if it.Selected && it.Risk == cleaner.RiskCaution && (it.Files > 0 || it.Size > 0) {
				return true
			}
		}
		return false
	})
	a.filteredClean = ui.NewMemoFunc(func() []CleanTargetView {
		f := a.cleanFilter.Get()
		var out []CleanTargetView
		for _, it := range a.cleanItems.Get() {
			switch f {
			case "安全":
				if it.Risk == cleaner.RiskCaution {
					continue
				}
			case "谨慎":
				if it.Risk != cleaner.RiskCaution {
					continue
				}
			case "有垃圾":
				if it.Files == 0 && it.Size == 0 {
					continue
				}
			}
			out = append(out, it)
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

	sound.SetEnabled(true)
	sound.SetVolume(0.7)
	return a
}

// SetWindowActions wires custom-drawn titlebar buttons to the native window.
func (a *App) SetWindowActions(actions WindowActions) {
	a.winActions = actions
}

// SetMaximized updates the custom maximize/restore glyph safely on the UI thread.
func (a *App) SetMaximized(v bool) {
	a.post(func() {
		a.maximized.Set(v)
	})
}

func (a *App) MinimizeWindow() {
	if a.winActions.Minimize != nil {
		a.winActions.Minimize()
	}
}

func (a *App) ToggleMaximizeWindow() {
	if a.winActions.ToggleMaximize != nil {
		a.winActions.ToggleMaximize()
	}
}

func (a *App) CloseWindow() {
	if a.winActions.Close != nil {
		a.winActions.Close()
	}
}

func (a *App) post(fn func()) {
	if a.ctx != nil {
		a.ctx.Post(fn)
		return
	}
	fn()
}

func (a *App) showNotice(kind LogLevel, msg string) {
	if a.cancelNote != nil {
		a.cancelNote()
		a.cancelNote = nil
	}
	a.noticeKind.Set(kind)
	a.notice.Set(msg)
	if a.ctx != nil {
		a.cancelNote = a.ctx.After(4*time.Second, func() {
			a.notice.Set("")
		})
	}
}

func (a *App) appendLog(category string, level LogLevel, target, msg string) {
	a.logSeq++
	entry := LogEntry{
		ID:       fmt.Sprintf("log-%d", a.logSeq),
		Time:     time.Now().Format("15:04:05"),
		Category: category,
		Level:    level,
		Target:   target,
		Message:  msg,
	}
	cur := a.logs.Peek()
	next := make([]LogEntry, 0, len(cur)+1)
	next = append(next, entry)
	next = append(next, cur...)
	if len(next) > 120 {
		next = next[:120]
	}
	a.logs.Set(next)
}

// RefreshHostInfo re-reads real local hardware & OS metrics with a brief spin cue.
func (a *App) RefreshHostInfo() {
	a.refreshingInfo.Set(true)
	info := a.collectInfo()
	a.hostInfo.Set(info)
	a.appendLog("系统", LogInfo, info.Hostname, "已刷新本机硬件与存储空间信息")
	a.showNotice(LogInfo, "已刷新本机信息")
	if a.ctx != nil {
		a.ctx.After(550*time.Millisecond, func() {
			a.refreshingInfo.Set(false)
		})
	} else {
		a.refreshingInfo.Set(false)
	}
}

// StartJunkScan runs the real cross-platform cleaner scan in a background goroutine.
func (a *App) StartJunkScan() {
	phase := a.cleanPhase.Peek()
	if phase == "scanning" || phase == "cleaning" {
		a.StopJunkOp()
		return
	}
	a.activePage.Set(PageCleaner)

	prevSelected := make(map[string]bool)
	for _, it := range a.cleanItems.Peek() {
		prevSelected[it.TargetID] = it.Selected
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.cancelCleanOp = cancel
	a.cleanPhase.Set("scanning")
	a.cleanProgress.Set(0.05)
	a.cleanStage.Set("正在初始化本机扫描…")
	a.cleanLastFreed.Set(0)
	a.cleanLastFiles.Set(0)
	a.cleanLastSkip.Set(0)

	go func() {
		snap, err := a.cleaner.Scan(ctx, func(p cleaner.Progress) {
			a.post(func() {
				if a.cleanPhase.Peek() != "scanning" {
					return
				}
				ratio := 0.05
				if p.Total > 0 {
					ratio = float64(p.Current) / float64(p.Total)
				}
				a.cleanProgress.Set(ratio)
				a.cleanStage.Set(p.Stage)
			})
		})
		a.post(func() {
			a.cancelCleanOp = nil
			if err != nil {
				a.cleanPhase.Set("idle")
				a.cleanStage.Set("扫描已取消")
				a.showNotice(LogInfo, "已取消垃圾扫描")
				return
			}
			a.cleanSnapshot = snap
			views := make([]CleanTargetView, 0, len(snap.Targets))
			for _, tr := range snap.Targets {
				sel, ok := prevSelected[tr.TargetID]
				if !ok {
					sel = tr.DefaultSelected
				}
				views = append(views, CleanTargetView{
					TargetID:        tr.TargetID,
					Name:            tr.Name,
					Description:     tr.Description,
					Icon:            tr.Icon,
					Risk:            tr.Risk,
					DefaultSelected: tr.DefaultSelected,
					PathSummary:     tr.PathSummary,
					Files:           tr.Files,
					Size:            tr.Size,
					Locked:          tr.Locked,
					Error:           tr.Error,
					Special:         tr.Special,
					Selected:        sel,
				})
			}
			a.cleanItems.Set(views)
			a.cleanProgress.Set(1)
			a.cleanPhase.Set("scanned")
			a.cleanStage.Set("扫描完成")
			msg := fmt.Sprintf("扫描完成：共发现 %d 个可清理文件（%s）", snap.TotalFiles, cleaner.FormatBytes(snap.TotalSize))
			a.appendLog("清理", LogInfo, a.hostInfo.Peek().Hostname, msg)
			a.showNotice(LogInfo, msg)
		})
	}()
}

// RequestJunkClean checks if caution categories are selected and opens a DangerDialog
// before deleting them; pure safe items clean immediately.
func (a *App) RequestJunkClean() {
	if a.cleanPhase.Peek() == "scanning" || a.cleanPhase.Peek() == "cleaning" {
		return
	}
	if a.cleanSnapshot == nil {
		a.showNotice(LogWarn, "请先执行扫描，再清理选中的垃圾项")
		return
	}
	if a.cleanSelFiles.Peek() == 0 && a.cleanSelSize.Peek() == 0 {
		a.showNotice(LogWarn, "当前没有选中的可清理项")
		return
	}
	if a.cleanCautionSel.Peek() {
		a.cleanConfirmOpen.Set(true)
		return
	}
	a.StartJunkClean()
}

// StartJunkClean safely deletes files for the currently selected targets on a background goroutine.
func (a *App) StartJunkClean() {
	if a.cleanPhase.Peek() == "scanning" || a.cleanPhase.Peek() == "cleaning" {
		return
	}
	if a.cleanSnapshot == nil {
		a.showNotice(LogWarn, "请先执行扫描，再清理选中的垃圾项")
		return
	}
	selected := make(map[string]bool)
	anySelected := false
	for _, it := range a.cleanItems.Peek() {
		if it.Selected && (it.Files > 0 || it.Size > 0) {
			selected[it.TargetID] = true
			anySelected = true
		}
	}
	if !anySelected {
		a.showNotice(LogWarn, "当前没有选中的可清理项")
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.cancelCleanOp = cancel
	a.cleanPhase.Set("cleaning")
	a.cleanProgress.Set(0.05)
	a.cleanStage.Set("正在安全清理选中项…")

	snap := a.cleanSnapshot
	go func() {
		report, err := a.cleaner.Clean(ctx, snap, selected, func(p cleaner.Progress) {
			a.post(func() {
				if a.cleanPhase.Peek() != "cleaning" {
					return
				}
				ratio := 0.05
				if p.Total > 0 {
					ratio = float64(p.Current) / float64(p.Total)
				}
				a.cleanProgress.Set(ratio)
				a.cleanStage.Set(p.Stage)
			})
		})
		info := a.collectInfo()
		a.post(func() {
			a.cancelCleanOp = nil
			a.hostInfo.Set(info)

			byID := make(map[string]cleaner.CleanItemResult, len(report.Results))
			for _, r := range report.Results {
				byID[r.TargetID] = r
			}
			cur := slices.Clone(a.cleanItems.Peek())
			for i := range cur {
				r, ok := byID[cur[i].TargetID]
				if !ok {
					continue
				}
				cur[i].Cleaned = true
				cur[i].DeletedFiles = r.DeletedFiles
				cur[i].FreedBytes = r.FreedBytes
				cur[i].SkippedFiles = r.SkippedFiles
				cur[i].FailedFiles = r.FailedFiles
				cur[i].CleanError = r.Error
				// Subtract cleaned entries from displayed remaining estimate.
				if r.Error == "" {
					remFiles := cur[i].Files - r.DeletedFiles
					if remFiles < 0 {
						remFiles = 0
					}
					remSize := cur[i].Size - r.FreedBytes
					if remSize < 0 {
						remSize = 0
					}
					cur[i].Files = remFiles
					cur[i].Size = remSize
				}
			}
			a.cleanItems.Set(cur)
			a.cleanSnapshot = nil
			a.cleanProgress.Set(1)
			a.cleanPhase.Set("done")
			a.cleanLastFreed.Set(report.FreedBytes)
			a.cleanLastFiles.Set(report.DeletedFiles)
			a.cleanLastSkip.Set(report.SkippedFiles + report.FailedFiles)
			a.cleanStage.Set("清理完成")

			// Mark overview junk check resolved when something was cleaned.
			if report.DeletedFiles > 0 {
				a.markCheckFixed("chk-junk", fmt.Sprintf("最近一次清理释放 %s（删除 %d 个文件）", cleaner.FormatBytes(report.FreedBytes), report.DeletedFiles))
			}

			var msg string
			if err != nil {
				msg = fmt.Sprintf("清理已中止：已释放 %s（删除 %d 个文件，跳过 %d 个）",
					cleaner.FormatBytes(report.FreedBytes), report.DeletedFiles, report.SkippedFiles)
				a.showNotice(LogWarn, msg)
				a.appendLog("清理", LogWarn, info.Hostname, msg)
				return
			}
			msg = fmt.Sprintf("清理完成：释放 %s，删除 %d 个文件，跳过 %d 个占用/无权限文件",
				cleaner.FormatBytes(report.FreedBytes), report.DeletedFiles, report.SkippedFiles+report.FailedFiles)
			a.showNotice(LogOK, msg)
			a.appendLog("清理", LogOK, info.Hostname, msg)
		})
	}()
}

// StopJunkOp cancels an in-flight scan or clean operation.
func (a *App) StopJunkOp() {
	if a.cancelCleanOp != nil {
		a.cancelCleanOp()
		a.cancelCleanOp = nil
	}
}

func (a *App) ToggleCleanTarget(id string, selected bool) {
	cur := slices.Clone(a.cleanItems.Peek())
	changed := false
	for i := range cur {
		if cur[i].TargetID == id && cur[i].Selected != selected {
			cur[i].Selected = selected
			changed = true
			break
		}
	}
	if changed {
		a.cleanItems.Set(cur)
	}
}

func (a *App) SelectCleanPreset(preset string) {
	cur := slices.Clone(a.cleanItems.Peek())
	for i := range cur {
		switch preset {
		case "safe":
			cur[i].Selected = cur[i].DefaultSelected
		case "all":
			cur[i].Selected = true
		case "none":
			cur[i].Selected = false
		}
	}
	a.cleanItems.Set(cur)
}

func (a *App) markCheckFixed(id, detail string) {
	cur := slices.Clone(a.checks.Peek())
	for i := range cur {
		if cur[i].ID == id {
			cur[i].Status = CheckFixed
			cur[i].Detail = detail
			cur[i].FixLabel = "已处理"
			a.checks.Set(cur)
			return
		}
	}
}

func (a *App) StartScan() {
	if a.scanning.Peek() {
		a.StopScan()
		return
	}
	a.activePage.Set(PageOverview)
	a.scanning.Set(true)
	a.scanProgress.Set(0)
	a.scanStage.Set("正在准备本机体检…")
	a.appendLog("安全", LogInfo, a.hostInfo.Peek().Hostname, "发起本机安全体检")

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
				if prev.FixLabel == "已处理" {
					prev.Status = CheckFixed
				} else if prev.ID == "chk-junk" || prev.ID == "chk-update" {
					prev.Status = CheckIssue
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
				a.showNotice(LogOK, "本机体检完成：未发现待处理项")
				a.appendLog("安全", LogOK, a.hostInfo.Peek().Hostname, "本机体检完成，状态良好")
			} else {
				msg := fmt.Sprintf("本机体检完成：发现 %d 项建议处理项目", issues)
				a.showNotice(LogWarn, msg)
				a.appendLog("安全", LogWarn, a.hostInfo.Peek().Hostname, msg)
			}
			a.cancelScan = nil
			return
		}
		cur[idx].Status = CheckScanning
		a.checks.Set(cur)
		a.scanStage.Set("正在检查：" + cur[idx].Title)
		a.scanProgress.Set(float64(idx+1) / float64(len(cur)+1))
		idx++
		if a.ctx != nil {
			a.cancelScan = a.ctx.After(200*time.Millisecond, step)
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
			if cur[i].FixLabel == "已处理" {
				cur[i].Status = CheckFixed
			} else if cur[i].ID == "chk-junk" || cur[i].ID == "chk-update" {
				cur[i].Status = CheckIssue
			} else {
				cur[i].Status = CheckOK
			}
		}
	}
	a.checks.Set(cur)
	a.scanStage.Set("体检已停止")
	a.showNotice(LogInfo, "已停止本次本机体检")
}

func (a *App) RunCheckAction(action string) {
	switch action {
	case "goto_cleaner":
		a.activePage.Set(PageCleaner)
	case "goto_updates":
		a.activePage.Set(PageUpdates)
	case "goto_policies":
		a.activePage.Set(PagePolicies)
	}
}

func (a *App) TogglePolicy(id string, enabled bool) {
	cur := slices.Clone(a.policies.Peek())
	for i := range cur {
		if cur[i].ID == id && cur[i].Enabled != enabled {
			cur[i].Enabled = enabled
			a.policies.Set(cur)
			a.policiesDirty.Set(true)
			return
		}
	}
}

func (a *App) EnableAllPolicies() {
	cur := slices.Clone(a.policies.Peek())
	for i := range cur {
		cur[i].Enabled = true
	}
	a.policies.Set(cur)
	a.policiesDirty.Set(true)
	a.showNotice(LogInfo, "已开启全部本地防护项，请点击“保存配置”生效")
}

func (a *App) SavePolicies() {
	a.policiesDirty.Set(false)
	n := a.enabledPolicies.Peek()
	total := len(a.policies.Peek())
	msg := fmt.Sprintf("本地防护配置已保存（%d/%d 项启用）", n, total)
	a.appendLog("防护", LogOK, a.hostInfo.Peek().Hostname, msg)
	a.showNotice(LogOK, msg)
}

func (a *App) InstallUpdate(id string) {
	cur := slices.Clone(a.updates.Peek())
	idx := -1
	for i := range cur {
		if cur[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 || cur[idx].State != UpdateAvailable {
		return
	}
	cur[idx].State = UpdateInstalling
	cur[idx].Progress = 0.25
	name := cur[idx].Name
	a.updates.Set(cur)

	var tick func(float64)
	tick = func(next float64) {
		items := slices.Clone(a.updates.Peek())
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
			items[pos].State = UpdateInstalled
			a.updates.Set(items)
			delete(a.cancelUpdate, id)
			a.appendLog("更新", LogOK, a.hostInfo.Peek().Hostname, "已完成更新（模拟）："+name)
			a.showNotice(LogOK, "更新已完成（模拟）："+name)
			if a.pendingUpdates.Peek() == 0 {
				a.markCheckFixed("chk-update", "本地示例更新已全部完成")
			}
			return
		}
		items[pos].Progress = next
		a.updates.Set(items)
		if a.ctx != nil {
			a.cancelUpdate[id] = a.ctx.After(180*time.Millisecond, func() { tick(next + 0.3) })
		}
	}
	if a.ctx != nil {
		a.cancelUpdate[id] = a.ctx.After(180*time.Millisecond, func() { tick(0.55) })
	} else {
		tick(1)
	}
}

func (a *App) InstallAllUpdates() {
	started := 0
	for _, u := range a.updates.Peek() {
		if u.State == UpdateAvailable {
			a.InstallUpdate(u.ID)
			started++
		}
	}
	if started > 0 {
		a.showNotice(LogInfo, fmt.Sprintf("正在模拟安装 %d 项更新", started))
	}
}

func (a *App) StartAVPreviewScan(mode string) {
	if a.avPhase.Peek() == "scanning" {
		if a.cancelAV != nil {
			a.cancelAV()
			a.cancelAV = nil
		}
		a.avPhase.Set("idle")
		a.avStage.Set("")
		a.showNotice(LogInfo, "已停止查杀演示")
		return
	}
	a.avTab.Set("扫描记录")
	a.avPhase.Set("scanning")
	a.avProgress.Set(0.1)
	stages := []string{
		"正在模拟校验系统启动项…",
		"正在模拟扫描临时与下载目录…",
		"正在模拟比对特征规则库…",
		"正在模拟汇总查杀结果…",
	}
	a.avStage.Set(mode + "：" + stages[0])
	idx := 1
	var step func()
	step = func() {
		if a.avPhase.Peek() != "scanning" {
			return
		}
		if idx >= len(stages) {
			a.avPhase.Set("clean")
			a.avProgress.Set(1)
			a.avScanned.Set(1280)
			if mode == "全盘扫描" {
				a.avScanned.Set(24680)
			}
			a.avLastScan.Set(time.Now().Format("15:04"))
			a.cancelAV = nil
			a.showNotice(LogOK, mode+"演示完成：未发现威胁（未连接真实引擎）")
			return
		}
		a.avStage.Set(mode + "：" + stages[idx])
		a.avProgress.Set(float64(idx+1) / float64(len(stages)+1))
		idx++
		if a.ctx != nil {
			a.cancelAV = a.ctx.After(220*time.Millisecond, step)
		}
	}
	if a.ctx != nil {
		a.cancelAV = a.ctx.After(220*time.Millisecond, step)
	} else {
		idx = len(stages)
		step()
	}
}

func (a *App) SetFreezeMode(mode string) {
	a.freezeMode.Set(mode)
	switch mode {
	case "frozen":
		a.showNotice(LogInfo, "已切换为「重启即还原」预览状态（待移植真实还原后端）")
	case "once":
		a.showNotice(LogInfo, "已切换为「下次重启解冻」预览状态（待移植真实还原后端）")
	default:
		a.showNotice(LogInfo, "已切换为「持续解冻」预览状态（待移植真实还原后端）")
	}
}

func (a *App) ClearLogs() {
	a.logs.Set([]LogEntry{})
	a.showNotice(LogInfo, "已清空当前会话操作日志")
}

func (a *App) applyViewTheme() {
	if a.ctx == nil {
		return
	}
	switch a.themeMode.Peek() {
	case "浅色":
		a.ctx.SetTheme(lanLightTheme())
	case "深色":
		a.ctx.SetTheme(lanDarkTheme())
	default:
		a.ctx.SetThemes(lanLightTheme(), lanDarkTheme())
	}
}

func (a *App) SetThemeMode(mode string) {
	a.themeMode.Set(mode)
	switch mode {
	case "浅色":
		a.darkIconState.Set(false)
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "深色":
		a.darkIconState.Set(true)
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
	a.applyViewTheme()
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

// DetectRemote rescans sidecar, install directories, and PATH for CrossDesk.
func (a *App) DetectRemote(notify bool) {
	det := a.remoteBackend.Detect(a.remoteCustomPath.Peek())
	a.remoteDet.Set(det)
	if det.Settings.HasConfig && det.Settings.TurnMode != "" {
		a.remoteTurnMode.Set(string(det.Settings.TurnMode))
	}
	if !notify {
		return
	}
	if det.Found {
		a.showNotice(LogOK, "已检测到 CrossDesk："+det.BinaryPath)
	} else {
		a.showNotice(LogWarn, "未检测到 CrossDesk，请将程序放入 sidecar/crossdesk 或填写路径")
	}
}

// RefreshRemoteStatus queries CrossDesk --device-status (and Windows service ping) off the UI thread.
func (a *App) RefreshRemoteStatus() {
	det := a.remoteDet.Peek()
	if !det.Found {
		a.remoteStatusOK.Set(false)
		a.showNotice(LogWarn, "未检测到 CrossDesk，无法查询设备状态")
		return
	}
	a.remoteRefreshing.Set(true)
	bin := det.BinaryPath
	svc := det.ServicePath
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		st, err := a.remoteBackend.QueryStatus(ctx, bin)
		var svcMsg string
		if svc != "" {
			if ss, sErr := a.remoteBackend.QueryService(ctx, svc); sErr == nil {
				if ss.Responds {
					svcMsg = "Windows 后台服务：响应正常"
				} else if ss.Error != "" {
					svcMsg = "Windows 后台服务：" + ss.Error
				}
			}
		}
		a.post(func() {
			a.remoteRefreshing.Set(false)
			if svcMsg != "" {
				a.remoteServiceMsg.Set(svcMsg)
			}
			if err != nil {
				a.remoteStatusOK.Set(false)
				a.showNotice(LogWarn, err.Error())
				return
			}
			a.remoteStatus.Set(st)
			a.remoteStatusOK.Set(true)
			if st.TurnMode != "" {
				a.remoteTurnMode.Set(string(st.TurnMode))
			}
			a.appendLog("远控", LogInfo, a.hostInfo.Peek().Hostname, "已刷新 CrossDesk 设备状态")
		})
	}()
}

// DisableRemoteRelay enforces TURN off (no-relay policy) on the detected CrossDesk host.
func (a *App) DisableRemoteRelay() {
	a.remoteTurnMode.Set(string(remote.TurnOff))
	a.ApplyRemoteTurnMode(string(remote.TurnOff))
}

// ApplyRemoteTurnMode runs `crossdesk --device-set-turn <mode>`.
func (a *App) ApplyRemoteTurnMode(mode string) {
	det := a.remoteDet.Peek()
	if !det.Found {
		a.showNotice(LogWarn, "未检测到 CrossDesk；已记录默认无中转偏好（off）")
		return
	}
	bin := det.BinaryPath
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := a.remoteBackend.SetTurnMode(ctx, bin, remote.TurnMode(mode))
		a.post(func() {
			if err != nil {
				a.showNotice(LogErr, err.Error())
				return
			}
			a.remoteTurnMode.Set(mode)
			if a.remoteStatusOK.Peek() {
				cur := a.remoteStatus.Peek()
				cur.TurnMode = remote.TurnMode(mode)
				a.remoteStatus.Set(cur)
			}
			msg := "已更新中继策略为：" + mode
			if mode == string(remote.TurnOff) {
				msg = "已关闭中继（TURN: off），仅允许直连"
			}
			a.appendLog("远控", LogOK, a.hostInfo.Peek().Hostname, msg)
			a.showNotice(LogOK, msg)
		})
	}()
}

// ApplyRemoteServer updates CrossDesk's signaling endpoint or restores public mode.
func (a *App) ApplyRemoteServer() {
	norm, err := remote.ValidateServerEndpoint(a.remoteServerInput.Peek())
	if err != nil {
		a.showNotice(LogWarn, err.Error())
		return
	}
	det := a.remoteDet.Peek()
	if !det.Found {
		a.showNotice(LogWarn, "未检测到 CrossDesk，请先放置 sidecar 程序")
		return
	}
	bin := det.BinaryPath
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		err := a.remoteBackend.SetServer(ctx, bin, norm)
		a.post(func() {
			if err != nil {
				a.showNotice(LogErr, err.Error())
				return
			}
			a.appendLog("远控", LogOK, a.hostInfo.Peek().Hostname, "已切换 CrossDesk 信令服务器："+norm)
			a.showNotice(LogOK, "已切换信令服务器："+norm)
		})
	}()
}

// GenerateRemotePassword fills a cryptographically random 6-char alphanumeric password.
func (a *App) GenerateRemotePassword() {
	pwd, err := remote.GeneratePassword()
	if err != nil {
		a.showNotice(LogErr, err.Error())
		return
	}
	a.remoteNewPwd.Set(pwd)
	a.showNotice(LogInfo, "已生成 6 位随机连接密码，点击“写入密码”生效")
}

// ApplyRemotePassword sends the 6-char ID password to CrossDesk over stdin without logging it.
func (a *App) ApplyRemotePassword() {
	pwd := a.remoteNewPwd.Peek()
	if err := remote.ValidateConnectionPassword(pwd); err != nil {
		a.showNotice(LogWarn, err.Error())
		return
	}
	det := a.remoteDet.Peek()
	if !det.Found {
		a.showNotice(LogWarn, "未检测到 CrossDesk，请先放置 sidecar 程序")
		return
	}
	bin := det.BinaryPath
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		err := a.remoteBackend.SetPassword(ctx, bin, pwd)
		a.post(func() {
			if err != nil {
				a.showNotice(LogErr, err.Error())
				return
			}
			a.remoteNewPwd.Set("")
			a.appendLog("远控", LogOK, a.hostInfo.Peek().Hostname, "已通过标准输入更新 CrossDesk ID 连接密码")
			a.showNotice(LogOK, "已更新 ID 连接密码")
		})
	}()
}

// ValidateRemotePeer checks and normalizes a Direct IP target (defaults to port 52888).
func (a *App) ValidateRemotePeer() {
	norm, _, _, err := remote.ValidateDirectAddress(a.remotePeerAddr.Peek())
	if err != nil {
		a.remotePeerResult.Set("格式错误：" + err.Error())
		a.showNotice(LogWarn, err.Error())
		return
	}
	a.remotePeerAddr.Set(norm)
	a.remotePeerResult.Set("地址有效（无中转直连）：" + norm + " · 请在 CrossDesk 中输入目标 6 位 IP 密码连接")
	a.showNotice(LogOK, "直连地址校验通过："+norm)
}

// LaunchRemoteHost starts the external CrossDesk sidecar process if installed.
func (a *App) LaunchRemoteHost() {
	det := a.remoteDet.Peek()
	if !det.Found {
		a.showNotice(LogWarn, "未检测到 CrossDesk，请先放置于 sidecar/crossdesk 或填写自定义路径")
		return
	}
	if err := a.remoteBackend.LaunchHost(det.BinaryPath, a.remoteHeadless.Peek()); err != nil {
		a.showNotice(LogErr, err.Error())
		return
	}
	a.appendLog("远控", LogOK, a.hostInfo.Peek().Hostname, "已启动 CrossDesk 独立进程")
	a.showNotice(LogOK, "已启动 CrossDesk")
}

// ApplyLogtoConfig validates and stores Logto OIDC settings inside the account provider interface.
func (a *App) ApplyLogtoConfig() {
	v, err := a.authProvider.Configure(auth.Config{
		Endpoint:    a.logtoEndpoint.Peek(),
		AppID:       a.logtoAppID.Peek(),
		RedirectURI: a.logtoRedirect.Peek(),
	})
	a.authState.Set(string(a.authProvider.State()))
	if err != nil {
		a.logtoDiscovery.Set("")
		a.logtoStatusMsg.Set(err.Error())
		a.showNotice(LogWarn, err.Error())
		return
	}
	a.logtoEndpoint.Set(v.NormalizedEndpoint)
	a.logtoRedirect.Set(v.RedirectURI)
	a.logtoDiscovery.Set(v.DiscoveryURL)
	a.logtoStatusMsg.Set("Discovery：" + v.DiscoveryURL)
	a.appendLog("账户", LogOK, a.hostInfo.Peek().Hostname, "已校验并保存 Logto OIDC 配置（待接登录回调）")
	a.showNotice(LogOK, "Logto 配置校验通过，已就绪待接 OIDC 登录")
}

// SignInLogto invokes the account provider; reports honest pending state until real PKCE is wired.
func (a *App) SignInLogto() {
	_, err := a.authProvider.SignIn(context.Background())
	if err != nil {
		a.logtoStatusMsg.Set(err.Error())
		a.showNotice(LogInfo, err.Error())
		return
	}
	a.authState.Set(string(a.authProvider.State()))
}

// SignOutLogto resets the account session state cleanly.
func (a *App) SignOutLogto() {
	if err := a.authProvider.SignOut(context.Background()); err != nil {
		a.showNotice(LogErr, err.Error())
		return
	}
	a.authState.Set(string(a.authProvider.State()))
	a.logtoStatusMsg.Set("")
	a.showNotice(LogInfo, "已退出 Logto 账户状态")
}
