package av

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// defenderEngine integrates Windows native Microsoft Defender via MpCmdRun.exe
// and read-only PowerShell ConfigDefender cmdlets. Kept OS-agnostic so unit tests
// can run cross-platform with a fake Runner.
type defenderEngine struct {
	mpCmdPath string
	runner    Runner
}

// NewDefenderWithRunner creates a Defender engine with injected binary path and runner for tests.
func NewDefenderWithRunner(mpCmdPath string, r Runner) Engine {
	if r == nil {
		r = execRunner{}
	}
	return newDefenderEngine(mpCmdPath, r)
}

func newDefenderEngine(mpCmdPath string, r Runner) *defenderEngine {
	return &defenderEngine{mpCmdPath: mpCmdPath, runner: r}
}

func (d *defenderEngine) Name() string { return "Microsoft Defender" }

type mpStatusJSON struct {
	AntivirusEnabled              *bool   `json:"AntivirusEnabled"`
	RealTimeProtectionEnabled     *bool   `json:"RealTimeProtectionEnabled"`
	AntivirusSignatureVersion     *string `json:"AntivirusSignatureVersion"`
	AntivirusSignatureLastUpdated any     `json:"AntivirusSignatureLastUpdated"`
	QuickScanEndTime              any     `json:"QuickScanEndTime"`
	FullScanEndTime               any     `json:"FullScanEndTime"`
}

type mpThreatJSON struct {
	ThreatName           string `json:"ThreatName"`
	ThreatStatusID       int    `json:"ThreatStatusID"`
	InitialDetectionTime any    `json:"InitialDetectionTime"`
	Resources            any    `json:"Resources"`
}

func (d *defenderEngine) Status(ctx context.Context) Status {
	st := Status{
		EngineName: "Microsoft Defender",
		Available:  d.mpCmdPath != "",
	}
	if !st.Available {
		st.Detail = "未检测到 Windows Defender 组件（MpCmdRun.exe）"
		return st
	}

	psCmd := "Get-MpComputerStatus -ErrorAction Stop | Select-Object AntivirusEnabled,RealTimeProtectionEnabled,AntivirusSignatureVersion,AntivirusSignatureLastUpdated,QuickScanEndTime,FullScanEndTime | ConvertTo-Json -Compress"
	stdout, stderr, code, err := d.runner.Run(ctx, "powershell.exe", []string{"-NoProfile", "-NonInteractive", "-Command", psCmd})
	if err != nil || code != 0 {
		msg := strings.TrimSpace(string(stderr))
		if msg == "" && err != nil {
			msg = err.Error()
		}
		if msg == "" {
			msg = "无法读取 Defender 状态（可能被策略禁用或缺少权限）"
		}
		st.Detail = msg
		return st
	}
	parsed, pErr := parseMpStatusJSON(stdout)
	if pErr != nil {
		st.Detail = "解析 Defender 状态失败：" + pErr.Error()
		return st
	}
	st.Enabled = parsed.Enabled
	st.RealTime = parsed.RealTime
	st.SignatureVersion = parsed.SignatureVersion
	st.SignatureUpdated = parsed.SignatureUpdated
	st.LastQuickScan = parsed.LastQuickScan
	st.LastFullScan = parsed.LastFullScan
	if st.Enabled && st.RealTime {
		st.Detail = "Microsoft Defender 已启用，实时防护运行中"
	} else if st.Enabled {
		st.Detail = "Microsoft Defender 已启用，但实时防护当前未开启"
	} else {
		st.Detail = "检测到 Defender 组件，但本机 Defender 服务当前未启用（可能已停用或由其他杀毒软件接管）"
	}
	return st
}

func (d *defenderEngine) Scan(ctx context.Context, typ ScanType, targetPath string) (ScanResult, error) {
	if d.mpCmdPath == "" {
		return ScanResult{}, ErrNotAvailable
	}
	args := []string{"-Scan", "-ScanType"}
	switch typ {
	case ScanQuick:
		args = append(args, "1")
	case ScanFull:
		args = append(args, "2")
	case ScanCustom:
		p := strings.TrimSpace(targetPath)
		if p == "" {
			return ScanResult{}, errors.New("请输入要扫描的文件或目录路径")
		}
		if _, err := os.Stat(p); err != nil {
			return ScanResult{}, fmt.Errorf("目标路径不可访问：%w", err)
		}
		args = append(args, "3", "-File", p)
	default:
		return ScanResult{}, fmt.Errorf("不支持的扫描类型：%q", typ)
	}

	start := time.Now()
	stdout, stderr, code, err := d.runner.Run(ctx, d.mpCmdPath, args)
	dur := time.Since(start).Milliseconds()
	if ctx.Err() != nil {
		return ScanResult{Type: typ, Target: targetPath, DurationMs: dur}, ctx.Err()
	}
	out := strings.TrimSpace(string(stdout))
	if out == "" {
		out = strings.TrimSpace(string(stderr))
	}
	if err != nil && code == -1 {
		return ScanResult{}, fmt.Errorf("启动 Microsoft Defender 扫描失败：%w", err)
	}

	// MpCmdRun exit codes: 0 = no threats found, 2 = malware/threat found.
	switch code {
	case 0:
		return ScanResult{
			Type:       typ,
			Target:     targetPath,
			Clean:      true,
			Output:     firstNonEmpty(out, "扫描完成，未发现威胁"),
			DurationMs: dur,
		}, nil
	case 2:
		return ScanResult{
			Type:         typ,
			Target:       targetPath,
			Clean:        false,
			ThreatsFound: 1,
			Output:       firstNonEmpty(out, "扫描发现潜在威胁，请在威胁记录中查看"),
			DurationMs:   dur,
		}, nil
	default:
		return ScanResult{}, fmt.Errorf("Defender 扫描未完成（退出码 %d）：%s", code, firstNonEmpty(out, "Defender 服务可能未启用或被策略阻止"))
	}
}

