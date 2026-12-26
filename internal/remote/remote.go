package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	// BackendName identifies the chosen open-source sidecar engine.
	BackendName = "CrossDesk"
	// DefaultDirectPort is CrossDesk's default TCP/UDP port for direct IP connections.
	DefaultDirectPort = 52888
	// LatestReleaseTag documents the verified CrossDesk release baseline.
	LatestReleaseTag = "v1.7.13-4-20261221"
	// ReleasesURL points to official CrossDesk release packages.
	ReleasesURL = "https://github.com/kunkundi/crossdesk/releases"
)

// TurnMode matches CrossDesk's --device-set-turn values.
type TurnMode string

const (
	TurnOff   TurnMode = "off"
	TurnAuto  TurnMode = "auto"
	TurnUDP   TurnMode = "udp"
	TurnTCP   TurnMode = "tcp"
	TurnRelay TurnMode = "relay"
)

// CrossDesk documented CLI exit codes from docs/COMMAND_LINE.md.
const (
	CodeOK                   = 0
	CodeInternalError        = 1
	CodeInvalidArgument      = 2
	CodeAccessDenied         = 3
	CodeBusy                 = 4
	CodeOffline              = 5
	CodeRejected             = 6
	CodeTimeout              = 7
	CodeStorageError         = 8
	CodeConfirmationRequired = 9
	CodeIPOnly               = 10
	CodeTLSError             = 11
	CodeRecoveryRequired     = 12
	CodeHostUnavailable      = 13
)

// ErrBinaryNotFound is returned when no CrossDesk sidecar executable is available.
var ErrBinaryNotFound = errors.New("未检测到 CrossDesk 可执行文件")

// CommandRunner abstracts external process invocation for deterministic testing.
type CommandRunner interface {
	Run(ctx context.Context, exe string, args []string, stdin string) (stdout, stderr []byte, exitCode int, err error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, exe string, args []string, stdin string) ([]byte, []byte, int, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			return outBuf.Bytes(), errBuf.Bytes(), -1, err
		}
	}
	return outBuf.Bytes(), errBuf.Bytes(), code, nil
}

// LocalSettings mirrors read-only [Settings] keys from CrossDesk's config.ini.
type LocalSettings struct {
	SignalServerHost string
	SignalServerPort int
	EnableSelfHosted bool
	TurnMode         TurnMode
	HasConfig        bool
}

// Detection summarizes whether CrossDesk and its optional Windows service are present.
type Detection struct {
	Found       bool
	BinaryPath  string
	ServicePath string
	ConfigPath  string
	Source      string // "custom", "sidecar", "installed", "path", "missing"
	Settings    LocalSettings
}

// DeviceStatus is parsed from CrossDesk's --device-status JSON output.
type DeviceStatus struct {
	DeviceID        string   `json:"device_id"`
	Online          bool     `json:"online"`
	Mode            string   `json:"mode"` // desktop, headless, service, stopped
	Shared          bool     `json:"shared"`
	PasswordPending bool     `json:"password_pending"`
	Server          string   `json:"server"`
	TurnMode        TurnMode `json:"turn_mode"`
}

// ServiceStatus represents Windows crossdesk_service.exe --ping / --status output.
type ServiceStatus struct {
	Responds bool
	Raw      string
	Error    string
}

type cliEnvelope struct {
	OK    bool            `json:"ok"`
	Code  int             `json:"code"`
	Error *string         `json:"error"`
	Data  json.RawMessage `json:"data"`
}

// CLIError exposes CrossDesk's documented structured exit code and error key.
type CLIError struct {
	Code    int
	Key     string
	Message string
}

func (e *CLIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("CrossDesk CLI 错误 (%d): %s", e.Code, e.Key)
}

// Backend defines the modular remote-control host interface consumed by the UI.
type Backend interface {
	Detect(customPath string) Detection
	QueryStatus(ctx context.Context, binPath string) (DeviceStatus, error)
	SetTurnMode(ctx context.Context, binPath string, mode TurnMode) error
	SetServer(ctx context.Context, binPath string, server string) error
	SetPassword(ctx context.Context, binPath string, password string) error
	QueryService(ctx context.Context, servicePath string) (ServiceStatus, error)
	LaunchHost(binPath string, headless bool) error
}

// CrossDesk manages an external CrossDesk binary as a separate sidecar process.
// Running CrossDesk out-of-process keeps LanDevices cleanly separated from GPL-3.0 code.
type CrossDesk struct {
	runner CommandRunner
}

