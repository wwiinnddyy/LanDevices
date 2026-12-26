package app

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

// Nav pages.
const (
	PageOverview = "overview"
	PageDevices  = "devices"
	PagePolicies = "policies"
	PagePatches  = "patches"
	PageLogs     = "logs"
	PageSettings = "settings"
)

// DeviceStatus represents a managed endpoint's current state.
type DeviceStatus string

const (
	StatusOnline  DeviceStatus = "online"
	StatusWarning DeviceStatus = "warning"
	StatusOffline DeviceStatus = "offline"
	StatusLocked  DeviceStatus = "locked"
)

// Device represents one managed endpoint in the fleet.
// All fields are comparable so slices.Equal works with SignalFunc.
type Device struct {
	ID        string
	Name      string
	Kind      string // desktop, laptop, server, tablet
	Group     string
	IP        string
	OS        string
	Spec      string
	Owner     string
	Status    DeviceStatus
	CPU       float64 // 0..100
	Memory    float64 // 0..100
	Disk      float64 // 0..100
	Heartbeat string
	AlertNote string
	Pending   int
	IsLocal   bool
}

// CheckStatus represents the state of a security check item.
type CheckStatus string

const (
	CheckOK       CheckStatus = "ok"
	CheckIssue    CheckStatus = "issue"
	CheckScanning CheckStatus = "scanning"
	CheckFixed    CheckStatus = "fixed"
)

// CheckItem represents a single item evaluated during the security health scan.
type CheckItem struct {
	ID       string
	Icon     string
	Title    string
	Detail   string
	Status   CheckStatus
	Weight   int // score deduction when in CheckIssue
	FixLabel string
}

// Policy represents a centralized security/control policy rule.
type Policy struct {
	ID       string
	Icon     string
	Category string
	Title    string
	Desc     string
	Scope    string
	Enabled  bool
	Weight   int
}

// PatchState represents the rollout state of a software or patch package.
type PatchState string

const (
	PatchPending   PatchState = "pending"
	PatchDeploying PatchState = "deploying"
	PatchDone      PatchState = "done"
)

// PatchItem represents a managed OS patch or software rollout package.
type PatchItem struct {
	ID       string
	Icon     string
	Name     string
	Version  string
	Severity string // 高危, 重要, 常规
	Detail   string
	Affected int
	State    PatchState
	Progress float64 // 0..1
}

// LogLevel indicates the severity of an audit log entry.
type LogLevel string

const (
	LogInfo LogLevel = "info"
	LogWarn LogLevel = "warn"
	LogOK   LogLevel = "ok"
	LogErr  LogLevel = "err"
)

// LogEntry represents an audit event in the fleet console.
type LogEntry struct {
	ID       string
	Time     string
	Category string // 安全, 设备, 策略, 补丁
	Level    LogLevel
	Target   string
	Message  string
}

