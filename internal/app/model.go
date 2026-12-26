package app

import (
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
	"github.com/wwiinnddyy/LanDevices/internal/sysops"
)

// Nav pages for the local endpoint client.
const (
	PageOverview  = "overview"
	PageAntivirus = "antivirus"
	PageCleaner   = "cleaner"
	PageFreeze    = "freeze"
	PageRemote    = "remote"
	PageUSB       = "usb"
	PageDevice    = "device"
	PagePolicies  = "policies"
	PageUpdates   = "updates"
	PageLogs      = "logs"
	PageSettings  = "settings"
)

// CheckStatus represents the state of a local health check item.
type CheckStatus string

const (
	CheckOK       CheckStatus = "ok"
	CheckIssue    CheckStatus = "issue"
	CheckScanning CheckStatus = "scanning"
	CheckFixed    CheckStatus = "fixed"
)

// CheckItem represents a single check evaluated during the local client health scan.
type CheckItem struct {
	ID       string
	Icon     string
	Title    string
	Detail   string
	Status   CheckStatus
	Weight   int
	FixLabel string
	Action   string // "fix", "goto_cleaner", "goto_updates", "goto_policies"
}

// Policy represents a local client protection switch / baseline rule.
type Policy struct {
	ID       string
	Icon     string
	Category string
	Title    string
	Desc     string
	Source   string // e.g. "本地默认", "集控基线（待同步）"
	Enabled  bool
	Weight   int
}

// UpdateState represents the state of a local software/system update item.
type UpdateState string

const (
	UpdateAvailable  UpdateState = "available"
	UpdateInstalling UpdateState = "installing"
	UpdateInstalled  UpdateState = "installed"
)

// UpdateItem represents a local update or component patch entry.
type UpdateItem struct {
	ID       string
	Icon     string
	Name     string
	Version  string
	Severity string // 高危, 重要, 常规
	Detail   string
	SizeText string
	State    UpdateState
	Progress float64
}

// LogLevel indicates the severity of an audit log entry.
type LogLevel string

const (
	LogInfo LogLevel = "info"
	LogWarn LogLevel = "warn"
	LogOK   LogLevel = "ok"
	LogErr  LogLevel = "err"
)

// LogEntry represents an event recorded on this local client.
type LogEntry struct {
	ID       string
	Time     string
	Category string // 清理, 安全, 系统, 防护, 更新
	Level    LogLevel
	Target   string
	Message  string
}

// CleanTargetView merges scan results, selection, and clean outcomes per target.
// All fields are comparable for clean reactive UI updates.
type CleanTargetView struct {
	TargetID        string
	Name            string
	Description     string
	Icon            string
	Risk            string
	DefaultSelected bool
	PathSummary     string
	Files           int
	Size            int64
	Locked          int
	Error           string
	Special         string
	Selected        bool
	Cleaned         bool
	DeletedFiles    int
	FreedBytes      int64
	SkippedFiles    int
	FailedFiles     int
	CleanError      string
}

func initialChecks(info sysinfo.Info, fw sysops.FirewallStatus) []CheckItem {
	diskDetail := "未检测到系统盘余量信息"
	diskStatus := CheckOK
	if info.TotalDisk > 0 {
		diskDetail = "系统盘 " + info.DiskPath + " 已用 " + formatPercent(info.UsedDiskPct)
		if info.UsedDiskPct >= 80 {
			diskDetail += "，建议立即执行垃圾清理"
			diskStatus = CheckIssue
		}
	}
	fwStatus := CheckOK
	fwDetail := fw.Summary
	if fwDetail == "" {
		fwDetail = "暂无法读取本机防火墙状态"
	}
	if fw.Available && !fw.Enabled {
		fwStatus = CheckIssue
	}
	return []CheckItem{
		{
			ID:       "chk-junk",
			Icon:     "trash-2",
			Title:    "本机临时文件与缓存",
			Detail:   "可扫描并安全清理当前平台临时目录、崩溃转储与系统缓存",
			Status:   CheckIssue,
			Weight:   10,
			FixLabel: "去清理",
			Action:   "goto_cleaner",
		},
		{
			ID:       "chk-disk",
			Icon:     "hard-drive",
			Title:    "系统盘可用空间",
			Detail:   diskDetail,
			Status:   diskStatus,
			Weight:   8,
			FixLabel: "去清理",
			Action:   "goto_cleaner",
		},
		{
			ID:       "chk-firewall",
			Icon:     "shield",
			Title:    "本机防火墙状态",
			Detail:   fwDetail,
			Status:   fwStatus,
			Weight:   10,
			FixLabel: "查看防护",
			Action:   "goto_policies",
		},
		{
			ID:       "chk-av",
			Icon:     "shield-check",
			Title:    "实时防护引擎",
			Detail:   "本地终端防护模块待接入（当前仅本地演示状态）",
			Status:   CheckOK,
			Weight:   10,
			FixLabel: "查看防护",
			Action:   "goto_policies",
		},
		{
			ID:       "chk-update",
			Icon:     "package",
			Title:    "系统与组件更新",
			Detail:   "发现待确认的客户端组件与安全更新（模拟清单）",
			Status:   CheckIssue,
			Weight:   6,
			FixLabel: "去查看",
			Action:   "goto_updates",
		},
	}
}

