package app

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/agent"
	"github.com/wwiinnddyy/LanDevices/internal/auth"
	"github.com/wwiinnddyy/LanDevices/internal/av"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
	"github.com/wwiinnddyy/LanDevices/internal/freeze"
	"github.com/wwiinnddyy/LanDevices/internal/p2p"
	"github.com/wwiinnddyy/LanDevices/internal/remote"
	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
	"github.com/wwiinnddyy/LanDevices/internal/sysops"
	"github.com/wwiinnddyy/LanDevices/internal/usb"
)

// WindowActions connects custom-drawn window controls to the host window.
type WindowActions struct {
	Minimize       func()
	ToggleMaximize func()
	Close          func()
	BringToFront   func()
}

// USBPopupActions connects the USB assistant to a standalone native OS floating window.
type USBPopupActions struct {
	Show func()
	Hide func()
}

// Options lets tests inject custom backends or host info collectors.
type Options struct {
	Cleaner           cleaner.Cleaner
	AV                av.Engine
	Auth              auth.Provider
	USB               usb.Provider
	Freeze            freeze.Provider
	AgentConfigPath   string
	RemoteHistoryPath string
	P2PPrefsPath      string
	PrefsPath         string
	LogsPath          string
	PoliciesPath      string
	SysOps            sysops.Provider
	CollectInfo       func() sysinfo.Info
	Notify            func(title, body string)
	Window            WindowActions
	USBPopup          USBPopupActions
}