// New creates a CrossDesk sidecar backend backed by os/exec.
func New() *CrossDesk {
	return &CrossDesk{runner: execRunner{}}
}

// NewWithRunner creates a CrossDesk backend with a custom command runner for tests.
func NewWithRunner(r CommandRunner) *CrossDesk {
	if r == nil {
		r = execRunner{}
	}
	return &CrossDesk{runner: r}
}

// Detect locates CrossDesk using custom path, bundled sidecar dir, standard install dirs, and PATH.
func (c *CrossDesk) Detect(customPath string) Detection {
	det := Detection{Source: "missing"}
	exeDir := executableDir()

	if p := strings.TrimSpace(customPath); p != "" {
		if fileExists(p) {
			det.Found = true
			det.BinaryPath = p
			det.Source = "custom"
		}
	}

	if !det.Found {
		for _, cand := range platformBinaryCandidates(exeDir) {
			if cand.path != "" && fileExists(cand.path) {
				det.Found = true
				det.BinaryPath = cand.path
				det.Source = cand.source
				break
			}
		}
	}

	if !det.Found {
		for _, name := range platformBinaryNames() {
			if p, err := exec.LookPath(name); err == nil && fileExists(p) {
				det.Found = true
				det.BinaryPath = p
				det.Source = "path"
				break
			}
		}
	}

	if det.Found {
		det.ServicePath = platformServicePath(det.BinaryPath)
		for _, cfgPath := range platformConfigCandidates(det.BinaryPath) {
			if cfgPath == "" {
				continue
			}
			data, err := os.ReadFile(cfgPath)
			if err != nil {
				continue
			}
			det.ConfigPath = cfgPath
			det.Settings = ParseConfigINI(data)
			break
		}
	}
	return det
}

// QueryStatus executes `crossdesk --device-status` and decodes its JSON response.
func (c *CrossDesk) QueryStatus(ctx context.Context, binPath string) (DeviceStatus, error) {
	if strings.TrimSpace(binPath) == "" {
		return DeviceStatus{}, ErrBinaryNotFound
	}
	env, err := c.runJSON(ctx, binPath, []string{"--device-status"}, "")
	if err != nil {
		return DeviceStatus{}, err
	}
	var st DeviceStatus
	if len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, &st); err != nil {
			return DeviceStatus{}, fmt.Errorf("解析 CrossDesk 状态 JSON 失败：%w", err)
		}
	}
	return st, nil
}

// SetTurnMode executes `crossdesk --device-set-turn <mode>`.
// Pass TurnOff to disable relay servers completely.
func (c *CrossDesk) SetTurnMode(ctx context.Context, binPath string, mode TurnMode) error {
	if strings.TrimSpace(binPath) == "" {
		return ErrBinaryNotFound
	}
	if !isValidTurnMode(mode) {
		return fmt.Errorf("不支持的中继模式：%q", mode)
	}
	_, err := c.runJSON(ctx, binPath, []string{"--device-set-turn", string(mode)}, "")
	return err
}

// SetServer switches the CrossDesk signaling endpoint or "public".
func (c *CrossDesk) SetServer(ctx context.Context, binPath string, server string) error {
	if strings.TrimSpace(binPath) == "" {
		return ErrBinaryNotFound
	}
	norm, err := ValidateServerEndpoint(server)
	if err != nil {
		return err
	}
	_, err = c.runJSON(ctx, binPath, []string{"--device-set-server", norm}, "")
	return err
}

// SetPassword pipes a validated 6-character alphanumeric password over stdin so it never appears in argv.
func (c *CrossDesk) SetPassword(ctx context.Context, binPath string, password string) error {
	if strings.TrimSpace(binPath) == "" {
		return ErrBinaryNotFound
	}
	if err := ValidateConnectionPassword(password); err != nil {
		return err
	}
	_, err := c.runJSON(ctx, binPath, []string{"--device-set-password"}, password+"\n")
	return err
}