func (d *defenderEngine) UpdateSignatures(ctx context.Context) (string, error) {
	if d.mpCmdPath == "" {
		return "", ErrNotAvailable
	}
	stdout, stderr, code, err := d.runner.Run(ctx, d.mpCmdPath, []string{"-SignatureUpdate"})
	out := strings.TrimSpace(string(stdout))
	if out == "" {
		out = strings.TrimSpace(string(stderr))
	}
	if err != nil && code == -1 {
		return "", fmt.Errorf("启动特征库更新失败：%w", err)
	}
	if code != 0 {
		return "", fmt.Errorf("特征库更新失败（退出码 %d）：%s", code, firstNonEmpty(out, "请检查网络或确认 Defender 服务已启用"))
	}
	return firstNonEmpty(out, "Microsoft Defender 特征库已检查并更新"), nil
}

func (d *defenderEngine) ListThreats(ctx context.Context) ([]Threat, error) {
	if d.mpCmdPath == "" {
		return nil, ErrNotAvailable
	}
	psCmd := "Get-MpThreatDetection -ErrorAction SilentlyContinue | Select-Object ThreatName,ThreatStatusID,InitialDetectionTime,Resources | ConvertTo-Json -Compress"
	stdout, _, code, err := d.runner.Run(ctx, "powershell.exe", []string{"-NoProfile", "-NonInteractive", "-Command", psCmd})
	if err != nil || code != 0 {
		return nil, fmt.Errorf("读取威胁记录失败")
	}
	return parseMpThreatsJSON(stdout)
}

func parseMpStatusJSON(raw []byte) (Status, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return Status{}, errors.New("空响应")
	}
	var obj mpStatusJSON
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return Status{}, err
	}
	var st Status
	if obj.AntivirusEnabled != nil {
		st.Enabled = *obj.AntivirusEnabled
	}
	if obj.RealTimeProtectionEnabled != nil {
		st.RealTime = *obj.RealTimeProtectionEnabled
	}
	if obj.AntivirusSignatureVersion != nil {
		st.SignatureVersion = *obj.AntivirusSignatureVersion
	}
	st.SignatureUpdated = formatPSDate(obj.AntivirusSignatureLastUpdated)
	st.LastQuickScan = formatPSDate(obj.QuickScanEndTime)
	st.LastFullScan = formatPSDate(obj.FullScanEndTime)
	return st, nil
}

func parseMpThreatsJSON(raw []byte) ([]Threat, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	var items []mpThreatJSON
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
	} else {
		var single mpThreatJSON
		if err := json.Unmarshal(trimmed, &single); err != nil {
			return nil, err
		}
		items = append(items, single)
	}
	out := make([]Threat, 0, len(items))
	for _, it := range items {
		res := formatResources(it.Resources)
		statusText := fmt.Sprintf("状态 %d", it.ThreatStatusID)
		switch it.ThreatStatusID {
		case 1:
			statusText = "已检测"
		case 2:
			statusText = "已清除"
		case 3:
			statusText = "已隔离"
		case 4:
			statusText = "已删除"
		case 5:
			statusText = "已允许"
		}
		out = append(out, Threat{
			Name:     firstNonEmpty(it.ThreatName, "未知威胁"),
			Status:   statusText,
			Resource: res,
			Time:     formatPSDate(it.InitialDetectionTime),
		})
	}
	return out, nil
}

func formatResources(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []any:
		var parts []string
		for _, el := range x {
			if s, ok := el.(string); ok && s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	default:
		return ""
	}
}

func formatPSDate(v any) string {
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return ""
	}
	s = strings.TrimSpace(s)
	// Handle PowerShell JSON /Date(1735200000000)/ format.
	if strings.HasPrefix(s, "/Date(") && strings.HasSuffix(s, ")/") {
		num := s[len("/Date(") : len(s)-len(")/")]
		if idx := strings.IndexAny(num, "+-"); idx > 0 {
			num = num[:idx]
		}
		if ms, err := strconv.ParseInt(num, 10, 64); err == nil {
			return time.UnixMilli(ms).Local().Format("2006-01-02 15:04")
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return s
}

func firstNonEmpty(a, fallback string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return fallback
}