// App holds the reactive state and actions for the LanDevices desktop client.
type App struct {
	ctx          *ui.Context
	usbCtx       *ui.Context
	cleaner      cleaner.Cleaner
	avEngine     av.Engine
	remoteHost   *remote.Host
	remoteClient *remote.Client
	agentClient  *agent.Client
	authProvider auth.Provider
	sysOps       sysops.Provider
	collectInfo  func() sysinfo.Info
	notifyFn     func(title, body string)
	alertLast    map[string]time.Time
	highCPUTicks int
	winActions   WindowActions
	usbPopupAct  USBPopupActions
	maximized    *ui.Signal[bool]

	// Performance dashboard live telemetry & endpoint ops
	devTab           *ui.Signal[string] // "实时监控" | "启动项管理" | "已安装软件"
	perfRunning      *ui.Signal[bool]
	perfProcSort     *ui.Signal[string] // "按内存" | "按 CPU"
	cpuHistory       *ui.Signal[[]float64]
	memHistory       *ui.Signal[[]float64]
	cancelPerfLoop   context.CancelFunc
	startupItems     *ui.Signal[[]sysops.StartupItem]
	startupQuery     *ui.Signal[string]
	startupLoaded    bool
	softwareItems    *ui.Signal[[]sysops.SoftwareItem]
	softwareQuery    *ui.Signal[string]
	softwareLoaded   bool
	killConfirmOpen  *ui.Signal[bool]
	killTargetPID    *ui.Signal[int]
	killTargetName   *ui.Signal[string]

	// Network & service diagnostics
	netTab         *ui.Signal[string] // "连通诊断" | "监听端口" | "关键服务"
	netChecks      *ui.Signal[[]sysops.DiagCheck]
	netPorts       *ui.Signal[[]sysops.ListeningPort]
	netServices    *ui.Signal[[]sysops.ServiceStatus]
	netChecking    *ui.Signal[bool]
	netLastCheckAt *ui.Signal[string]
	portQuery      *ui.Signal[string]
	portsLoaded    bool
	svcsLoaded     bool

	// Real update checks & schedule
	updateChecking    *ui.Signal[bool]
	updateCheckMsg    *ui.Signal[string]
	scheduleMode      *ui.Signal[string] // "关闭" | "每天" | "每周"
	scheduleAutoClean *ui.Signal[bool]
	lastScheduleAt    int64
	cancelSchedLoop   context.CancelFunc

	// Outbound management & remote patrol connection
	agentConnected    *ui.Signal[bool]
	agentServerURL    *ui.Signal[string]
	agentEnrollToken  *ui.Signal[string]
	agentDeviceID     *ui.Signal[string]
	agentAllowPatrol  *ui.Signal[bool]
	agentAllowControl *ui.Signal[bool]
	agentBusy         *ui.Signal[bool]
	agentStatusMsg    *ui.Signal[string]

	// Navigation & notices
	activePage *ui.Signal[string]
	dockMenu   *ui.Signal[string] // "", "menu:tools", "menu:more"
	notice     *ui.Signal[string]
	noticeKind *ui.Signal[LogLevel]
	cancelNote func()

	// USB removable drive assistant & popup
	usbMonitor      *usb.Monitor
	usbDrives       *ui.Signal[[]usb.Drive]
	usbAutoPopup    *ui.Signal[bool]
	usbAutoScan     *ui.Signal[bool]
	usbPopupOpen    *ui.Signal[bool]
	usbPopupPreview *ui.Signal[bool]
	usbPopupDrive   *ui.Signal[usb.Drive]
	usbPopupErr     *ui.Signal[string]

	// Real local device telemetry
	hostInfo *ui.Signal[sysinfo.Info]

	// Real cross-platform junk cleaner state
	cleanItems       *ui.Signal[[]CleanTargetView]
	cleanSnapshot    *cleaner.ScanSnapshot
	cleanPhase       *ui.Signal[string] // "idle", "scanning", "scanned", "cleaning", "done"
	cleanProgress    *ui.Signal[float64]
	cleanStage       *ui.Signal[string]
	cleanFilter      *ui.Signal[string] // "全部", "安全", "谨慎", "有垃圾"
	cleanQuery       *ui.Signal[string]
	cleanLastScanAt  *ui.Signal[string]
	cleanConfirmOpen *ui.Signal[bool]
	cleanLastFreed   *ui.Signal[int64]
	cleanLastFiles   *ui.Signal[int]
	cleanLastSkip    *ui.Signal[int]
	cancelCleanOp    context.CancelFunc

	// Antivirus backend state (built-in Zig zav default; optional Windows Defender)
	avEngineLabel *ui.Signal[string]
	avPhase       *ui.Signal[string] // "idle", "scanning", "clean", "threat", "error"
	avProgress   *ui.Signal[float64]
	avStage      *ui.Signal[string]
	avLastScan   *ui.Signal[string]
	avLastOutput *ui.Signal[string]
	avLastDurMs  *ui.Signal[int64]
	avTab        *ui.Signal[string]
	avCustomPath *ui.Signal[string]
	avStatus         *ui.Signal[av.Status]
	avThreats        *ui.Signal[[]av.Threat]
	avScanProg       *ui.Signal[av.ScanProgress]
	avQuarantine     *ui.Signal[[]av.QuarantineItem]
	avDelConfirmOpen *ui.Signal[bool]
	avDelTargetID    *ui.Signal[string]
	avDelTargetName  *ui.Signal[string]
	avRefreshing     *ui.Signal[bool]
	avUpdating       *ui.Signal[bool]
	avLoadedOnce     bool
	cancelAV         context.CancelFunc

	// Freeze / Restore real cert-free layered backend (UWF / OverlayFS / Workspace Snapshot)
	freezeProv            freeze.Provider
	freezeStatus          *ui.Signal[freeze.Status]
	freezeMode            *ui.Signal[string] // "thawed", "frozen", "once"
	freezeDirs            *ui.Signal[[]string]
	freezeNewDir          *ui.Signal[string]
	freezeExclusions      *ui.Signal[[]string]
	freezeNewExclusion    *ui.Signal[string]
	freezeBusy            *ui.Signal[bool]
	freezeRestoreConfirm  *ui.Signal[bool]

	// Built-in remote control & same-account P2P discovery
	p2pManager     *p2p.Manager
	p2pPrefsPath   string
	p2pDeviceID    string
	p2pServerURL   *ui.Signal[string]
	p2pSTUNServer  *ui.Signal[string]
	p2pAllowRemote *ui.Signal[bool]
	p2pConnected   *ui.Signal[bool]
	p2pStatusMsg   *ui.Signal[string]
	p2pPeers       *ui.Signal[[]p2p.PeerDevice]
	p2pDialingID   *ui.Signal[string]
	rcConnMode     *ui.Signal[string]
	rcHistoryPath  string
	rcHistory      *ui.Signal[[]RemoteHistoryEntry]
	rcTab          *ui.Signal[string]
	rcHostRunning  *ui.Signal[bool]
	rcHostAddr     *ui.Signal[string]
	rcHostPort     *ui.Signal[string]
	rcHostPassword *ui.Signal[string]
	rcHostShowPwd  *ui.Signal[bool]
	rcHostFP       *ui.Signal[string]
	rcHostAllowCtl *ui.Signal[bool]
	rcHostPeer     *ui.Signal[string]
	rcHostFrames   *ui.Signal[uint64]
	rcHostFPS      *ui.Signal[float64]
	rcHostQuality  *ui.Signal[float64]
	rcTargetAddr   *ui.Signal[string]
	rcTargetPwd    *ui.Signal[string]
	rcTargetFP     *ui.Signal[string]
	rcConnecting   *ui.Signal[bool]
	rcConnected    *ui.Signal[bool]
	rcSendControl  *ui.Signal[bool]
	rcFrame        *ui.Signal[*ui.Bitmap]
	rcStats        *ui.Signal[remote.ClientStats]
	rcErrorMsg     *ui.Signal[string]

	// Account state (backend uses OIDC + PKCE transparently)
	authState       *ui.Signal[string]
	authUser        *ui.Signal[auth.User]
	authShowAdv     *ui.Signal[bool]
	logtoEndpoint   *ui.Signal[string]
	logtoAppID     *ui.Signal[string]
	logtoRedirect  *ui.Signal[string]
	logtoDiscovery *ui.Signal[string]
	logtoStatusMsg *ui.Signal[string]
	cancelAuth     context.CancelFunc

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
	prefsPath       string
	logsPath        string
	policiesPath    string
	closeToTray     *ui.Signal[bool]
	autostartOn     *ui.Signal[bool]
	themeMode       *ui.Signal[string]
	accentID        *ui.Signal[string]
	customAccentHex *ui.Signal[string]
	accentInput     *ui.Signal[string]
	curLightTheme   *ui.Theme
	curDarkTheme    *ui.Theme
	curUSBLight     *ui.Theme
	curUSBDark      *ui.Theme
	darkIconState   *ui.Signal[bool]
	soundEnabled    *ui.Signal[bool]
	soundVolume     *ui.Signal[float64]
	deviceAlias     *ui.Signal[string]
	heartbeatSec    *ui.Signal[float64]
	autoScan        *ui.Signal[bool]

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
	avEng := opts.AV
	if avEng == nil {
		avEng = av.New()
	}
	ap := opts.Auth
	if ap == nil {
		ap = auth.NewLogtoClient(auth.LogtoOptions{})
	}
	usbProv := opts.USB
	if usbProv == nil {
		usbProv = usb.NewProvider()
	}
	usbMon := usb.NewMonitor(usbProv, 1500*time.Millisecond)
	initUSB := usbMon.ListDrives()
	if initUSB == nil {
		initUSB = []usb.Drive{}
	}
	collect := opts.CollectInfo
	if collect == nil {
		collect = sysinfo.Collect
	}
	opsProv := opts.SysOps
	if opsProv == nil {
		opsProv = sysops.New()
	}
	info := collect()
	fwStatus := opsProv.CheckFirewall()
	initPwd, _ := remote.GeneratePassword()
	authCfg := ap.Config()
	initUser := auth.User{}
	if sess, ok := ap.CurrentSession(); ok {
		initUser = sess.User
	}
	rcHistPath := opts.RemoteHistoryPath
	if rcHistPath == "" {
		rcHistPath = defaultRemoteHistoryPath()
	}
	initHist := loadRemoteHistory(rcHistPath)
	if initHist == nil {
		initHist = []RemoteHistoryEntry{}
	}
	initExcl := []string{}
	freezeProv := opts.Freeze
	if freezeProv == nil {
		freezeProv = freeze.New()
	}
	initFreeze := freezeProv.Detect()
	initFreezeMode := initFreeze.Mode
	if initFreezeMode == "" {
		initFreezeMode = "thawed"
	}
	initFreezeDirs := initFreeze.ProtectedDirs
	if initFreezeDirs == nil {
		initFreezeDirs = []string{}
	}
	if len(initFreeze.Exclusions) > 0 {
		initExcl = append([]string(nil), initFreeze.Exclusions...)
	}
	pPath := opts.PrefsPath
	if pPath == "" {
		pPath = defaultUIPrefsPath()
	}
	prefs := loadUIPrefs(pPath)
	p2pPath := opts.P2PPrefsPath
	if p2pPath == "" {
		p2pPath = p2p.DefaultPrefsPath()
	}
	p2pPrefs := p2p.LoadPrefs(p2pPath)
	lPath := opts.LogsPath
	if lPath == "" {
		lPath = defaultLogsPath()
	}
	initLogs := loadLogs(lPath)
	if len(initLogs) == 0 {
		initLogs = initialLogs(info)
	}
	polPath := opts.PoliciesPath
	if polPath == "" {
		polPath = defaultPoliciesPath()
	}
	initPolicies := initialPolicies()
	if savedPol := loadPolicyStates(polPath); len(savedPol) > 0 {
		for i := range initPolicies {
			if en, ok := savedPol[initPolicies[i].ID]; ok {
				initPolicies[i].Enabled = en
			}
		}
	}
	lTheme, dTheme, ulTheme, udTheme := buildThemePair(prefs.AccentID, prefs.CustomHex)
	initHexInput := prefs.CustomHex
	if initHexInput == "" {
		initHexInput = findAccentPreset(prefs.AccentID).LightHex
	}

	a := &App{
		cleaner:        cl,
		avEngine:       avEng,
		remoteHost:     remote.NewHost(),
		remoteClient:   remote.NewClient(),
		authProvider:   ap,
		sysOps:         opsProv,
		collectInfo:    collect,
		notifyFn:       opts.Notify,
		alertLast:      map[string]time.Time{},
		winActions:     opts.Window,
		usbPopupAct:    opts.USBPopup,
		maximized:      ui.NewSignal(false),
		activePage:     ui.NewSignal(PageOverview),
		dockMenu:       ui.NewSignal(""),
		usbMonitor:     usbMon,
		usbDrives:      ui.NewSignalFunc(initUSB, usb.EqualDrives),
		usbAutoPopup:   ui.NewSignal(true),
		usbAutoScan:    ui.NewSignal(false),
		usbPopupOpen:    ui.NewSignal(false),
		usbPopupPreview: ui.NewSignal(false),
		usbPopupDrive:   ui.NewSignal(usb.Drive{}),
		usbPopupErr:     ui.NewSignal(""),
		notice:         ui.NewSignal(""),
		noticeKind:     ui.NewSignal(LogInfo),
		hostInfo:       ui.NewSignalFunc(info, hostInfoEqual),
		cleanItems:       ui.NewSignalFunc(initialCleanerItems(cl), slices.Equal),
		cleanPhase:       ui.NewSignal("idle"),
		cleanProgress:    ui.NewSignal(0.0),
		cleanStage:       ui.NewSignal(""),
		cleanFilter:      ui.NewSignal("全部"),
		cleanQuery:       ui.NewSignal(""),
		cleanLastScanAt:  ui.NewSignal(""),
		cleanConfirmOpen:  ui.NewSignal(false),
		avEngineLabel:     ui.NewSignal(av.AvailableEngines()[0].Label),
		avPhase:           ui.NewSignal("idle"),
		avProgress:        ui.NewSignal(0.0),
		avStage:           ui.NewSignal(""),
		avLastScan:        ui.NewSignal(""),
		avLastOutput:      ui.NewSignal(""),
		avLastDurMs:       ui.NewSignal(int64(0)),
		avTab:             ui.NewSignal("扫描记录"),
		avCustomPath:      ui.NewSignal(""),
		avStatus:          ui.NewSignal(av.Status{EngineName: avEng.Name(), Detail: "点击「刷新状态」读取本地引擎状态"}),
		avThreats:         ui.NewSignalFunc([]av.Threat{}, slices.Equal),
		avScanProg:        ui.NewSignal(av.ScanProgress{}),
		avQuarantine:      ui.NewSignalFunc([]av.QuarantineItem{}, slices.Equal),
		avDelConfirmOpen:  ui.NewSignal(false),
		avDelTargetID:     ui.NewSignal(""),
		avDelTargetName:   ui.NewSignal(""),
		avRefreshing:      ui.NewSignal(false),
		avUpdating:        ui.NewSignal(false),
		freezeProv:           freezeProv,
		freezeStatus:         ui.NewSignalFunc(initFreeze, freezeStatusEqual),
		freezeMode:           ui.NewSignal(initFreezeMode),
		freezeDirs:           ui.NewSignalFunc(initFreezeDirs, slices.Equal),
		freezeNewDir:         ui.NewSignal(""),
		freezeExclusions:     ui.NewSignalFunc(initExcl, slices.Equal),
		freezeNewExclusion:   ui.NewSignal(""),
		freezeBusy:           ui.NewSignal(false),
		freezeRestoreConfirm: ui.NewSignal(false),
		p2pPrefsPath:       p2pPath,
		p2pDeviceID:        p2pPrefs.DeviceID,
		p2pServerURL:       ui.NewSignal(p2pPrefs.ServerURL),
		p2pSTUNServer:      ui.NewSignal(p2pPrefs.STUNServer),
		p2pAllowRemote:     ui.NewSignal(p2pPrefs.AllowRemote),
		p2pConnected:       ui.NewSignal(false),
		p2pStatusMsg:       ui.NewSignal(""),
		p2pPeers:           ui.NewSignalFunc([]p2p.PeerDevice{}, p2pPeersEqual),
		p2pDialingID:       ui.NewSignal(""),
		rcConnMode:         ui.NewSignal(""),
		rcHistoryPath:      rcHistPath,
		rcHistory:          ui.NewSignalFunc(initHist, slices.Equal),
		rcTab:              ui.NewSignal("同账号设备"),
		rcHostRunning:  ui.NewSignal(false),
		rcHostAddr:     ui.NewSignal(""),
		rcHostPort:     ui.NewSignal("52888"),
		rcHostPassword: ui.NewSignal(initPwd),
		rcHostShowPwd:  ui.NewSignal(true),
		rcHostFP:       ui.NewSignal(""),
		rcHostAllowCtl: ui.NewSignal(true),
		rcHostPeer:     ui.NewSignal(""),
		rcHostFrames:   ui.NewSignal(uint64(0)),
		rcHostFPS:      ui.NewSignal(18.0),
		rcHostQuality:  ui.NewSignal(72.0),
		rcTargetAddr:   ui.NewSignal(""),
		rcTargetPwd:    ui.NewSignal(""),
		rcTargetFP:     ui.NewSignal(""),
		rcConnecting:   ui.NewSignal(false),
		rcConnected:    ui.NewSignal(false),
		rcSendControl:  ui.NewSignal(true),
		rcFrame:        ui.NewSignal[*ui.Bitmap](nil),
		rcStats:        ui.NewSignal(remote.ClientStats{}),
		rcErrorMsg:     ui.NewSignal(""),
		authState:         ui.NewSignal(string(ap.State())),
		authUser:          ui.NewSignal(initUser),
		authShowAdv:       ui.NewSignal(false),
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
		checks:         ui.NewSignalFunc(initialChecks(info, fwStatus), slices.Equal),
		policies:       ui.NewSignalFunc(initPolicies, slices.Equal),
		updates:        ui.NewSignalFunc(initialUpdates(), slices.Equal),
		logs:           ui.NewSignalFunc(initLogs, slices.Equal),
		logSeq:         len(initLogs) + 1,
		scanning:       ui.NewSignal(false),
		scanProgress:   ui.NewSignal(0.0),
		scanStage:      ui.NewSignal(""),
		lastScan:       ui.NewSignal("尚未体检"),
		policiesDirty:  ui.NewSignal(false),
		logQuery:       ui.NewSignal(""),
		logFilter:      ui.NewSignal("全部"),
		cancelUpdate:   map[string]func(){},
		prefsPath:       pPath,
		logsPath:        lPath,
		policiesPath:    polPath,
		closeToTray:     ui.NewSignal(boolOr(prefs.CloseToTray, true)),
		autostartOn:     ui.NewSignal(opsProv.AutostartEnabled()),
		themeMode:       ui.NewSignal(prefs.ThemeMode),
		accentID:        ui.NewSignal(prefs.AccentID),
		customAccentHex: ui.NewSignal(prefs.CustomHex),
		accentInput:     ui.NewSignal(initHexInput),
		curLightTheme:   lTheme,
		curDarkTheme:    dTheme,
		curUSBLight:     ulTheme,
		curUSBDark:      udTheme,
		darkIconState:   ui.NewSignal(prefs.ThemeMode == "深色"),
		soundEnabled:    ui.NewSignal(boolOr(prefs.SoundEnabled, true)),
		soundVolume:     ui.NewSignal(floatOr(prefs.SoundVolume, 70.0)),
		deviceAlias:     ui.NewSignal(info.Hostname),
		heartbeatSec:    ui.NewSignal(30.0),
		autoScan:        ui.NewSignal(boolOr(prefs.AutoScan, true)),
		devTab:          ui.NewSignal("实时监控"),
		perfRunning:     ui.NewSignal(true),
		perfProcSort:    ui.NewSignal("按内存"),
		cpuHistory:      ui.NewSignalFunc([]float64{clampPct(info.UsedCPUPct)}, slices.Equal),
		memHistory:      ui.NewSignalFunc([]float64{clampPct(info.UsedMemPct)}, slices.Equal),
		startupItems:    ui.NewSignalFunc([]sysops.StartupItem{}, slices.Equal),
		startupQuery:    ui.NewSignal(""),
		softwareItems:   ui.NewSignalFunc([]sysops.SoftwareItem{}, slices.Equal),
		softwareQuery:   ui.NewSignal(""),
		killConfirmOpen: ui.NewSignal(false),
		killTargetPID:   ui.NewSignal(0),
		killTargetName:  ui.NewSignal(""),
		netTab:            ui.NewSignal("连通诊断"),
		netChecks:         ui.NewSignalFunc([]sysops.DiagCheck{}, slices.Equal),
		netPorts:          ui.NewSignalFunc([]sysops.ListeningPort{}, slices.Equal),
		netServices:       ui.NewSignalFunc([]sysops.ServiceStatus{}, slices.Equal),
		netChecking:       ui.NewSignal(false),
		netLastCheckAt:    ui.NewSignal(""),
		portQuery:         ui.NewSignal(""),
		updateChecking:    ui.NewSignal(false),
		updateCheckMsg:    ui.NewSignal(""),
		scheduleMode:      ui.NewSignal(schedModeOr(prefs.ScheduleMode)),
		scheduleAutoClean: ui.NewSignal(boolOr(prefs.ScheduleAutoClean, false)),
		lastScheduleAt:    prefs.LastScheduleAt,
		agentConnected:    ui.NewSignal(false),
		agentServerURL:    ui.NewSignal(""),
		agentEnrollToken:  ui.NewSignal(""),
		agentDeviceID:     ui.NewSignal(""),
		agentAllowPatrol:  ui.NewSignal(true),
		agentAllowControl: ui.NewSignal(true),
		agentBusy:         ui.NewSignal(false),
		agentStatusMsg:    ui.NewSignal(""),
	}

	hooks := agent.RuntimeHooks{
		CollectInfo: a.collectInfo,
		AVInfo: func() (string, string) {
			st := a.avStatus.Peek()
			status := "unknown"
			if st.Available {
				if st.Enabled {
					status = "ready"
				} else {
					status = "disabled"
				}
			}
			return a.avEngine.Name(), status
		},
		FreezeMode: func() string { return a.freezeMode.Peek() },
		RemoteInfo: func() (string, string) {
			if a.rcHostRunning.Peek() {
				return a.rcHostAddr.Peek(), a.rcHostFP.Peek()
			}
			return "", ""
		},
		RunQuickAVScan: func(ctx context.Context) (bool, string, error) {
			res, err := a.avEngine.Scan(ctx, av.ScanQuick, "")
			if err != nil {
				return false, "", err
			}
			return res.Clean, res.Output, nil
		},
		RunSafeClean: func(ctx context.Context) (int, int64, error) {
			snap, err := a.cleaner.Scan(ctx, nil)
			if err != nil {
				return 0, 0, err
			}
			sel := map[string]bool{}
			for _, tr := range snap.Targets {
				if tr.Risk != cleaner.RiskCaution && (tr.Files > 0 || tr.Size > 0) {
					sel[tr.TargetID] = true
				}
			}
			if len(sel) == 0 {
				return 0, 0, nil
			}
			rep, err := a.cleaner.Clean(ctx, snap, sel, nil)
			return rep.DeletedFiles, rep.FreedBytes, err
		},
		OnEvent: func(msg string) {
			a.post(func() {
				a.appendLog("集控", LogInfo, a.hostInfo.Peek().Hostname, msg)
			})
		},
	}
	if opts.AgentConfigPath != "" {
		a.agentClient = agent.NewWithPath(opts.AgentConfigPath, hooks)
	} else {
		a.agentClient = agent.New(hooks)
	}
	if a.agentClient.IsEnrolled() {
		cfg := a.agentClient.Config()
		a.agentConnected.Set(true)
		a.agentServerURL.Set(cfg.ServerURL)
		a.agentDeviceID.Set(cfg.DeviceID)
		a.agentAllowPatrol.Set(cfg.AllowPatrol)
		a.agentAllowControl.Set(cfg.AllowControl)
		if cfg.DeviceName != "" {
			a.deviceAlias.Set(cfg.DeviceName)
		}
		if cfg.HeartbeatSec >= 5 {
			a.heartbeatSec.Set(float64(cfg.HeartbeatSec))
		}
	}

	a.p2pManager = p2p.NewManager(ap, a.remoteHost, p2p.Callbacks{
		OnPeers: func(peers []p2p.PeerDevice) {
			if peers == nil {
				peers = []p2p.PeerDevice{}
			}
			a.post(func() {
				a.p2pPeers.Set(peers)
			})
		},
		OnStatus: func(connected bool, msg string) {
			a.post(func() {
				a.p2pConnected.Set(connected)
				a.p2pStatusMsg.Set(msg)
			})
		},
		OnEvent: func(msg string) {
			a.post(func() {
				a.appendLog("远控", LogInfo, a.hostInfo.Peek().Hostname, msg)
				a.showNotice(LogInfo, msg)
			})
		},
		HostOptionsFn: func() remote.HostOptions {
			return remote.HostOptions{
				FPS:          int(a.rcHostFPS.Peek()),
				JPEGQuality:  int(a.rcHostQuality.Peek()),
				MaxWidth:     1280,
				AllowControl: a.rcHostAllowCtl.Peek(),
				OnEvent: func(msg string) {
					a.post(func() {
						hi := a.remoteHost.Info()
						a.rcHostPeer.Set(hi.PeerAddr)
						a.rcHostFrames.Set(hi.FramesSent)
						a.appendLog("远控", LogInfo, a.hostInfo.Peek().Hostname, msg)
						a.showNotice(LogInfo, msg)
						if strings.Contains(msg, "主控端已连接") {
							a.notifyAlert("remote-conn", "远程协助提醒", msg)
						}
					})
				},
				OnClipboard: func(text string) {
					mygo.Clipboard.WriteText(text)
					a.post(func() { a.showNotice(LogInfo, "已同步对端剪贴板内容") })
				},
				OnFileReceived: func(name, saved string) {
					a.post(func() {
						a.appendLog("远控", LogOK, name, "已接收文件："+saved)
						a.showNotice(LogOK, "已接收文件："+name)
						a.notifyAlert("recv-"+name, "收到远程文件", name+" 已保存至下载目录")
					})
				},
			}
		},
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
		q := strings.ToLower(strings.TrimSpace(a.cleanQuery.Get()))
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
			if q != "" {
				hay := strings.ToLower(it.Name + " " + it.Description + " " + it.PathSummary)
				if !strings.Contains(hay, q) {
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

// SetUSBPopupActions wires the standalone bottom-right USB assistant window lifecycle.
func (a *App) SetUSBPopupActions(actions USBPopupActions) {
	a.usbPopupAct = actions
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

func hostInfoEqual(a, b sysinfo.Info) bool {
	return a.Hostname == b.Hostname &&
		a.PlatformName == b.PlatformName &&
		a.LocalIP == b.LocalIP &&
		a.CPUCount == b.CPUCount &&
		a.UsedCPUPct == b.UsedCPUPct &&
		a.TotalMem == b.TotalMem &&
		a.FreeMem == b.FreeMem &&
		a.UsedMemPct == b.UsedMemPct &&
		a.TotalDisk == b.TotalDisk &&
		a.FreeDisk == b.FreeDisk &&
		a.UsedDiskPct == b.UsedDiskPct &&
		a.NetDownBps == b.NetDownBps &&
		a.NetUpBps == b.NetUpBps &&
		a.DiskReadBps == b.DiskReadBps &&
		a.DiskWriteBps == b.DiskWriteBps &&
		a.DiskIOAvailable == b.DiskIOAvailable &&
		a.Uptime == b.Uptime &&
		slices.Equal(a.TopProcesses, b.TopProcesses)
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
	if len(next) > 300 {
		next = next[:300]
	}
	a.logs.Set(next)
	saveLogs(a.logsPath, next)
}

// RefreshHostInfo re-reads real local hardware & OS metrics with a brief spin cue.
func (a *App) RefreshHostInfo() {
	a.refreshingInfo.Set(true)
	info := a.collectInfo()
	a.hostInfo.Set(info)
	a.pushPerfSample(info)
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

func (a *App) pushPerfSample(info sysinfo.Info) {
	const maxPts = 60
	cpuNext := append(slices.Clone(a.cpuHistory.Peek()), clampPct(info.UsedCPUPct))
	if len(cpuNext) > maxPts {
		cpuNext = cpuNext[len(cpuNext)-maxPts:]
	}
	memNext := append(slices.Clone(a.memHistory.Peek()), clampPct(info.UsedMemPct))
	if len(memNext) > maxPts {
		memNext = memNext[len(memNext)-maxPts:]
	}
	a.cpuHistory.Set(cpuNext)
	a.memHistory.Set(memNext)
	if info.UsedCPUPct >= 90 {
		a.highCPUTicks++
		if a.highCPUTicks >= 3 {
			a.notifyAlert("cpu-high", "资源占用告警", fmt.Sprintf("CPU 占用持续偏高（当前 %.1f%%）", info.UsedCPUPct))
		}
	} else {
		a.highCPUTicks = 0
	}
	if info.TotalDisk > 0 && info.UsedDiskPct >= 90 {
		a.notifyAlert("disk-high", "磁盘空间告警", fmt.Sprintf("系统盘 %s 使用率已达 %.1f%%，建议及时清理", info.DiskPath, info.UsedDiskPct))
	}
}

func (a *App) notifyAlert(key, title, body string) {
	if a.notifyFn == nil {
		return
	}
	now := time.Now()
	if a.alertLast == nil {
		a.alertLast = map[string]time.Time{}
	}
	if prev, ok := a.alertLast[key]; ok && now.Sub(prev) < 2*time.Minute {
		return
	}
	a.alertLast[key] = now
	go a.notifyFn(title, body)
}

func schedModeOr(m string) string {
	switch m {
	case "每天", "每周":
		return m
	default:
		return "关闭"
	}
}

// TogglePerfSampling pauses or resumes periodic CPU/memory dashboard sampling.
func (a *App) TogglePerfSampling() {
	next := !a.perfRunning.Peek()
	a.perfRunning.Set(next)
	if next {
		info := a.collectInfo()
		a.hostInfo.Set(info)
		a.pushPerfSample(info)
		a.showNotice(LogInfo, "已继续性能实时采样")
	} else {
		a.showNotice(LogInfo, "已暂停性能实时采样")
	}
}

// StartBackgroundServices starts live performance sampling and auto-reconnects an enrolled agent.
func (a *App) StartBackgroundServices() {
	if a.cancelPerfLoop == nil {
		ctx, cancel := context.WithCancel(context.Background())
		a.cancelPerfLoop = cancel
		go func() {
			// Take an early baseline delta so the chart shows live CPU load promptly.
			t := time.NewTicker(1500 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					if !a.perfRunning.Peek() {
						continue
					}
					info := a.collectInfo()
					a.post(func() {
						a.hostInfo.Set(info)
						a.pushPerfSample(info)
					})
				}
			}
		}()
	}
	if a.agentClient != nil && a.agentClient.IsEnrolled() {
		a.agentClient.Start()
	}
	// Run workspace auto-restore on launch when configured (never wipes unconfigured folders).
	if st := a.freezeStatus.Peek(); st.Backend == freeze.BackendWorkspace && st.AutoRestore && st.SnapshotCount > 0 {
		if st.Mode == "once" {
			go func() {
				if next, err := a.freezeProv.SetMode("frozen", a.freezeExclusions.Peek()); err == nil {
					a.post(func() {
						a.freezeStatus.Set(next)
						a.freezeMode.Set(next.Mode)
						a.appendLog("冰点还原", LogInfo, a.hostInfo.Peek().Hostname, "本次启动跳过还原，已恢复为下次自动还原")
					})
				}
			}()
		} else if st.Mode == "frozen" {
			go func() {
				res, err := a.freezeProv.RestoreSnapshot()
				a.post(func() {
					if err != nil {
						a.appendLog("冰点还原", LogWarn, a.hostInfo.Peek().Hostname, "自动还原失败："+err.Error())
						return
					}
					if res.RestoredFiles > 0 || res.RemovedFiles > 0 {
						msg := fmt.Sprintf("开机自动还原完成：恢复 %d 个文件，清理 %d 个新增文件", res.RestoredFiles, res.RemovedFiles)
						a.appendLog("冰点还原", LogOK, a.hostInfo.Peek().Hostname, msg)
						a.notifyAlert("freeze-auto", "工作区已自动还原", msg)
					}
				})
			}()
		}
	}
	if a.authState.Peek() == string(auth.StateSignedIn) && a.effectiveP2PServerURL() != "" {
		a.StartP2PDiscovery()
	}
	if a.cancelSchedLoop == nil {
		ctx, cancel := context.WithCancel(context.Background())
		a.cancelSchedLoop = cancel
		go func() {
			t := time.NewTicker(5 * time.Minute)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					a.checkScheduledMaintenance()
				}
			}
		}()
	}
	if a.usbMonitor != nil {
		a.usbMonitor.Start(func(ev usb.Event) {
			drives := a.usbMonitor.ListDrives()
			if drives == nil {
				drives = []usb.Drive{}
			}
			a.post(func() {
				a.usbDrives.Set(drives)
				switch ev.Kind {
				case usb.EventInsert:
					a.appendLog("外设", LogInfo, ev.Drive.MountPath, "检测到新移动存储接入："+ev.Drive.Label)
					if a.usbAutoPopup.Peek() {
						a.dockMenu.Set("")
						a.usbPopupPreview.Set(false)
						a.usbPopupErr.Set("")
						a.usbPopupDrive.Set(ev.Drive)
						a.usbPopupOpen.Set(true)
						if a.usbPopupAct.Show != nil {
							a.usbPopupAct.Show()
						}
					}
					if a.usbAutoScan.Peek() {
						a.ScanUSBDrive(ev.Drive.MountPath)
					}
				case usb.EventRemove:
					a.appendLog("外设", LogInfo, ev.Drive.MountPath, "移动存储已移除："+ev.Drive.Label)
					if a.usbPopupOpen.Peek() && !a.usbPopupPreview.Peek() && a.usbPopupDrive.Peek().MountPath == ev.Drive.MountPath {
						a.CloseUSBPopup()
					}
				}
			})
		})
	}
}

// RefreshUSBDrives re-enumerates connected removable storage devices.
func (a *App) RefreshUSBDrives(notify bool) {
	if a.usbMonitor == nil {
		return
	}
	ds := a.usbMonitor.ListDrives()
	if ds == nil {
		ds = []usb.Drive{}
	}
	a.usbDrives.Set(ds)
	if notify {
		a.showNotice(LogInfo, fmt.Sprintf("已刷新移动设备（当前 %d 个）", len(ds)))
	}
}

// PreviewUSBPopup opens a realistic demonstration of the floating USB assistant card.
func (a *App) PreviewUSBPopup() {
	a.dockMenu.Set("")
	a.usbPopupPreview.Set(true)
	a.usbPopupErr.Set("")
	a.usbPopupDrive.Set(usb.Drive{
		MountPath:  `E:\`,
		Label:      "示例 U 盘",
		FileSystem: "exFAT",
		TotalBytes: 32 << 30,
		FreeBytes:  21 << 30,
		UsedPct:    34.4,
		DetectedAt: time.Now().Format("15:04:05"),
	})
	a.usbPopupOpen.Set(true)
	if a.usbPopupAct.Show != nil {
		a.usbPopupAct.Show()
	}
}

// MarkUSBPopupClosed syncs state when the standalone OS popup window is closed externally.
func (a *App) MarkUSBPopupClosed() {
	a.usbPopupOpen.Set(false)
	a.usbPopupPreview.Set(false)
	a.usbPopupErr.Set("")
}

// CloseUSBPopup dismisses the standalone floating USB assistant window.
func (a *App) CloseUSBPopup() {
	a.usbPopupOpen.Set(false)
	a.usbPopupPreview.Set(false)
	a.usbPopupErr.Set("")
	if a.usbPopupAct.Hide != nil {
		a.usbPopupAct.Hide()
	}
}

// OpenUSBFromPopup opens a removable drive path and shows errors inline inside the popup if needed.
func (a *App) OpenUSBFromPopup(mountPath string) {
	if err := openLocalPath(mountPath); err != nil {
		a.usbPopupErr.Set(err.Error())
		a.showNotice(LogWarn, err.Error())
		return
	}
	a.usbPopupErr.Set("")
	a.CloseUSBPopup()
}

// ScanUSBDrive brings the main window to the foreground, switches to antivirus, and scans mountPath.
func (a *App) ScanUSBDrive(mountPath string) {
	if a.winActions.BringToFront != nil {
		a.winActions.BringToFront()
	}
	a.avCustomPath.Set(mountPath)
	a.activePage.Set(PageAntivirus)
	a.StartAVScan(av.ScanCustom, mountPath)
}

// EjectUSBDrive safely unmounts/ejects the given removable drive off the UI thread.
func (a *App) EjectUSBDrive(mountPath string) {
	if a.usbMonitor == nil {
		return
	}
	go func() {
		err := a.usbMonitor.Eject(mountPath)
		ds := a.usbMonitor.ListDrives()
		if ds == nil {
			ds = []usb.Drive{}
		}
		a.post(func() {
			if err != nil {
				if a.usbPopupOpen.Peek() && a.usbPopupDrive.Peek().MountPath == mountPath {
					a.usbPopupErr.Set(err.Error())
				}
				a.showNotice(LogWarn, err.Error())
				return
			}
			a.usbDrives.Set(ds)
			a.usbPopupErr.Set("")
			if a.usbPopupOpen.Peek() && a.usbPopupDrive.Peek().MountPath == mountPath {
				a.CloseUSBPopup()
			}
			a.appendLog("外设", LogOK, mountPath, "已安全弹出移动存储设备")
			a.showNotice(LogOK, "已安全弹出 "+mountPath+"，现在可放心拔出")
		})
	}()
}

// EnrollAgent registers this client with the central console and begins live patrol reporting.
func (a *App) EnrollAgent() {
	if a.agentBusy.Peek() {
		return
	}
	srvURL := strings.TrimSpace(a.agentServerURL.Peek())
	token := strings.TrimSpace(a.agentEnrollToken.Peek())
	alias := strings.TrimSpace(a.deviceAlias.Peek())
	hb := int(a.heartbeatSec.Peek())
	allowPatrol := a.agentAllowPatrol.Peek()
	allowControl := a.agentAllowControl.Peek()

	a.agentBusy.Set(true)
	a.agentStatusMsg.Set("正在接入集控服务…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cfg, err := a.agentClient.Enroll(ctx, srvURL, token, alias, hb, allowPatrol, allowControl)
		a.post(func() {
			a.agentBusy.Set(false)
			if err != nil {
				a.agentStatusMsg.Set(err.Error())
				a.showNotice(LogWarn, err.Error())
				return
			}
			a.agentServerURL.Set(cfg.ServerURL)
			a.agentEnrollToken.Set("")
			a.agentDeviceID.Set(cfg.DeviceID)
			a.agentConnected.Set(true)
			a.agentStatusMsg.Set("已成功接入并开启巡视通道")
			a.agentClient.Start()
			a.appendLog("集控", LogOK, a.hostInfo.Peek().Hostname, "已接入集控服务："+cfg.ServerURL)
			a.showNotice(LogOK, "已接入集控服务")
		})
	}()
}

// DisconnectAgent unlinks this client from the central console and stops remote patrol streaming.
func (a *App) DisconnectAgent() {
	if a.agentClient != nil {
		a.agentClient.Disconnect()
	}
	a.agentConnected.Set(false)
	a.agentDeviceID.Set("")
	a.agentStatusMsg.Set("已断开集控连接，恢复本地独立模式")
	a.appendLog("集控", LogInfo, a.hostInfo.Peek().Hostname, "已断开集控服务")
	a.showNotice(LogInfo, "已断开集控服务")
}

// ApplyAgentPrefs pushes updated patrol/control switches and heartbeat cadence to the agent.
func (a *App) ApplyAgentPrefs() {
	if a.agentClient == nil {
		return
	}
	_ = a.agentClient.UpdatePrefs(
		a.agentAllowPatrol.Peek(),
		a.agentAllowControl.Peek(),
		int(a.heartbeatSec.Peek()),
	)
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
			a.cleanLastScanAt.Set(time.Now().Format("15:04:05"))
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
	case "goto_av":
		a.activePage.Set(PageAntivirus)
		a.EnsureAVStatus()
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
	if err := savePolicyStates(a.policiesPath, a.policies.Peek()); err != nil {
		a.showNotice(LogErr, "保存防护配置失败："+err.Error())
		return
	}
	a.policiesDirty.Set(false)
	n := a.enabledPolicies.Peek()
	total := len(a.policies.Peek())
	msg := fmt.Sprintf("本地防护配置已保存（%d/%d 项启用）", n, total)
	a.appendLog("防护", LogOK, a.hostInfo.Peek().Hostname, msg)
	a.showNotice(LogOK, msg)
}

func (a *App) CheckRealUpdates() {
	if a.updateChecking.Peek() {
		return
	}
	srvURL := strings.TrimRight(a.effectiveP2PServerURL(), "/")
	if srvURL == "" {
		a.updateCheckMsg.Set("尚未配置更新服务地址，请在「设置 → 集控服务」或「远程协助 → 同账号设备」中填写服务地址。")
		a.showNotice(LogInfo, "未配置更新服务地址，当前仅展示本地组件状态")
		return
	}
	a.updateChecking.Set(true)
	a.updateCheckMsg.Set("正在联网检查客户端版本与规则库…")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		hc := &http.Client{Timeout: 8 * time.Second}

		var remoteVer, remoteNotes, ruleVer, ruleErrMsg string
		metaReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, srvURL+"/api/v1/meta", nil)
		if resp, err := hc.Do(metaReq); err == nil {
			var m struct {
				ClientVersion string `json:"client_version"`
				ClientNotes   string `json:"client_notes"`
			}
			if resp.StatusCode == http.StatusOK {
				_ = json.NewDecoder(resp.Body).Decode(&m)
				remoteVer = strings.TrimSpace(m.ClientVersion)
				remoteNotes = strings.TrimSpace(m.ClientNotes)
			}
			_ = resp.Body.Close()
		}

		ruleReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, srvURL+"/api/v1/rules/latest", nil)
		if resp, err := hc.Do(ruleReq); err == nil {
			var r struct {
				Version string `json:"version"`
			}
			if resp.StatusCode == http.StatusOK {
				_ = json.NewDecoder(resp.Body).Decode(&r)
				ruleVer = strings.TrimSpace(r.Version)
			} else if resp.StatusCode == http.StatusNotFound {
				ruleErrMsg = "服务端暂无已发布的新规则库"
			}
			_ = resp.Body.Close()
		}

		a.post(func() {
			a.updateChecking.Set(false)
			localVer := "0.1.0"
			clientItem := UpdateItem{
				ID: "upd-client", Icon: "package", Name: "阑山设备客户端",
				Version: "当前 " + localVer, Severity: "常规", SizeText: "-",
				Detail: "已核验服务端信息，当前版本已是最新。", State: UpdateInstalled, Progress: 1,
			}
			if remoteVer != "" && remoteVer != localVer {
				clientItem.Version = localVer + " → " + remoteVer
				clientItem.Severity = "重要"
				if remoteNotes != "" {
					clientItem.Detail = remoteNotes
				} else {
					clientItem.Detail = "发现新版本，请前往发布页下载更新包。"
				}
				clientItem.State = UpdateAvailable
				clientItem.Progress = 0
			}

			localRule := a.avStatus.Peek().SignatureVersion
			if localRule == "" {
				localRule = "内置基准"
			}
			ruleItem := UpdateItem{
				ID: "upd-rules", Icon: "shield-check", Name: "内置防护规则库",
				Version: "当前 " + localRule, Severity: "常规", SizeText: "-",
				Detail: "规则库处于可用状态。", State: UpdateInstalled, Progress: 1,
			}
			if ruleVer != "" && ruleVer != localRule {
				ruleItem.Version = localRule + " → " + ruleVer
				ruleItem.Severity = "重要"
				ruleItem.Detail = "服务端已发布新签名规则，点击更新将自动校验完整性并热加载。"
				ruleItem.State = UpdateAvailable
				ruleItem.Progress = 0
			} else if ruleErrMsg != "" {
				ruleItem.Detail = ruleErrMsg
			}

			a.updates.Set([]UpdateItem{clientItem, ruleItem})
			msg := "已完成检查（" + time.Now().Format("15:04:05") + "）"
			if a.pendingUpdates.Peek() > 0 {
				msg = fmt.Sprintf("发现 %d 项可用更新（%s）", a.pendingUpdates.Peek(), time.Now().Format("15:04:05"))
			}
			a.updateCheckMsg.Set(msg)
			a.appendLog("系统", LogInfo, srvURL, msg)
			a.showNotice(LogInfo, msg)
		})
	}()
}

func (a *App) InstallUpdate(id string) {
	if id == "upd-rules" {
		srvURL := strings.TrimRight(a.effectiveP2PServerURL(), "/")
		if srvURL == "" {
			a.showNotice(LogWarn, "请先配置服务地址后再更新规则库")
			return
		}
		updater, ok := a.avEngine.(interface {
			UpdateSignaturesFromURL(ctx context.Context, baseURL string) (string, error)
		})
		if !ok {
			a.showNotice(LogInfo, "当前查杀引擎无需远程规则更新")
			return
		}
		cur := slices.Clone(a.updates.Peek())
		for i := range cur {
			if cur[i].ID == id {
				cur[i].State = UpdateInstalling
				cur[i].Progress = 0.4
			}
		}
		a.updates.Set(cur)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			msg, err := updater.UpdateSignaturesFromURL(ctx, srvURL)
			a.post(func() {
				items := slices.Clone(a.updates.Peek())
				for i := range items {
					if items[i].ID == id {
						if err != nil {
							items[i].State = UpdateAvailable
							items[i].Progress = 0
							items[i].Detail = "更新失败：" + err.Error()
						} else {
							items[i].State = UpdateInstalled
							items[i].Progress = 1
							items[i].Detail = msg
						}
					}
				}
				a.updates.Set(items)
				if err != nil {
					a.showNotice(LogWarn, "规则库更新失败："+err.Error())
				} else {
					a.appendLog("安全", LogOK, srvURL, msg)
					a.showNotice(LogOK, msg)
				}
			})
		}()
		return
	}
	a.showNotice(LogInfo, "客户端主程序请通过发布页面下载新版本安装包升级")
}

func (a *App) InstallAllUpdates() {
	for _, u := range a.updates.Peek() {
		if u.State == UpdateAvailable {
			a.InstallUpdate(u.ID)
		}
	}
}

// SwitchAVEngine swaps the active platform antivirus backend (e.g., Built-in ZAV <-> Defender).
func (a *App) SwitchAVEngine(label string) {
	if a.avPhase.Peek() == "scanning" {
		a.StopAVScan()
	}
	targetID := "zav"
	for _, opt := range av.AvailableEngines() {
		if opt.Label == label {
			targetID = opt.ID
			break
		}
	}
	if closer, ok := a.avEngine.(interface{ Close() }); ok {
		closer.Close()
	}
	a.avEngine = av.NewByID(targetID)
	a.avEngineLabel.Set(label)
	a.avPhase.Set("idle")
	a.avLastOutput.Set("")
	a.avLastDurMs.Set(0)
	a.avLoadedOnce = false
	a.avStatus.Set(av.Status{EngineName: a.avEngine.Name(), Detail: "正在切换引擎状态…"})
	a.avThreats.Set([]av.Threat{})
	a.RefreshAVStatus(true)
}

// EnsureAVStatus triggers a one-time non-blocking engine status check.
func (a *App) EnsureAVStatus() {
	if a.avLoadedOnce {
		return
	}
	a.avLoadedOnce = true
	a.RefreshAVStatus(false)
}

// OpenCleanPath opens the directory of a cleaner category in the OS file manager.
func (a *App) OpenCleanPath(rawSummary string) {
	if err := openLocalPath(rawSummary); err != nil {
		a.showNotice(LogWarn, err.Error())
	}
}

// OpenLocalPath opens any existing local path's folder in the OS file manager.
func (a *App) OpenLocalPath(rawPath string) {
	if err := openLocalPath(rawPath); err != nil {
		a.showNotice(LogWarn, err.Error())
	}
}

// RefreshAVStatus queries real local antivirus engine state and threat history off the UI thread.
func (a *App) RefreshAVStatus(notify bool) {
	if a.avRefreshing.Peek() {
		return
	}
	a.avRefreshing.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		st := a.avEngine.Status(ctx)
		var threats []av.Threat
		if st.Enabled {
			threats, _ = a.avEngine.ListThreats(ctx)
		}
		if threats == nil {
			threats = []av.Threat{}
		}
		var qItems []av.QuarantineItem
		if qm, ok := a.avEngine.(av.QuarantineManager); ok {
			qItems, _ = qm.ListQuarantine()
		}
		if qItems == nil {
			qItems = []av.QuarantineItem{}
		}
		a.post(func() {
			a.avRefreshing.Set(false)
			a.avStatus.Set(st)
			a.avThreats.Set(threats)
			a.avQuarantine.Set(qItems)
			if st.LastQuickScan != "" && a.avLastScan.Peek() == "" {
				a.avLastScan.Set(st.LastQuickScan)
			}
			if notify {
				if st.Enabled {
					a.showNotice(LogOK, st.EngineName+" 状态已刷新")
				} else {
					a.showNotice(LogWarn, st.Detail)
				}
			}
		})
	}()
}

// StartAVScan executes a real platform antivirus scan (or cancels the running scan).
func (a *App) StartAVScan(typ av.ScanType, targetPath string) {
	if a.avPhase.Peek() == "scanning" {
		a.StopAVScan()
		return
	}
	label := "快速扫描"
	switch typ {
	case av.ScanFull:
		label = "全盘扫描"
	case av.ScanCustom:
		label = "自定义路径扫描"
		if strings.TrimSpace(targetPath) == "" {
			a.showNotice(LogWarn, "请输入要扫描的文件或目录路径")
			return
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.cancelAV = cancel
	a.avTab.Set("扫描记录")
	a.avPhase.Set("scanning")
	a.avProgress.Set(0.02)
	a.avScanProg.Set(av.ScanProgress{})
	a.avStage.Set("正在执行" + label + "…")
	a.avLastOutput.Set("")

	go func() {
		var (
			res av.ScanResult
			err error
		)
		if ps, ok := a.avEngine.(av.ProgressScanner); ok {
			res, err = ps.ScanWithProgress(ctx, typ, targetPath, func(p av.ScanProgress) {
				a.post(func() {
					if a.avPhase.Peek() != "scanning" {
						return
					}
					a.avScanProg.Set(p)
					ratio := 0.04
					if p.MaxFiles > 0 {
						ratio = float64(p.ScannedFiles) / float64(p.MaxFiles)
						if ratio > 0.98 {
							ratio = 0.98
						}
					}
					a.avProgress.Set(ratio)
					if p.CurrentPath != "" {
						a.avStage.Set(fmt.Sprintf("已扫描 %d 个文件（%.1f MB）· %s", p.ScannedFiles, float64(p.BytesScanned)/(1024*1024), p.CurrentPath))
					}
				})
			})
		} else {
			res, err = a.avEngine.Scan(ctx, typ, targetPath)
		}
		var threats []av.Threat
		if err == nil && !res.Clean {
			threats, _ = a.avEngine.ListThreats(context.Background())
		}
		a.post(func() {
			a.cancelAV = nil
			if ctx.Err() != nil {
				a.avPhase.Set("idle")
				a.avStage.Set("")
				a.avProgress.Set(0)
				a.showNotice(LogInfo, "已取消本次查杀")
				return
			}
			a.avLastDurMs.Set(res.DurationMs)
			if err != nil {
				a.avPhase.Set("error")
				a.avLastOutput.Set(err.Error())
				a.appendLog("杀毒", LogWarn, a.hostInfo.Peek().Hostname, label+"未完成："+err.Error())
				a.showNotice(LogWarn, err.Error())
				return
			}
			a.avProgress.Set(1)
			a.avLastScan.Set(time.Now().Format("2006-01-02 15:04"))
			a.avLastOutput.Set(res.Output)
			if res.Clean {
				a.avPhase.Set("clean")
				msg := label + "完成，未发现威胁"
				a.appendLog("杀毒", LogOK, a.hostInfo.Peek().Hostname, msg)
				a.showNotice(LogOK, msg)
			} else {
				a.avPhase.Set("threat")
				if threats != nil {
					a.avThreats.Set(threats)
				}
				msg := label + "发现潜在威胁，请及时在「威胁记录」中查看"
				a.appendLog("杀毒", LogErr, a.hostInfo.Peek().Hostname, msg)
				a.showNotice(LogErr, msg)
			}
		})
	}()
}

// StopAVScan cancels the running antivirus scan subprocess.
func (a *App) StopAVScan() {
	if a.cancelAV != nil {
		a.cancelAV()
		a.cancelAV = nil
	}
}

// UpdateAVSignatures checks the connected management server (or local cache) for rule updates.
func (a *App) UpdateAVSignatures() {
	if a.avUpdating.Peek() {
		return
	}
	a.avUpdating.Set(true)
	srvURL := strings.TrimSpace(a.agentServerURL.Peek())
	a.showNotice(LogInfo, "正在检查并更新病毒规则库…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var (
			msg string
			err error
		)
		if up, ok := a.avEngine.(av.RuleURLUpdater); ok {
			msg, err = up.UpdateSignaturesFromURL(ctx, srvURL)
		} else {
			msg, err = a.avEngine.UpdateSignatures(ctx)
		}
		a.post(func() {
			a.avUpdating.Set(false)
			if err != nil {
				a.appendLog("杀毒", LogWarn, a.hostInfo.Peek().Hostname, "规则库更新失败："+err.Error())
				a.showNotice(LogWarn, err.Error())
				return
			}
			a.appendLog("杀毒", LogOK, a.hostInfo.Peek().Hostname, msg)
			a.showNotice(LogOK, msg)
			a.RefreshAVStatus(false)
		})
	}()
}

// QuarantineAVThreat moves a detected file into the local quarantine vault.
func (a *App) QuarantineAVThreat(origPath, threatName string) {
	qm, ok := a.avEngine.(av.QuarantineManager)
	if !ok {
		a.showNotice(LogWarn, "当前引擎暂不支持隔离区")
		return
	}
	go func() {
		item, err := qm.QuarantineThreat(origPath, threatName)
		threats, _ := a.avEngine.ListThreats(context.Background())
		qItems, _ := qm.ListQuarantine()
		a.post(func() {
			if err != nil {
				a.showNotice(LogWarn, err.Error())
				return
			}
			if threats != nil {
				a.avThreats.Set(threats)
			}
			if qItems != nil {
				a.avQuarantine.Set(qItems)
			}
			msg := "已隔离文件：" + item.OrigPath
			a.appendLog("杀毒", LogOK, a.hostInfo.Peek().Hostname, msg)
			a.showNotice(LogOK, "已将威胁移入隔离区")
		})
	}()
}

// RestoreAVQuarantine restores an isolated file back to its original path.
func (a *App) RestoreAVQuarantine(id string) {
	qm, ok := a.avEngine.(av.QuarantineManager)
	if !ok {
		return
	}
	go func() {
		orig, err := qm.RestoreQuarantine(id)
		qItems, _ := qm.ListQuarantine()
		a.post(func() {
			if err != nil {
				a.showNotice(LogWarn, err.Error())
				return
			}
			if qItems != nil {
				a.avQuarantine.Set(qItems)
			}
			msg := "已还原隔离文件：" + orig
			a.appendLog("杀毒", LogInfo, a.hostInfo.Peek().Hostname, msg)
			a.showNotice(LogOK, "文件已还原至原路径")
		})
	}()
}

// RequestDeleteQuarantine opens a confirmation dialog before deleting an isolated file forever.
func (a *App) RequestDeleteQuarantine(id, name string) {
	a.avDelTargetID.Set(id)
	a.avDelTargetName.Set(name)
	a.avDelConfirmOpen.Set(true)
}

// ConfirmDeleteQuarantine permanently removes the confirmed quarantine item.
func (a *App) ConfirmDeleteQuarantine() {
	id := a.avDelTargetID.Peek()
	if id == "" {
		return
	}
	qm, ok := a.avEngine.(av.QuarantineManager)
	if !ok {
		return
	}
	go func() {
		err := qm.DeleteQuarantine(id)
		qItems, _ := qm.ListQuarantine()
		a.post(func() {
			a.avDelTargetID.Set("")
			a.avDelTargetName.Set("")
			if err != nil {
				a.showNotice(LogWarn, err.Error())
				return
			}
			if qItems != nil {
				a.avQuarantine.Set(qItems)
			}
			a.appendLog("杀毒", LogInfo, a.hostInfo.Peek().Hostname, "已彻底删除隔离文件")
			a.showNotice(LogOK, "已彻底删除隔离文件")
		})
	}()
}

func freezeStatusEqual(a, b freeze.Status) bool {
	return a.Backend == b.Backend &&
		a.BackendLabel == b.BackendLabel &&
		a.Edition == b.Edition &&
		a.Active == b.Active &&
		a.NextBootActive == b.NextBootActive &&
		a.Mode == b.Mode &&
		a.NeedsAdmin == b.NeedsAdmin &&
		a.NeedsReboot == b.NeedsReboot &&
		a.OverlayUsedMB == b.OverlayUsedMB &&
		a.OverlayMaxMB == b.OverlayMaxMB &&
		a.UWFSupported == b.UWFSupported &&
		a.UWFInstalled == b.UWFInstalled &&
		a.Detail == b.Detail &&
		a.AutoRestore == b.AutoRestore &&
		a.LastSnapshotAt == b.LastSnapshotAt &&
		a.SnapshotCount == b.SnapshotCount &&
		a.SnapshotBytes == b.SnapshotBytes &&
		slices.Equal(a.ProtectedVolumes, b.ProtectedVolumes) &&
		slices.Equal(a.ProtectedDirs, b.ProtectedDirs) &&
		slices.Equal(a.Exclusions, b.Exclusions)
}

// RefreshFreezeStatus re-probes the platform freeze/restore backend state.
func (a *App) RefreshFreezeStatus() {
	go func() {
		st := a.freezeProv.Detect()
		a.post(func() {
			a.freezeStatus.Set(st)
			if st.Mode != "" {
				a.freezeMode.Set(st.Mode)
			}
		})
	}()
}

// SetFreezeMode switches freeze/restore mode using the detected real backend.
func (a *App) SetFreezeMode(mode string) {
	excls := a.freezeExclusions.Peek()
	st, err := a.freezeProv.SetMode(mode, excls)
	a.freezeStatus.Set(st)
	if err != nil {
		a.showNotice(LogWarn, err.Error())
		return
	}
	a.freezeMode.Set(st.Mode)
	switch mode {
	case "frozen":
		if st.Backend == freeze.BackendWorkspace && st.SnapshotCount == 0 {
			a.showNotice(LogInfo, "已设为冻结模式；请添加目录并点击“创建基准快照”")
			return
		}
		if st.NeedsReboot {
			a.showNotice(LogOK, "已启用冻结保护，重启后生效")
		} else {
			a.showNotice(LogOK, "已开启还原保护")
		}
		a.appendLog("冰点还原", LogOK, st.BackendLabel, "已开启还原保护")
	case "once":
		a.showNotice(LogInfo, "已设为下次启动临时跳过还原")
		a.appendLog("冰点还原", LogInfo, st.BackendLabel, "下次启动将临时解冻")
	default:
		a.showNotice(LogInfo, "已解除还原保护")
		a.appendLog("冰点还原", LogInfo, st.BackendLabel, "已切换为持续解冻")
	}
}

// AddFreezeDir appends a directory path to the workspace snapshot protection list.
func (a *App) AddFreezeDir(custom string) {
	p := strings.TrimSpace(custom)
	if p == "" {
		p = strings.TrimSpace(a.freezeNewDir.Peek())
	}
	if p == "" {
		a.showNotice(LogWarn, "请输入需要保护的目录路径")
		return
	}
	cur := slices.Clone(a.freezeDirs.Peek())
	for _, d := range cur {
		if strings.EqualFold(d, p) {
			a.showNotice(LogInfo, "该目录已在受保护列表中")
			return
		}
	}
	cur = append(cur, p)
	if err := a.freezeProv.SetProtectedDirs(cur); err != nil {
		a.showNotice(LogWarn, err.Error())
		return
	}
	a.freezeDirs.Set(cur)
	if custom == "" {
		a.freezeNewDir.Set("")
	}
	a.freezeStatus.Set(a.freezeProv.Detect())
	a.showNotice(LogOK, "已添加受保护目录："+p)
}

// RemoveFreezeDir removes a directory from the workspace snapshot protection list.
func (a *App) RemoveFreezeDir(path string) {
	cur := a.freezeDirs.Peek()
	var next []string
	for _, d := range cur {
		if d != path {
			next = append(next, d)
		}
	}
	if next == nil {
		next = []string{}
	}
	_ = a.freezeProv.SetProtectedDirs(next)
	a.freezeDirs.Set(next)
	a.freezeStatus.Set(a.freezeProv.Detect())
	a.showNotice(LogInfo, "已移除受保护目录")
}

// CreateFreezeSnapshot captures the current baseline of all protected workspace directories.
func (a *App) CreateFreezeSnapshot() {
	if a.freezeBusy.Peek() {
		return
	}
	a.freezeBusy.Set(true)
	go func() {
		info, err := a.freezeProv.CreateSnapshot()
		st := a.freezeProv.Detect()
		a.post(func() {
			a.freezeBusy.Set(false)
			a.freezeStatus.Set(st)
			a.freezeMode.Set(st.Mode)
			if err != nil {
				a.showNotice(LogWarn, err.Error())
				return
			}
			msg := fmt.Sprintf("已创建基准快照：%d 个文件（%s）", info.FileCount, cleaner.FormatBytes(info.TotalSize))
			a.appendLog("冰点还原", LogOK, "工作区快照", msg)
			a.showNotice(LogOK, msg)
		})
	}()
}

// ConfirmRestoreFreezeSnapshot restores all protected workspace directories back to the baseline.
func (a *App) ConfirmRestoreFreezeSnapshot() {
	a.freezeRestoreConfirm.Set(false)
	if a.freezeBusy.Peek() {
		return
	}
	a.freezeBusy.Set(true)
	go func() {
		res, err := a.freezeProv.RestoreSnapshot()
		st := a.freezeProv.Detect()
		a.post(func() {
			a.freezeBusy.Set(false)
			a.freezeStatus.Set(st)
			if err != nil {
				a.showNotice(LogWarn, err.Error())
				return
			}
			msg := fmt.Sprintf("已还原至基准：恢复 %d 个文件，移除 %d 个新增文件", res.RestoredFiles, res.RemovedFiles)
			a.appendLog("冰点还原", LogOK, "工作区快照", msg)
			a.showNotice(LogOK, msg)
		})
	}()
}

// AddFreezeExclusion adds a directory path to the freeze exclusion list and persists it.
func (a *App) AddFreezeExclusion() {
	p := strings.TrimSpace(a.freezeNewExclusion.Peek())
	if p == "" {
		a.showNotice(LogWarn, "请输入需要排除的目录路径")
		return
	}
	cur := slices.Clone(a.freezeExclusions.Peek())
	for _, ex := range cur {
		if strings.EqualFold(ex, p) {
			a.showNotice(LogInfo, "该目录已在排除列表中")
			return
		}
	}
	cur = append(cur, p)
	_ = a.freezeProv.SetExclusions(cur)
	a.freezeExclusions.Set(cur)
	a.freezeNewExclusion.Set("")
	a.freezeStatus.Set(a.freezeProv.Detect())
	a.showNotice(LogOK, "已添加排除目录并保存")
}

// RemoveFreezeExclusion deletes a directory path from the freeze exclusion list.
func (a *App) RemoveFreezeExclusion(path string) {
	cur := a.freezeExclusions.Peek()
	var next []string
	for _, ex := range cur {
		if ex != path {
			next = append(next, ex)
		}
	}
	if next == nil {
		next = []string{}
	}
	_ = a.freezeProv.SetExclusions(next)
	a.freezeExclusions.Set(next)
	a.freezeStatus.Set(a.freezeProv.Detect())
	a.showNotice(LogInfo, "已移除排除目录")
}

// ExportFreezeScript saves the platform cert-free deployment script (UWF/VHDX on Windows, overlayroot on Linux).
func (a *App) ExportFreezeScript() {
	name, content := a.freezeProv.ExportSetupScript(a.freezeExclusions.Peek())
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "导出整盘还原部署脚本",
			DefaultPath: name,
		})
		if err != nil || path == "" {
			return
		}
		if wErr := os.WriteFile(path, []byte(content), 0o644); wErr != nil {
			a.post(func() { a.showNotice(LogErr, "导出脚本失败："+wErr.Error()) })
			return
		}
		a.post(func() {
			a.appendLog("冰点还原", LogOK, path, "已导出整盘还原部署脚本")
			a.showNotice(LogOK, "已导出部署脚本至："+path)
		})
	}()
}

func (a *App) ClearLogs() {
	a.logs.Set([]LogEntry{})
	saveLogs(a.logsPath, []LogEntry{})
	a.showNotice(LogInfo, "已清空操作日志")
}

// ExportLogs opens a native save dialog and writes the local log history as UTF-8 text.
func (a *App) ExportLogs() {
	logs := a.logs.Peek()
	if len(logs) == 0 {
		a.showNotice(LogInfo, "当前没有可导出的日志")
		return
	}
	defaultName := "LanDevices-logs-" + time.Now().Format("20060102-150405") + ".txt"
	content := formatLogsExport(a.hostInfo.Peek(), logs)
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "导出本机运维日志",
			DefaultPath: defaultName,
			Filters:     []mygo.FileFilter{{Name: "文本日志", Extensions: []string{"txt", "log"}}},
		})
		if err != nil || path == "" {
			return
		}
		if wErr := os.WriteFile(path, []byte(content), 0o600); wErr != nil {
			a.post(func() { a.showNotice(LogErr, "导出日志失败："+wErr.Error()) })
			return
		}
		a.post(func() { a.showNotice(LogOK, "已导出日志至："+path) })
	}()
}

// ExportSoftware opens a native save dialog and writes the installed software inventory as CSV.
func (a *App) ExportSoftware() {
	items := a.softwareItems.Peek()
	if len(items) == 0 {
		a.showNotice(LogInfo, "请先刷新已安装软件清单")
		return
	}
	defaultName := "LanDevices-software-" + time.Now().Format("20060102") + ".csv"
	data, err := formatSoftwareCSV(items)
	if err != nil {
		a.showNotice(LogErr, "生成软件清单失败："+err.Error())
		return
	}
	go func() {
		path, dErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "导出已安装软件清单",
			DefaultPath: defaultName,
			Filters:     []mygo.FileFilter{{Name: "CSV 表格", Extensions: []string{"csv"}}},
		})
		if dErr != nil || path == "" {
			return
		}
		if wErr := os.WriteFile(path, data, 0o600); wErr != nil {
			a.post(func() { a.showNotice(LogErr, "导出软件清单失败："+wErr.Error()) })
			return
		}
		a.post(func() { a.showNotice(LogOK, "已导出软件清单至："+path) })
	}()
}

// Navigate switches the active page cleanly (used by system tray actions).
func (a *App) Navigate(page string) {
	a.dockMenu.Set("")
	a.activePage.Set(page)
	if page == PageAntivirus {
		a.EnsureAVStatus()
	}
	if a.winActions.BringToFront != nil {
		a.winActions.BringToFront()
	}
}

// CloseToTray reports whether clicking the window close button should hide to the system tray.
func (a *App) CloseToTray() bool {
	return a.closeToTray.Peek()
}

// SetCloseToTray persists the close-to-tray preference.
func (a *App) SetCloseToTray() {
	a.persistUIPrefs()
	if a.closeToTray.Peek() {
		a.showNotice(LogInfo, "关闭主窗口时将最小化到系统托盘常驻")
	} else {
		a.showNotice(LogInfo, "关闭主窗口时将直接退出程序")
	}
}

// SetAutostart toggles OS login autostart for the desktop client.
func (a *App) SetAutostart() {
	want := a.autostartOn.Peek()
	if err := a.sysOps.SetAutostart(want); err != nil {
		a.autostartOn.Set(!want)
		a.showNotice(LogWarn, err.Error())
		return
	}
	if want {
		a.appendLog("系统", LogOK, a.hostInfo.Peek().Hostname, "已开启开机自动启动")
		a.showNotice(LogOK, "已开启开机自启")
	} else {
		a.appendLog("系统", LogInfo, a.hostInfo.Peek().Hostname, "已关闭开机自动启动")
		a.showNotice(LogInfo, "已关闭开机自启")
	}
}

// EnsureDevTabData lazily loads real startup items or software inventory when those tabs open.
func (a *App) EnsureDevTabData(tab string) {
	switch tab {
	case "启动项管理":
		if !a.startupLoaded {
			a.startupLoaded = true
			a.RefreshStartupItems()
		}
	case "已安装软件":
		if !a.softwareLoaded {
			a.softwareLoaded = true
			a.RefreshSoftware()
		}
	}
}

// RefreshStartupItems reads real login startup entries from the OS.
func (a *App) RefreshStartupItems() {
	go func() {
		items, err := a.sysOps.ListStartupItems()
		a.post(func() {
			if err != nil {
				a.showNotice(LogWarn, "读取启动项失败："+err.Error())
				return
			}
			if items == nil {
				items = []sysops.StartupItem{}
			}
			a.startupItems.Set(items)
		})
	}()
}

// ToggleStartupItem enables or disables a writable user-scope login startup entry.
func (a *App) ToggleStartupItem(item sysops.StartupItem, enabled bool) {
	if err := a.sysOps.SetStartupEnabled(item, enabled); err != nil {
		a.showNotice(LogWarn, err.Error())
		a.RefreshStartupItems()
		return
	}
	action := "已禁用启动项："
	if enabled {
		action = "已启用启动项："
	}
	a.appendLog("运维", LogInfo, item.Name, action+item.Name)
	a.showNotice(LogOK, action+item.Name)
	a.RefreshStartupItems()
}

// RefreshSoftware reads the installed software inventory from the OS.
func (a *App) RefreshSoftware() {
	go func() {
		items, err := a.sysOps.ListSoftware()
		a.post(func() {
			if err != nil {
				a.showNotice(LogWarn, "读取软件清单失败："+err.Error())
				return
			}
			if items == nil {
				items = []sysops.SoftwareItem{}
			}
			a.softwareItems.Set(items)
		})
	}()
}

// RequestKillProcess opens the confirmation dialog before ending a process.
func (a *App) RequestKillProcess(pid int, name string) {
	if sysops.IsProtectedProcess(pid, name) {
		a.showNotice(LogWarn, "系统关键进程或客户端自身受保护，无法结束")
		return
	}
	a.killTargetPID.Set(pid)
	a.killTargetName.Set(name)
	a.killConfirmOpen.Set(true)
}

// ConfirmKillProcess terminates the confirmed process and refreshes host telemetry.
func (a *App) ConfirmKillProcess() {
	pid := a.killTargetPID.Peek()
	name := a.killTargetName.Peek()
	a.killConfirmOpen.Set(false)
	if pid <= 0 {
		return
	}
	if err := a.sysOps.KillProcess(pid, name); err != nil {
		a.showNotice(LogWarn, err.Error())
		return
	}
	a.appendLog("运维", LogWarn, fmt.Sprintf("%s (%d)", name, pid), "已结束进程")
	a.showNotice(LogOK, fmt.Sprintf("已结束进程 %s（PID %d）", name, pid))
	a.RefreshHostInfo()
}

func (a *App) applyThemeTo(ctx *ui.Context, transparentRoot bool) {
	if ctx == nil {
		return
	}
	light, dark := a.curLightTheme, a.curDarkTheme
	if transparentRoot {
		light, dark = a.curUSBLight, a.curUSBDark
	}
	switch a.themeMode.Peek() {
	case "浅色":
		ctx.SetTheme(light)
	case "深色":
		ctx.SetTheme(dark)
	default:
		ctx.SetThemes(light, dark)
	}
}

func (a *App) applyViewTheme() {
	a.applyThemeTo(a.ctx, false)
	a.applyThemeTo(a.usbCtx, true)
}

func (a *App) persistUIPrefs() {
	_ = saveUIPrefs(a.prefsPath, uiPrefs{
		ThemeMode:         a.themeMode.Peek(),
		AccentID:          a.accentID.Peek(),
		CustomHex:         a.customAccentHex.Peek(),
		CloseToTray:       boolPtr(a.closeToTray.Peek()),
		SoundEnabled:      boolPtr(a.soundEnabled.Peek()),
		SoundVolume:       floatPtr(a.soundVolume.Peek()),
		AutoScan:          boolPtr(a.autoScan.Peek()),
		ScheduleMode:      a.scheduleMode.Peek(),
		ScheduleAutoClean: boolPtr(a.scheduleAutoClean.Peek()),
		LastScheduleAt:    a.lastScheduleAt,
	})
}

func (a *App) checkScheduledMaintenance() {
	mode := a.scheduleMode.Peek()
	var interval time.Duration
	switch mode {
	case "每天":
		interval = 24 * time.Hour
	case "每周":
		interval = 7 * 24 * time.Hour
	default:
		return
	}
	now := time.Now()
	if a.lastScheduleAt > 0 && now.Sub(time.Unix(a.lastScheduleAt, 0)) < interval {
		return
	}
	a.lastScheduleAt = now.Unix()
	a.post(func() {
		a.persistUIPrefs()
		a.appendLog("运维", LogInfo, a.hostInfo.Peek().Hostname, "已触发定时巡检（"+mode+"）")
		a.StartScan()
		a.notifyAlert("sched-scan", "定时巡检提醒", "已完成例行安全体检，可打开阑山设备查看详情。")
	})
}

// ExportDiagnosticZip bundles system info, firewall, startup items, software, ports, services, policies, and logs into one ZIP.
func (a *App) ExportDiagnosticZip() {
	defaultName := "LanDevices-diag-" + time.Now().Format("20060102-150405") + ".zip"
	info := a.hostInfo.Peek()
	logs := a.logs.Peek()
	policies := a.policies.Peek()
	go func() {
		fw := a.sysOps.CheckFirewall()
		startup, _ := a.sysOps.ListStartupItems()
		software, _ := a.sysOps.ListSoftware()
		ports, _ := sysops.ListListeningPorts()
		svcs := sysops.ListKeyServices()
		blob, err := buildDiagnosticZip(info, fw, startup, software, ports, svcs, logs, policies)
		if err != nil {
			a.post(func() { a.showNotice(LogErr, "生成诊断包失败："+err.Error()) })
			return
		}
		path, dErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "导出设备运维诊断包",
			DefaultPath: defaultName,
			Filters:     []mygo.FileFilter{{Name: "ZIP 诊断包", Extensions: []string{"zip"}}},
		})
		if dErr != nil || path == "" {
			return
		}
		if wErr := os.WriteFile(path, blob, 0o600); wErr != nil {
			a.post(func() { a.showNotice(LogErr, "保存诊断包失败："+wErr.Error()) })
			return
		}
		a.post(func() {
			a.appendLog("运维", LogOK, path, "已导出设备运维诊断包")
			a.showNotice(LogOK, "已导出诊断包至："+path)
		})
	}()
}

// EnsureNetDiagTab lazily populates listening ports or service status when those tabs open.
func (a *App) EnsureNetDiagTab(tab string) {
	switch tab {
	case "监听端口":
		if !a.portsLoaded {
			a.portsLoaded = true
			a.RefreshListeningPorts()
		}
	case "关键服务":
		if !a.svcsLoaded {
			a.svcsLoaded = true
			a.RefreshKeyServices()
		}
	}
}

// RunNetworkDiag executes live DNS, public connectivity, and server reachability checks.
func (a *App) RunNetworkDiag() {
	if a.netChecking.Peek() {
		return
	}
	a.netChecking.Set(true)
	srvURL := a.effectiveP2PServerURL()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		checks := sysops.RunNetworkDiag(ctx, srvURL)
		a.post(func() {
			a.netChecks.Set(checks)
			a.netChecking.Set(false)
			a.netLastCheckAt.Set(time.Now().Format("15:04:05"))
			a.appendLog("运维", LogInfo, a.hostInfo.Peek().Hostname, fmt.Sprintf("完成网络连通诊断（%d 项）", len(checks)))
			a.showNotice(LogOK, "网络连通诊断已完成")
		})
	}()
}

// RefreshListeningPorts enumerates active TCP/UDP listeners.
func (a *App) RefreshListeningPorts() {
	go func() {
		ports, err := sysops.ListListeningPorts()
		a.post(func() {
			if err != nil {
				a.showNotice(LogWarn, "读取监听端口失败："+err.Error())
				return
			}
			if ports == nil {
				ports = []sysops.ListeningPort{}
			}
			a.netPorts.Set(ports)
		})
	}()
}

// RefreshKeyServices refreshes status for key background OS services.
func (a *App) RefreshKeyServices() {
	go func() {
		svcs := sysops.ListKeyServices()
		a.post(func() {
			if svcs == nil {
				svcs = []sysops.ServiceStatus{}
			}
			a.netServices.Set(svcs)
		})
	}()
}

// SendRemoteClipboard sends the local system clipboard text to the connected remote peer.
func (a *App) SendRemoteClipboard() {
	if !a.rcConnected.Peek() {
		return
	}
	text := mygo.Clipboard.ReadText()
	if strings.TrimSpace(text) == "" {
		a.showNotice(LogInfo, "当前本机剪贴板为空")
		return
	}
	go func() {
		if err := a.remoteClient.SendClipboard(text); err != nil {
			a.post(func() { a.showNotice(LogWarn, "同步剪贴板失败："+err.Error()) })
			return
		}
		a.post(func() { a.showNotice(LogOK, "已发送本机剪贴板至对端") })
	}()
}

// SendRemoteFileDialog opens the native file picker and transfers the selected file over the encrypted session.
func (a *App) SendRemoteFileDialog() {
	if !a.rcConnected.Peek() {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "选择要发送到对端的文件",
		})
		if err != nil || len(paths) == 0 {
			return
		}
		name, sErr := a.remoteClient.SendFile(paths[0], nil)
		a.post(func() {
			if sErr != nil {
				a.showNotice(LogWarn, "发送文件失败："+sErr.Error())
				return
			}
			a.appendLog("远控", LogOK, name, "已发送文件至对端")
			a.showNotice(LogOK, "已发送文件："+name)
		})
	}()
}

func (a *App) rebuildAndApplyThemes(id, customHex string) {
	a.curLightTheme, a.curDarkTheme, a.curUSBLight, a.curUSBDark = buildThemePair(id, customHex)
	a.accentID.Set(id)
	a.customAccentHex.Set(customHex)
	a.applyViewTheme()
	a.persistUIPrefs()
}

// SelectAccentPreset switches to one of the built-in theme color presets live.
func (a *App) SelectAccentPreset(id string) {
	p := findAccentPreset(id)
	a.accentInput.Set(p.LightHex)
	a.rebuildAndApplyThemes(p.ID, "")
	a.showNotice(LogInfo, "已切换主题色："+p.Name)
}

// ApplyCustomAccent validates and applies a user-entered "#RRGGBB" theme color live.
func (a *App) ApplyCustomAccent() {
	norm, _, _, _, err := normalizeHexColor(a.accentInput.Peek())
	if err != nil {
		a.showNotice(LogWarn, err.Error())
		return
	}
	a.accentInput.Set(norm)
	a.rebuildAndApplyThemes("custom", norm)
	a.showNotice(LogOK, "已应用自定义主题色："+norm)
}

// SyncThemeSource applies the persisted theme mode to the host OS window theme source.
func (a *App) SyncThemeSource() {
	switch a.themeMode.Peek() {
	case "浅色":
		a.darkIconState.Set(false)
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "深色":
		a.darkIconState.Set(true)
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (a *App) SetThemeMode(mode string) {
	a.themeMode.Set(mode)
	a.SyncThemeSource()
	a.applyViewTheme()
	a.persistUIPrefs()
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
	a.persistUIPrefs()
}

// ToggleRemoteHost starts or stops the built-in QUIC direct remote desktop server.
func (a *App) ToggleRemoteHost() {
	if a.rcHostRunning.Peek() {
		a.StopRemoteHost()
		return
	}
	a.StartRemoteHost()
}

// StartRemoteHost starts listening on the configured UDP/QUIC port (no relay server).
func (a *App) StartRemoteHost() {
	port := strings.TrimSpace(a.rcHostPort.Peek())
	if port == "" {
		port = "52888"
		a.rcHostPort.Set(port)
	}
	listenAddr := ":" + port
	if strings.Contains(port, ":") {
		listenAddr = port
	}
	info, err := a.remoteHost.Start(remote.HostOptions{
		Addr:         listenAddr,
		Password:     a.rcHostPassword.Peek(),
		FPS:          int(a.rcHostFPS.Peek()),
		JPEGQuality:  int(a.rcHostQuality.Peek()),
		MaxWidth:     1280,
		AllowControl: a.rcHostAllowCtl.Peek(),
		OnEvent: func(msg string) {
			a.post(func() {
				hi := a.remoteHost.Info()
				a.rcHostPeer.Set(hi.PeerAddr)
				a.rcHostFrames.Set(hi.FramesSent)
				a.appendLog("远控", LogInfo, a.hostInfo.Peek().Hostname, msg)
				a.showNotice(LogInfo, msg)
			})
		},
	})
	if err != nil {
		a.rcErrorMsg.Set(err.Error())
		a.showNotice(LogWarn, err.Error())
		return
	}
	a.rcErrorMsg.Set("")
	a.rcHostRunning.Set(true)
	a.rcHostAddr.Set(info.ListenAddr)
	a.rcHostPassword.Set(info.Password)
	a.rcHostFP.Set(info.Fingerprint)
	a.rcHostPeer.Set("")
	a.appendLog("远控", LogOK, a.hostInfo.Peek().Hostname, "已开启本机远程协助（端口 "+port+"）")
	a.showNotice(LogOK, "已开启本机远程协助，等待连接")
}

// StopRemoteHost closes the built-in listener and any active viewer session.
func (a *App) StopRemoteHost() {
	a.remoteHost.Stop()
	a.rcHostRunning.Set(false)
	a.rcHostAddr.Set("")
	a.rcHostPeer.Set("")
	a.appendLog("远控", LogInfo, a.hostInfo.Peek().Hostname, "已停止本机远程协助")
	a.showNotice(LogInfo, "已停止本机远程协助")
}

// RotateRemotePassword generates a new 6-char access code and applies it to the running host.
func (a *App) RotateRemotePassword() {
	pwd, err := remote.GeneratePassword()
	if err != nil {
		a.showNotice(LogErr, err.Error())
		return
	}
	a.rcHostPassword.Set(pwd)
	if a.rcHostRunning.Peek() {
		if err := a.remoteHost.SetPassword(pwd); err != nil {
			a.showNotice(LogErr, err.Error())
			return
		}
	}
	a.showNotice(LogInfo, "已刷新本机访问验证码")
}

// SetRemoteAllowControl toggles incoming mouse/keyboard injection live.
func (a *App) SetRemoteAllowControl() {
	a.remoteHost.SetAllowControl(a.rcHostAllowCtl.Peek())
}

// ConnectRemote dials another LanDevices host directly over QUIC + TLS 1.3 (no relay).
func (a *App) ConnectRemote() {
	addr := strings.TrimSpace(a.rcTargetAddr.Peek())
	pwd := strings.TrimSpace(a.rcTargetPwd.Peek())
	fp := strings.TrimSpace(a.rcTargetFP.Peek())
	norm, _, _, err := remote.ValidateDirectAddress(addr)
	if err != nil {
		a.rcErrorMsg.Set(err.Error())
		a.showNotice(LogWarn, err.Error())
		return
	}
	if err := remote.ValidateConnectionPassword(pwd); err != nil {
		a.rcErrorMsg.Set(err.Error())
		a.showNotice(LogWarn, err.Error())
		return
	}

	a.rcTargetAddr.Set(norm)
	a.rcErrorMsg.Set("")
	a.rcConnecting.Set(true)
	hostName := a.hostInfo.Peek().Hostname

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		stats, cErr := a.remoteClient.Connect(ctx, norm, pwd, fp, hostName, remote.ClientCallbacks{
			OnFrame: func(img *image.RGBA) {
				a.post(func() {
					a.rcFrame.Set(ui.NewBitmap(img))
				})
			},
			OnStats: func(st remote.ClientStats) {
				a.post(func() {
					a.rcStats.Set(st)
				})
			},
			OnDisconnect: func(dErr error) {
				a.post(func() {
					a.rcConnected.Set(false)
					a.rcConnecting.Set(false)
					a.rcFrame.Set(nil)
					msg := "远程会话已断开"
					if dErr != nil {
						msg = "远程会话已断开：" + dErr.Error()
					}
					a.rcErrorMsg.Set(msg)
					a.showNotice(LogInfo, "远程会话已断开")
				})
			},
			OnClipboard: func(text string) {
				mygo.Clipboard.WriteText(text)
				a.post(func() { a.showNotice(LogInfo, "已同步对端剪贴板内容") })
			},
			OnFileReceived: func(name, saved string) {
				a.post(func() {
					a.appendLog("远控", LogOK, name, "已接收文件："+saved)
					a.showNotice(LogOK, "已接收文件："+name)
					a.notifyAlert("recv-"+name, "收到远程文件", name+" 已保存至下载目录")
				})
			},
			OnFileAck: func(name string, ok bool, errMsg string) {
				a.post(func() {
					if ok {
						a.showNotice(LogOK, "对端已校验接收："+name)
					} else {
						a.showNotice(LogWarn, "对端接收失败："+errMsg)
					}
				})
			},
		})
		a.post(func() {
			a.rcConnecting.Set(false)
			if cErr != nil {
				a.rcConnected.Set(false)
				a.rcErrorMsg.Set(cErr.Error())
				a.showNotice(LogErr, cErr.Error())
				return
			}
			a.rcStats.Set(stats)
			a.rcConnected.Set(true)
			a.rcTargetFP.Set(stats.PeerFingerprint)
			a.recordRemoteHistory(norm, stats.PeerFingerprint, stats.HostName)
			a.appendLog("远控", LogOK, norm, "已建立远程协助连接")
			a.showNotice(LogOK, "已连接 "+stats.HostName+"（"+norm+"）")
		})
	}()
}

func (a *App) recordRemoteHistory(addr, fp, hostName string) {
	cur := a.rcHistory.Peek()
	next := make([]RemoteHistoryEntry, 0, len(cur)+1)
	next = append(next, RemoteHistoryEntry{
		Addr:        addr,
		Fingerprint: fp,
		HostName:    hostName,
		LastAt:      time.Now().Format("01-02 15:04"),
	})
	for _, e := range cur {
		if strings.EqualFold(e.Addr, addr) {
			continue
		}
		next = append(next, e)
		if len(next) >= 8 {
			break
		}
	}
	a.rcHistory.Set(next)
	_ = saveRemoteHistory(a.rcHistoryPath, next)
}

// ApplyRemoteHistory populates the remote connect form from a saved history entry.
func (a *App) ApplyRemoteHistory(e RemoteHistoryEntry) {
	a.rcTargetAddr.Set(e.Addr)
	a.rcTargetFP.Set(e.Fingerprint)
	a.rcErrorMsg.Set("")
	a.showNotice(LogInfo, "已填入历史设备："+e.Addr+"，请输入验证码连接")
}

// RemoveRemoteHistory deletes a saved entry from the recent connection history.
func (a *App) RemoveRemoteHistory(addr string) {
	cur := a.rcHistory.Peek()
	var next []RemoteHistoryEntry
	for _, e := range cur {
		if !strings.EqualFold(e.Addr, addr) {
			next = append(next, e)
		}
	}
	if next == nil {
		next = []RemoteHistoryEntry{}
	}
	a.rcHistory.Set(next)
	_ = saveRemoteHistory(a.rcHistoryPath, next)
}

func (a *App) localRemoteBundle() string {
	ep := a.localDirectEndpoint()
	pwd := a.rcHostPassword.Peek()
	fp := a.rcHostFP.Peek()
	if fp != "" {
		return fmt.Sprintf("直连地址：%s\n访问验证码：%s\n设备指纹：%s", ep, pwd, fp)
	}
	return fmt.Sprintf("直连地址：%s\n访问验证码：%s", ep, pwd)
}

func (a *App) effectiveP2PServerURL() string {
	if u := strings.TrimSpace(a.p2pServerURL.Peek()); u != "" {
		return u
	}
	return strings.TrimSpace(a.agentServerURL.Peek())
}

func (a *App) persistP2PPrefs() {
	_ = p2p.SavePrefs(a.p2pPrefsPath, p2p.Prefs{
		DeviceID:    a.p2pDeviceID,
		ServerURL:   strings.TrimSpace(a.p2pServerURL.Peek()),
		STUNServer:  strings.TrimSpace(a.p2pSTUNServer.Peek()),
		AllowRemote: a.p2pAllowRemote.Peek(),
	})
}

// StartP2PDiscovery connects to the same-account device discovery & P2P signaling channel.
func (a *App) StartP2PDiscovery() {
	if a.p2pManager == nil {
		return
	}
	if auth.State(a.authState.Peek()) != auth.StateSignedIn {
		a.p2pStatusMsg.Set("请先登录灵方账号")
		a.showNotice(LogWarn, "请先登录灵方账号后再启用同账号设备发现")
		return
	}
	srvURL := a.effectiveP2PServerURL()
	if srvURL == "" {
		a.p2pStatusMsg.Set("请先填写设备发现服务地址")
		a.showNotice(LogWarn, "请先填写设备发现服务地址")
		return
	}
	a.persistP2PPrefs()
	info := a.hostInfo.Peek()
	name := strings.TrimSpace(a.deviceAlias.Peek())
	if name == "" {
		name = info.Hostname
	}
	a.p2pManager.Start(p2p.Config{
		ServerURL:   srvURL,
		STUNServer:  strings.TrimSpace(a.p2pSTUNServer.Peek()),
		DeviceID:    a.p2pDeviceID,
		DeviceName:  name,
		OS:          info.OS,
		Arch:        info.Arch,
		AppVersion:  "0.1.0",
		AllowRemote: a.p2pAllowRemote.Peek(),
	})
}

// ApplyP2PAllowRemote persists and propagates whether same-account peers may connect directly.
func (a *App) ApplyP2PAllowRemote() {
	allow := a.p2pAllowRemote.Peek()
	a.persistP2PPrefs()
	if a.p2pManager != nil {
		a.p2pManager.UpdateAllowRemote(allow)
	}
	if allow {
		a.showNotice(LogOK, "已允许同账号设备发现并直连本机")
	} else {
		a.showNotice(LogInfo, "已关闭同账号免密直连")
	}
}

// RefreshP2PPeers asks the signaling channel for an updated peer list.
func (a *App) RefreshP2PPeers() {
	if a.p2pManager == nil || !a.p2pManager.Connected() {
		a.StartP2PDiscovery()
		return
	}
	a.p2pManager.RefreshPeers()
	a.showNotice(LogInfo, "正在刷新同账号在线设备")
}

// ConnectP2PPeer initiates simultaneous UDP hole punching and connects to a peer under the same account.
func (a *App) ConnectP2PPeer(peer p2p.PeerDevice) {
	if a.p2pManager == nil || !a.p2pManager.Connected() {
		a.showNotice(LogWarn, "尚未接入设备发现服务")
		return
	}
	if !peer.AllowRemote {
		a.showNotice(LogWarn, peer.DeviceName+" 未开启同账号直连")
		return
	}
	if a.p2pDialingID.Peek() != "" || a.rcConnecting.Peek() {
		return
	}
	a.rcErrorMsg.Set("")
	a.rcConnecting.Set(true)
	a.p2pDialingID.Set(peer.DeviceID)
	hostName := a.hostInfo.Peek().Hostname

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
		defer cancel()
		stats, modeLabel, cErr := a.p2pManager.DialPeer(ctx, peer.DeviceID, a.remoteClient, hostName, remote.ClientCallbacks{
			OnFrame: func(img *image.RGBA) {
				a.post(func() {
					a.rcFrame.Set(ui.NewBitmap(img))
				})
			},
			OnStats: func(st remote.ClientStats) {
				a.post(func() {
					a.rcStats.Set(st)
				})
			},
			OnDisconnect: func(dErr error) {
				a.post(func() {
					a.rcConnected.Set(false)
					a.rcConnecting.Set(false)
					a.rcConnMode.Set("")
					a.rcFrame.Set(nil)
					msg := "远程会话已断开"
					if dErr != nil {
						msg = "远程会话已断开：" + dErr.Error()
					}
					a.rcErrorMsg.Set(msg)
					a.showNotice(LogInfo, "远程会话已断开")
				})
			},
			OnClipboard: func(text string) {
				mygo.Clipboard.WriteText(text)
				a.post(func() { a.showNotice(LogInfo, "已同步对端剪贴板内容") })
			},
			OnFileReceived: func(name, saved string) {
				a.post(func() {
					a.appendLog("远控", LogOK, name, "已接收文件："+saved)
					a.showNotice(LogOK, "已接收文件："+name)
					a.notifyAlert("recv-"+name, "收到远程文件", name+" 已保存至下载目录")
				})
			},
			OnFileAck: func(name string, ok bool, errMsg string) {
				a.post(func() {
					if ok {
						a.showNotice(LogOK, "对端已校验接收："+name)
					} else {
						a.showNotice(LogWarn, "对端接收失败："+errMsg)
					}
				})
			},
		})
		a.post(func() {
			a.rcConnecting.Set(false)
			a.p2pDialingID.Set("")
			if cErr != nil {
				a.rcConnected.Set(false)
				a.rcErrorMsg.Set(cErr.Error())
				a.showNotice(LogWarn, cErr.Error())
				return
			}
			a.rcStats.Set(stats)
			a.rcConnMode.Set(modeLabel)
			a.rcConnected.Set(true)
			a.appendLog("远控", LogOK, peer.DeviceName, "已通过"+modeLabel+"建立同账号远控连接")
			a.showNotice(LogOK, "已连接 "+peer.DeviceName+"（"+modeLabel+"）")
		})
	}()
}

func p2pPeersEqual(a, b []p2p.PeerDevice) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].DeviceID != b[i].DeviceID ||
			a[i].DeviceName != b[i].DeviceName ||
			a[i].OS != b[i].OS ||
			a[i].Arch != b[i].Arch ||
			a[i].AllowRemote != b[i].AllowRemote ||
			a[i].PublicIP != b[i].PublicIP ||
			!slices.Equal(a[i].LANAddrs, b[i].LANAddrs) {
			return false
		}
	}
	return true
}

// DisconnectRemote closes the active in-app remote viewing session.
func (a *App) DisconnectRemote() {
	a.remoteClient.Disconnect()
	a.rcConnected.Set(false)
	a.rcConnecting.Set(false)
	a.rcConnMode.Set("")
	a.rcFrame.Set(nil)
	a.showNotice(LogInfo, "已断开远程连接")
}

// SendRemoteInput forwards a normalized pointer/keyboard event when remote control is enabled.
func (a *App) SendRemoteInput(ev remote.InputEvent) {
	if !a.rcConnected.Peek() || !a.rcSendControl.Peek() {
		return
	}
	go func() {
		_ = a.remoteClient.SendInput(ev)
	}()
}

// ShutdownRemote releases active background services, remote sessions, and agent tunnels on exit.
func (a *App) ShutdownRemote() {
	if a.cancelPerfLoop != nil {
		a.cancelPerfLoop()
		a.cancelPerfLoop = nil
	}
	if a.cancelSchedLoop != nil {
		a.cancelSchedLoop()
		a.cancelSchedLoop = nil
	}
	if a.agentClient != nil {
		a.agentClient.Stop()
	}
	if a.p2pManager != nil {
		a.p2pManager.Stop()
	}
	if a.usbMonitor != nil {
		a.usbMonitor.Stop()
	}
	a.remoteClient.Disconnect()
	a.remoteHost.Stop()
}

// ApplyLogtoConfig validates and stores Logto OIDC settings.
func (a *App) ApplyLogtoConfig() {
	v, err := a.authProvider.Configure(auth.Config{
		Endpoint:    a.logtoEndpoint.Peek(),
		AppID:       a.logtoAppID.Peek(),
		RedirectURI: a.logtoRedirect.Peek(),
	})
	a.authState.Set(string(a.authProvider.State()))
	if sess, ok := a.authProvider.CurrentSession(); ok {
		a.authUser.Set(sess.User)
	} else {
		a.authUser.Set(auth.User{})
	}
	if err != nil {
		a.logtoDiscovery.Set("")
		a.logtoStatusMsg.Set(err.Error())
		a.showNotice(LogWarn, err.Error())
		return
	}
	a.logtoEndpoint.Set(v.NormalizedEndpoint)
	a.logtoRedirect.Set(v.RedirectURI)
	a.logtoDiscovery.Set(v.DiscoveryURL)
	a.logtoStatusMsg.Set("已校验：" + v.NormalizedEndpoint)
	a.appendLog("账号", LogOK, a.hostInfo.Peek().Hostname, "已校验并保存认证服务配置")
	a.showNotice(LogOK, "认证服务配置校验通过")
}

// SignInLogto launches the browser account login flow (or cancels if pending).
func (a *App) SignInLogto() {
	if a.cancelAuth != nil {
		a.cancelAuth()
		a.cancelAuth = nil
		a.authState.Set(string(auth.StateSignedOut))
		a.logtoStatusMsg.Set("已取消登录")
		a.showNotice(LogInfo, "已取消登录")
		return
	}
	if _, err := a.authProvider.Configure(auth.Config{
		Endpoint:    a.logtoEndpoint.Peek(),
		AppID:       a.logtoAppID.Peek(),
		RedirectURI: a.logtoRedirect.Peek(),
	}); err != nil {
		a.authState.Set(string(a.authProvider.State()))
		a.logtoStatusMsg.Set(err.Error())
		a.showNotice(LogWarn, err.Error())
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.cancelAuth = cancel
	a.authState.Set(string(auth.StateSigningIn))
	a.logtoStatusMsg.Set("已在系统浏览器中打开登录页，完成后会自动返回…")
	a.showNotice(LogInfo, "请在浏览器中完成登录")

	go func() {
		sess, err := a.authProvider.SignIn(ctx)
		a.post(func() {
			a.cancelAuth = nil
			a.authState.Set(string(a.authProvider.State()))
			if err != nil {
				if err == context.Canceled {
					a.logtoStatusMsg.Set("已取消登录")
					return
				}
				a.logtoStatusMsg.Set(err.Error())
				a.appendLog("账号", LogWarn, a.hostInfo.Peek().Hostname, "灵方账号登录失败："+err.Error())
				a.showNotice(LogWarn, err.Error())
				return
			}
			a.authUser.Set(sess.User)
			label := sess.User.Name
			if label == "" {
				label = sess.User.Username
			}
			if label == "" {
				label = sess.User.Email
			}
			if label == "" {
				label = sess.User.ID
			}
			a.logtoStatusMsg.Set("")
			a.appendLog("账号", LogOK, a.hostInfo.Peek().Hostname, "已登录灵方账号："+label)
			a.showNotice(LogOK, "欢迎回来，"+label)
			if a.effectiveP2PServerURL() != "" {
				a.StartP2PDiscovery()
			}
		})
	}()
}

// RefreshLogtoSession rotates the refresh token and reloads profile claims.
func (a *App) RefreshLogtoSession() {
	a.logtoStatusMsg.Set("正在刷新账号资料…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		sess, err := a.authProvider.Refresh(ctx)
		a.post(func() {
			if err != nil {
				a.logtoStatusMsg.Set("刷新失败：" + err.Error())
				a.showNotice(LogWarn, "刷新账号资料失败："+err.Error())
				return
			}
			a.authUser.Set(sess.User)
			a.authState.Set(string(auth.StateSignedIn))
			a.logtoStatusMsg.Set("")
			a.showNotice(LogOK, "已刷新账号资料")
		})
	}()
}

// SignOutLogto clears the local session and persisted refresh token cleanly.
func (a *App) SignOutLogto() {
	if a.cancelAuth != nil {
		a.cancelAuth()
		a.cancelAuth = nil
	}
	if err := a.authProvider.SignOut(context.Background()); err != nil {
		a.showNotice(LogErr, err.Error())
		return
	}
	if a.p2pManager != nil {
		a.p2pManager.Stop()
	}
	a.authUser.Set(auth.User{})
	a.authState.Set(string(a.authProvider.State()))
	a.p2pConnected.Set(false)
	a.p2pStatusMsg.Set("")
	a.logtoStatusMsg.Set("")
	a.appendLog("账号", LogInfo, a.hostInfo.Peek().Hostname, "已退出灵方账号")
	a.showNotice(LogInfo, "已退出登录")
}