func initialDevices() []Device {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "LOCAL-WORKSTATION"
	}
	osLabel := runtime.GOOS + "/" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		osLabel = "Windows (" + runtime.GOARCH + ")"
	} else if runtime.GOOS == "darwin" {
		osLabel = "macOS (" + runtime.GOARCH + ")"
	} else if runtime.GOOS == "linux" {
		osLabel = "Linux (" + runtime.GOARCH + ")"
	}
	return []Device{
		{
			ID:        "dev-local",
			Name:      host,
			Kind:      "desktop",
			Group:     "当前管理机",
			IP:        "127.0.0.1",
			OS:        osLabel,
			Spec:      fmt.Sprintf("%d 核心 · 本机检测", runtime.NumCPU()),
			Owner:     "当前管理员",
			Status:    StatusOnline,
			CPU:       18,
			Memory:    42,
			Disk:      51,
			Heartbeat: "刚刚",
			Pending:   1,
			IsLocal:   true,
		},
		{
			ID:        "dev-a301",
			Name:      "教室-A301-主控台",
			Kind:      "desktop",
			Group:     "教学楼 A",
			IP:        "10.12.30.101",
			OS:        "Windows 11 Pro 24H2",
			Spec:      "i7-13700 · 32 GB",
			Owner:     "信息中心-周航",
			Status:    StatusWarning,
			CPU:       64,
			Memory:    78,
			Disk:      82,
			Heartbeat: "12 秒前",
			AlertNote: "待安装 2 项安全补丁，系统盘剩余偏低",
			Pending:   2,
		},
		{
			ID:        "dev-a302",
			Name:      "教室-A302-交互大屏",
			Kind:      "tablet",
			Group:     "教学楼 A",
			IP:        "10.12.30.102",
			OS:        "Windows 11 IoT Ent",
			Spec:      "i5-12400 · 16 GB",
			Owner:     "信息中心-周航",
			Status:    StatusOnline,
			CPU:       23,
			Memory:    46,
			Disk:      39,
			Heartbeat: "6 秒前",
			Pending:   0,
		},
		{
			ID:        "dev-b205",
			Name:      "财务室-B205-01",
			Kind:      "desktop",
			Group:     "行政办公",
			IP:        "10.12.20.15",
			OS:        "Windows 11 Pro 24H2",
			Spec:      "i5-13500 · 16 GB",
			Owner:     "财务部-林晴",
			Status:    StatusOnline,
			CPU:       29,
			Memory:    54,
			Disk:      61,
			Heartbeat: "9 秒前",
			Pending:   0,
		},
		{
			ID:        "dev-dev01",
			Name:      "研发-MACBOOK-04",
			Kind:      "laptop",
			Group:     "研发中心",
			IP:        "10.12.40.44",
			OS:        "macOS 15.2",
			Spec:      "M3 Pro · 36 GB",
			Owner:     "研发部-陈默",
			Status:    StatusOnline,
			CPU:       41,
			Memory:    68,
			Disk:      57,
			Heartbeat: "4 秒前",
			Pending:   1,
		},
		{
			ID:        "dev-dev02",
			Name:      "研发-LAPTOP-12",
			Kind:      "laptop",
			Group:     "研发中心",
			IP:        "10.12.40.52",
			OS:        "Windows 11 Pro 23H2",
			Spec:      "Ultra 7 · 32 GB",
			Owner:     "研发部-宋宁",
			Status:    StatusWarning,
			CPU:       72,
			Memory:    85,
			Disk:      76,
			Heartbeat: "25 秒前",
			AlertNote: "防火墙入站策略与基线不一致",
			Pending:   2,
		},
		{
			ID:        "dev-srv01",
			Name:      "机房-LAN-NODE-01",
			Kind:      "server",
			Group:     "核心机房",
			IP:        "10.12.1.11",
			OS:        "Ubuntu 24.04 LTS",
			Spec:      "Xeon 32C · 128 GB",
			Owner:     "运维组-许言",
			Status:    StatusOnline,
			CPU:       35,
			Memory:    62,
			Disk:      48,
			Heartbeat: "2 秒前",
			Pending:   1,
		},
		{
			ID:        "dev-srv02",
			Name:      "机房-BACKUP-02",
			Kind:      "server",
			Group:     "核心机房",
			IP:        "10.12.1.12",
			OS:        "Debian 12.8",
			Spec:      "EPYC 16C · 64 GB",
			Owner:     "运维组-许言",
			Status:    StatusOnline,
			CPU:       14,
			Memory:    38,
			Disk:      71,
			Heartbeat: "3 秒前",
			Pending:   0,
		},
		{
			ID:        "dev-lib01",
			Name:      "图书馆-检索终端-03",
			Kind:      "tablet",
			Group:     "公共区域",
			IP:        "10.12.50.18",
			OS:        "Windows 11 IoT Ent",
			Spec:      "i3-12100 · 8 GB",
			Owner:     "物业值班-唐敏",
			Status:    StatusOffline,
			CPU:       0,
			Memory:    0,
			Disk:      44,
			Heartbeat: "3 小时前",
			AlertNote: "长时间未上报心跳，请检查供电与网线",
			Pending:   1,
		},
		{
			ID:        "dev-c108",
			Name:      "会议室-C108-投屏机",
			Kind:      "desktop",
			Group:     "行政办公",
			IP:        "10.12.20.108",
			OS:        "Windows 11 Pro 24H2",
			Spec:      "i5-12400 · 16 GB",
			Owner:     "行政部-沈悦",
			Status:    StatusOnline,
			CPU:       12,
			Memory:    31,
			Disk:      28,
			Heartbeat: "18 秒前",
			Pending:   0,
		},
	}
}