// QueryService checks the Windows unattended service binary when available.
func (c *CrossDesk) QueryService(ctx context.Context, servicePath string) (ServiceStatus, error) {
	if strings.TrimSpace(servicePath) == "" {
		return ServiceStatus{Error: "当前平台未检测到 Windows 后台服务"}, nil
	}
	stdout, stderr, _, err := c.runner.Run(ctx, servicePath, []string{"--ping"}, "")
	raw := strings.TrimSpace(string(stdout))
	if err != nil {
		msg := strings.TrimSpace(string(stderr))
		if msg == "" {
			msg = err.Error()
		}
		return ServiceStatus{Responds: false, Raw: raw, Error: msg}, nil
	}
	var env cliEnvelope
	if json.Unmarshal([]byte(raw), &env) == nil {
		if env.OK {
			return ServiceStatus{Responds: true, Raw: raw}, nil
		}
		errText := "服务未响应"
		if env.Error != nil && *env.Error != "" {
			errText = *env.Error
		}
		return ServiceStatus{Responds: false, Raw: raw, Error: errText}, nil
	}
	return ServiceStatus{Responds: false, Raw: raw, Error: "服务返回格式无法识别"}, nil
}

// LaunchHost starts CrossDesk as a detached external process (optionally with --headless on Linux).
func (c *CrossDesk) LaunchHost(binPath string, headless bool) error {
	p := strings.TrimSpace(binPath)
	if p == "" || !fileExists(p) {
		return ErrBinaryNotFound
	}
	var args []string
	if headless {
		args = append(args, "--headless")
	}
	cmd := exec.Command(p, args...)
	cmd.Dir = filepath.Dir(p)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 CrossDesk 失败：%w", err)
	}
	_ = cmd.Process.Release()
	return nil
}

func (c *CrossDesk) runJSON(ctx context.Context, binPath string, args []string, stdin string) (cliEnvelope, error) {
	stdout, stderr, exitCode, err := c.runner.Run(ctx, binPath, args, stdin)
	if err != nil && exitCode == -1 {
		return cliEnvelope{}, fmt.Errorf("调用 CrossDesk 失败：%w", err)
	}
	raw := strings.TrimSpace(string(stdout))
	if raw == "" {
		msg := strings.TrimSpace(string(stderr))
		if msg == "" {
			msg = FormatCLIError(exitCode, "")
		}
		return cliEnvelope{}, &CLIError{Code: exitCode, Message: msg}
	}
	var env cliEnvelope
	if jsonErr := json.Unmarshal([]byte(raw), &env); jsonErr != nil {
		return cliEnvelope{}, fmt.Errorf("CrossDesk 返回非 JSON 输出（exit %d）：%s", exitCode, raw)
	}
	if !env.OK || env.Code != CodeOK {
		key := ""
		if env.Error != nil {
			key = *env.Error
		}
		code := env.Code
		if code == 0 {
			code = exitCode
		}
		return env, &CLIError{
			Code:    code,
			Key:     key,
			Message: FormatCLIError(code, key),
		}
	}
	return env, nil
}

// FormatCLIError translates CrossDesk documented exit codes into readable Chinese descriptions.
func FormatCLIError(code int, key string) string {
	switch code {
	case CodeInvalidArgument:
		return "参数、服务器地址、中继模式或密码格式无效"
	case CodeAccessDenied:
		return "权限不足，或运行中的程序与当前安装不匹配"
	case CodeBusy:
		return "当前存在远程会话或其他维护操作，请稍后再试"
	case CodeOffline:
		return "设备当前离线，无法连接信令服务器"
	case CodeRejected:
		return "服务器拒绝了本次请求"
	case CodeTimeout:
		return "等待 CrossDesk 响应超时"
	case CodeStorageError:
		return "无法读取或保存 CrossDesk 本地配置或身份"
	case CodeConfirmationRequired:
		return "旧版自建服务器身份需要在 CrossDesk 桌面端确认归属"
	case CodeIPOnly:
		return "当前为仅 IP 直连模式，无需修改 ID 连接设置"
	case CodeTLSError:
		return "信令服务器 TLS 证书校验失败"
	case CodeRecoveryRequired:
		return "上次改密尚未完成，请先连接原服务器完成恢复"
	case CodeHostUnavailable:
		return "无法联系运行中的 CrossDesk 进程，请检查状态"
	default:
		if key != "" {
			return fmt.Sprintf("CrossDesk 错误（%d）：%s", code, key)
		}
		return fmt.Sprintf("CrossDesk 返回错误码 %d", code)
	}
}

func isValidTurnMode(m TurnMode) bool {
	switch m {
	case TurnOff, TurnAuto, TurnUDP, TurnTCP, TurnRelay:
		return true
	default:
		return false
	}
}

type pathCandidate struct {
	path   string
	source string
}

func executableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