func initialPolicies() []Policy {
	return []Policy{
		{
			ID:       "pol-av",
			Icon:     "shield-check",
			Category: "实时防护",
			Title:    "本机恶意程序监控",
			Desc:     "监控异常启动项、脚本执行与可疑文件落盘行为（预留规则）。",
			Source:   "本地配置",
			Enabled:  true,
			Weight:   6,
		},
		{
			ID:       "pol-fw",
			Icon:     "shield",
			Category: "网络安全",
			Title:    "本机防火墙基线",
			Desc:     "校验系统入站规则并提醒高危端口暴露（预留规则）。",
			Source:   "本地配置",
			Enabled:  true,
			Weight:   6,
		},
		{
			ID:       "pol-usb",
			Icon:     "usb",
			Category: "外设管控",
			Title:    "移动存储接入提醒",
			Desc:     "接入外部 U 盘或移动硬盘时提示风险扫描。",
			Source:   "集控策略（未连接）",
			Enabled:  true,
			Weight:   4,
		},
		{
			ID:       "pol-clean",
			Icon:     "sparkles",
			Category: "系统维护",
			Title:    "低空间清理提醒",
			Desc:     "当系统盘占用超过 80% 时在客户端首页提示垃圾清理。",
			Source:   "本地配置",
			Enabled:  true,
			Weight:   4,
		},
		{
			ID:       "pol-update",
			Icon:     "hard-drive-download",
			Category: "更新维护",
			Title:    "自动检查客户端更新",
			Desc:     "启动时检查阑山设备客户端版本与组件安全补丁。",
			Source:   "本地配置",
			Enabled:  true,
			Weight:   4,
		},
		{
			ID:       "pol-remote",
			Icon:     "eye",
			Category: "集控审计",
			Title:    "远程协助会话确认",
			Desc:     "接入集控服务端后，任何远控操作需先经本机弹窗授权。",
			Source:   "集控策略（未连接）",
			Enabled:  true,
			Weight:   4,
		},
	}
}

func initialUpdates() []UpdateItem {
	return []UpdateItem{
		{
			ID:       "upd-agent-02",
			Icon:     "refresh-cw",
			Name:     "阑山设备客户端",
			Version:  "0.1.0 → 0.1.1（示例）",
			Severity: "重要",
			Detail:   "优化垃圾扫描速度与跨平台缓存路径识别规则。",
			SizeText: "14.2 MB",
			State:    UpdateAvailable,
		},
		{
			ID:       "upd-rules-1226",
			Icon:     "shield-check",
			Name:     "垃圾识别规则库",
			Version:  "2026.12.26",
			Severity: "常规",
			Detail:   "新增常见浏览器与桌面应用临时缓存路径定义。",
			SizeText: "1.8 MB",
			State:    UpdateAvailable,
		},
		{
			ID:       "upd-sec-base",
			Icon:     "shield-alert",
			Name:     "安全基线模板",
			Version:  "1.0.0",
			Severity: "常规",
			Detail:   "当前本机已安装基础跨平台检查模板。",
			SizeText: "0.6 MB",
			State:    UpdateInstalled,
			Progress: 1,
		},
	}
}

func initialCleanerItems(c cleaner.Cleaner) []CleanTargetView {
	targets := c.Targets()
	items := make([]CleanTargetView, 0, len(targets))
	for _, t := range targets {
		pathSummary := "无可用目录"
		if t.Special == cleaner.SpecialRecycleBin {
			pathSummary = "系统回收站"
		} else if len(t.Roots) == 1 {
			pathSummary = t.Roots[0]
		} else if len(t.Roots) > 1 {
			pathSummary = t.Roots[0] + " 等多处目录"
		}
		items = append(items, CleanTargetView{
			TargetID:        t.ID,
			Name:            t.Name,
			Description:     t.Description,
			Icon:            t.Icon,
			Risk:            t.Risk,
			DefaultSelected: t.DefaultSelected,
			PathSummary:     pathSummary,
			Special:         t.Special,
			Selected:        t.DefaultSelected,
		})
	}
	return items
}

func initialLogs(info sysinfo.Info) []LogEntry {
	return []LogEntry{
		{
			ID:       "log-1",
			Time:     "刚刚",
			Category: "系统",
			Level:    LogInfo,
			Target:   info.Hostname,
			Message:  "已启动阑山设备客户端（" + info.PlatformName + "，本地独立模式）",
		},
	}
}

func formatPercent(v float64) string {
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	return cleaner.FormatBytes(0)[:0] + fmtPct(v)
}

func fmtPct(v float64) string {
	n := int(v + 0.5)
	if n < 0 {
		n = 0
	}
	if n > 100 {
		n = 100
	}
	digits := make([]byte, 0, 4)
	if n >= 100 {
		return "100%"
	}
	if n >= 10 {
		digits = append(digits, byte('0'+n/10))
	}
	digits = append(digits, byte('0'+n%10), '%')
	return string(digits)
}