func initialChecks() []CheckItem {
	return []CheckItem{
		{
			ID:       "chk-firewall",
			Icon:     "shield",
			Title:    "终端防火墙基线",
			Detail:   "1 台研发笔电入站放行规则与组织基线不一致",
			Status:   CheckIssue,
			Weight:   10,
			FixLabel: "恢复基线",
		},
		{
			ID:       "chk-patch",
			Icon:     "package",
			Title:    "系统高危补丁",
			Detail:   "检测到 2 台终端尚有高危安全更新未完成安装",
			Status:   CheckIssue,
			Weight:   12,
			FixLabel: "立即修复",
		},
		{
			ID:       "chk-av",
			Icon:     "shield-check",
			Title:    "防病毒引擎与特征库",
			Detail:   "在线终端均已加载今日特征库（2026.12.26）",
			Status:   CheckOK,
			Weight:   10,
			FixLabel: "更新引擎",
		},
		{
			ID:       "chk-disk",
			Icon:     "hard-drive",
			Title:    "系统盘加密与余量",
			Detail:   "教室-A301-主控台系统盘已用 82%，建议清理缓存",
			Status:   CheckIssue,
			Weight:   6,
			FixLabel: "下发清理",
		},
		{
			ID:       "chk-account",
			Icon:     "user-check",
			Title:    "弱口令与特权账户",
			Detail:   "全网受控账户已通过口令强度校验",
			Status:   CheckOK,
			Weight:   8,
			FixLabel: "重新审计",
		},
		{
			ID:       "chk-remote",
			Icon:     "terminal",
			Title:    "远程协助访问审计",
			Detail:   "RDP / SSH 仅允许内网管理网段接入",
			Status:   CheckOK,
			Weight:   8,
			FixLabel: "收紧策略",
		},
	}
}

func initialPolicies() []Policy {
	return []Policy{
		{
			ID:       "pol-av",
			Icon:     "shield-check",
			Category: "终端防护",
			Title:    "实时恶意程序防护",
			Desc:     "拦截木马、勒索软件与异常脚本执行行为。",
			Scope:    "全网终端",
			Enabled:  true,
			Weight:   6,
		},
		{
			ID:       "pol-fw",
			Icon:     "shield",
			Category: "网络安全",
			Title:    "统一防火墙基线",
			Desc:     "强制校验入站端口规则，阻止未授权服务暴露。",
			Scope:    "全网终端",
			Enabled:  true,
			Weight:   6,
		},
		{
			ID:       "pol-usb",
			Icon:     "usb",
			Category: "外设管控",
			Title:    "移动存储接入审批",
			Desc:     "对未登记 U 盘执行只读限制并上报接入事件。",
			Scope:    "行政办公 / 教学楼",
			Enabled:  true,
			Weight:   4,
		},
		{
			ID:       "pol-patch",
			Icon:     "hard-drive-download",
			Category: "更新维护",
			Title:    "空闲时段自动补丁",
			Desc:     "在 01:00-05:00 维护窗口静默下载并安装安全更新。",
			Scope:    "全网终端",
			Enabled:  true,
			Weight:   5,
		},
		{
			ID:       "pol-soft",
			Icon:     "shield-ban",
			Category: "行为管控",
			Title:    "违规软件拦截",
			Desc:     "禁止运行黑名单远控、挖矿与未签名安装程序。",
			Scope:    "公共区域 / 教学楼",
			Enabled:  false,
			Weight:   4,
		},
		{
			ID:       "pol-rdp",
			Icon:     "eye",
			Category: "合规审计",
			Title:    "远程桌面会话审计",
			Desc:     "记录管理员远控接入时间、操作人与持续时长。",
			Scope:    "核心机房 / 研发中心",
			Enabled:  true,
			Weight:   4,
		},
		{
			ID:       "pol-water",
			Icon:     "layers",
			Category: "数据防泄",
			Title:    "桌面防泄密水印",
			Desc:     "在敏感终端桌面叠加设备名与工号淡色水印。",
			Scope:    "行政办公",
			Enabled:  false,
			Weight:   2,
		},
		{
			ID:       "pol-sleep",
			Icon:     "power",
			Category: "能耗管理",
			Title:    "夜间定时休眠",
			Desc:     "下课或下班后自动提醒并进入低功耗休眠模式。",
			Scope:    "教学楼 A / 公共区域",
			Enabled:  true,
			Weight:   2,
		},
	}
}

func initialPatches() []PatchItem {
	return []PatchItem{
		{
			ID:       "pat-sec-1226",
			Icon:     "shield-alert",
			Name:     "Windows 11 安全累积更新",
			Version:  "KB5049926",
			Severity: "高危",
			Detail:   "修复内核权限提升与 SMB 远程代码执行漏洞。",
			Affected: 3,
			State:    PatchPending,
		},
		{
			ID:       "pat-edge-132",
			Icon:     "globe",
			Name:     "企业浏览器安全组件",
			Version:  "132.0.2957",
			Severity: "重要",
			Detail:   "修补渲染进程越界读取问题并更新根证书列表。",
			Affected: 4,
			State:    PatchPending,
		},
		{
			ID:       "pat-agent-24",
			Icon:     "refresh-cw",
			Name:     "阑山设备终端代理",
			Version:  "2.4.1",
			Severity: "重要",
			Detail:   "降低后台心跳内存占用，优化弱网重连策略。",
			Affected: 2,
			State:    PatchPending,
		},
		{
			ID:       "pat-ubuntu-kernel",
			Icon:     "server",
			Name:     "Linux 服务端内核安全补丁",
			Version:  "6.8.0-52",
			Severity: "常规",
			Detail:   "修复容器网络子系统稳定性问题（无需立即重启）。",
			Affected: 1,
			State:    PatchDone,
			Progress: 1,
		},
	}
}

func initialLogs() []LogEntry {
	return []LogEntry{
		{
			ID:       "log-4",
			Time:     "15:08:12",
			Category: "安全",
			Level:    LogWarn,
			Target:   "研发-LAPTOP-12",
			Message:  "检测到防火墙入站策略与基线不一致（放行 TCP/8088）",
		},
		{
			ID:       "log-3",
			Time:     "14:46:35",
			Category: "补丁",
			Level:    LogOK,
			Target:   "机房-LAN-NODE-01",
			Message:  "已完成 Linux 内核补丁 6.8.0-52 静默部署",
		},
		{
			ID:       "log-2",
			Time:     "13:20:09",
			Category: "设备",
			Level:    LogWarn,
			Target:   "图书馆-检索终端-03",
			Message:  "设备心跳中断超过 3 小时，已标记为离线",
		},
		{
			ID:       "log-1",
			Time:     "09:05:41",
			Category: "策略",
			Level:    LogInfo,
			Target:   "全网终端",
			Message:  "管理员启动控制台，加载本地模拟集群（10 台设备）",
		},
	}
}
