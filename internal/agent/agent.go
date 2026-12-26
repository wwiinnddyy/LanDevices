package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/wwiinnddyy/LanDevices/internal/remote"
	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
)

// Config persists the device enrollment credentials and patrol preferences.
type Config struct {
	ServerURL    string `json:"server_url"`
	DeviceID     string `json:"device_id"`
	DeviceSecret string `json:"device_secret"`
	OrgID        string `json:"org_id"`
	DeviceName   string `json:"device_name"`
	HeartbeatSec int    `json:"heartbeat_sec"`
	AllowPatrol  bool   `json:"allow_patrol"`
	AllowControl bool   `json:"allow_control"`
}

// RuntimeHooks connects the outbound agent to desktop client capabilities.
type RuntimeHooks struct {
	CollectInfo    func() sysinfo.Info
	AVInfo         func() (engine, status string)
	FreezeMode     func() string
	RemoteInfo     func() (addr, fingerprint string)
	RunQuickAVScan func(ctx context.Context) (clean bool, summary string, err error)
	RunSafeClean   func(ctx context.Context) (files int, freed int64, err error)
	OnEvent        func(msg string)
}

type taskDTO struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

type streamConfig struct {
	active  bool
	fps     int
	quality int
	width   int
}

type wsInboundMsg struct {
	Type    string            `json:"type"`
	Active  bool              `json:"active"`
	FPS     int               `json:"fps"`
	Quality int               `json:"quality"`
	Width   int               `json:"width"`
	Event   remote.InputEvent `json:"event"`
}

// Client maintains enrollment, heartbeats, task polling, and the outbound patrol tunnel.
type Client struct {
	mu         sync.Mutex
	cfgPath    string
	cfg        Config
	hooks      RuntimeHooks
	httpClient *http.Client
	cancel     context.CancelFunc
	running    bool
	wsConn     *websocket.Conn
	wsWriteMu  sync.Mutex
	streamCfg  streamConfig
	cfgNotify  chan struct{}
}

// New creates an outbound agent client backed by the default per-user config file.
func New(hooks RuntimeHooks) *Client {
	return NewWithPath(defaultConfigPath(), hooks)
}

// NewWithPath creates an outbound agent client using a custom config path (for tests).
func NewWithPath(cfgPath string, hooks RuntimeHooks) *Client {
	c := &Client{
		cfgPath:    cfgPath,
		hooks:      hooks,
		httpClient: &http.Client{Timeout: 15 * time.Second},
		cfgNotify:  make(chan struct{}, 1),
	}
	if loaded, err := loadConfig(cfgPath); err == nil {
		c.cfg = loaded
	}
	return c
}

func defaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "LanDevices", "agent_config.json")
}

// Config returns a copy of the current agent configuration.
func (c *Client) Config() Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// IsEnrolled reports whether the device holds valid enrollment credentials.
func (c *Client) IsEnrolled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.ServerURL != "" && c.cfg.DeviceID != "" && c.cfg.DeviceSecret != ""
}

// Enroll registers this device with the management server and saves credentials locally.
func (c *Client) Enroll(ctx context.Context, serverURL, token, name string, heartbeatSec int, allowPatrol, allowControl bool) (Config, error) {
	normURL, err := normalizeServerURL(serverURL)
	if err != nil {
		return Config{}, err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return Config{}, errors.New("请填写接入令牌")
	}
	info := c.collectInfo()
	if strings.TrimSpace(name) == "" {
		name = info.Hostname
	}
	if heartbeatSec < 5 {
		heartbeatSec = 15
	}
	avEng, avSt := c.avInfo()
	rAddr, rFP := c.remoteInfo()

	payload := map[string]any{
		"enrollment_token":   token,
		"name":               strings.TrimSpace(name),
		"hostname":           info.Hostname,
		"os":                 info.OS,
		"arch":               info.Arch,
		"platform_name":      info.PlatformName,
		"cpu_count":          info.CPUCount,
		"local_ip":           info.LocalIP,
		"agent_version":      "0.1.0",
		"av_engine":          avEng,
		"av_status":          avSt,
		"remote_addr":        rAddr,
		"remote_fingerprint": rFP,
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, normURL+"/api/v1/enroll", bytes.NewReader(body))
	if err != nil {
		return Config{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Config{}, fmt.Errorf("连接集控服务失败：%w", err)
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errObj struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(respBytes, &errObj)
		if errObj.Error != "" {
			return Config{}, errors.New(errObj.Error)
		}
		return Config{}, fmt.Errorf("接入失败（HTTP %d）", resp.StatusCode)
	}

	var enr struct {
		Device struct {
			ID    string `json:"id"`
			OrgID string `json:"org_id"`
			Name  string `json:"name"`
		} `json:"device"`
		DeviceSecret string `json:"device_secret"`
	}
	if err := json.Unmarshal(respBytes, &enr); err != nil || enr.Device.ID == "" || enr.DeviceSecret == "" {
		return Config{}, errors.New("服务端返回数据异常")
	}

	cfg := Config{
		ServerURL:    normURL,
		DeviceID:     enr.Device.ID,
		DeviceSecret: enr.DeviceSecret,
		OrgID:        enr.Device.OrgID,
		DeviceName:   enr.Device.Name,
		HeartbeatSec: heartbeatSec,
		AllowPatrol:  allowPatrol,
		AllowControl: allowControl,
	}
	if err := saveConfig(c.cfgPath, cfg); err != nil {
		return Config{}, fmt.Errorf("保存本地连接信息失败：%w", err)
	}
	c.mu.Lock()
	c.cfg = cfg
	c.mu.Unlock()
	return cfg, nil
}

// UpdatePrefs persists updated patrol/control switches and notifies the active tunnel immediately.
func (c *Client) UpdatePrefs(allowPatrol, allowControl bool, heartbeatSec int) error {
	c.mu.Lock()
	c.cfg.AllowPatrol = allowPatrol
	c.cfg.AllowControl = allowControl
	if heartbeatSec >= 5 {
		c.cfg.HeartbeatSec = heartbeatSec
	}
	cfg := c.cfg
	conn := c.wsConn
	if !allowPatrol {
		c.streamCfg.active = false
	}
	c.mu.Unlock()

	c.signalCfg()
	if cfg.DeviceID != "" {
		if err := saveConfig(c.cfgPath, cfg); err != nil {
			return err
		}
	}
	if conn != nil {
		_ = c.writeWSJSON(conn, map[string]any{
			"type":          "hello",
			"allow_patrol":  allowPatrol,
			"allow_control": allowControl,
		})
	}
	return nil
}

// Start launches background heartbeat, task polling, and outbound patrol loops.
func (c *Client) Start() {
	c.mu.Lock()
	if c.running || c.cfg.DeviceID == "" || c.cfg.ServerURL == "" || c.cfg.DeviceSecret == "" {
		c.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.running = true
	c.mu.Unlock()

	go c.heartbeatLoop(ctx)
	go c.patrolLoop(ctx)
}

// Stop terminates background loops without removing saved enrollment credentials.
func (c *Client) Stop() {
	c.mu.Lock()
	cancel := c.cancel
	conn := c.wsConn
	c.cancel = nil
	c.wsConn = nil
	c.running = false
	c.streamCfg.active = false
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
	c.signalCfg()
}

// Disconnect stops background loops and removes saved enrollment credentials.
func (c *Client) Disconnect() {
	c.Stop()
	c.mu.Lock()
	c.cfg = Config{AllowPatrol: true, AllowControl: true, HeartbeatSec: 30}
	c.mu.Unlock()
	if c.cfgPath != "" {
		_ = os.Remove(c.cfgPath)
	}
}

func (c *Client) heartbeatLoop(ctx context.Context) {
	c.sendHeartbeatAndPoll(ctx)
	for {
		c.mu.Lock()
		sec := c.cfg.HeartbeatSec
		c.mu.Unlock()
		if sec < 5 {
			sec = 15
		}
		t := time.NewTimer(time.Duration(sec) * time.Second)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
			c.sendHeartbeatAndPoll(ctx)
		}
	}
}

func (c *Client) sendHeartbeatAndPoll(ctx context.Context) {
	cfg := c.Config()
	if cfg.ServerURL == "" || cfg.DeviceID == "" {
		return
	}
	info := c.collectInfo()
	avEng, avSt := c.avInfo()
	rAddr, rFP := c.remoteInfo()
	hb := map[string]any{
		"hostname":           info.Hostname,
		"os":                 info.OS,
		"arch":               info.Arch,
		"platform_name":      info.PlatformName,
		"cpu_count":          info.CPUCount,
		"used_cpu_pct":       info.UsedCPUPct,
		"local_ip":           info.LocalIP,
		"total_mem":          info.TotalMem,
		"used_mem_pct":       info.UsedMemPct,
		"total_disk":         info.TotalDisk,
		"used_disk_pct":      info.UsedDiskPct,
		"agent_version":      "0.1.0",
		"av_engine":          avEng,
		"av_status":          avSt,
		"freeze_mode":        c.freezeMode(),
		"remote_addr":        rAddr,
		"remote_fingerprint": rFP,
	}
	_, _ = c.deviceReq(ctx, http.MethodPost, cfg, "/api/v1/agent/heartbeat", hb)

	rawTasks, err := c.deviceReq(ctx, http.MethodGet, cfg, "/api/v1/agent/tasks", nil)
	if err != nil || len(rawTasks) == 0 {
		return
	}
	var tasks []taskDTO
	if err := json.Unmarshal(rawTasks, &tasks); err != nil {
		return
	}
	for _, tk := range tasks {
		go c.executeTask(ctx, cfg, tk)
	}
}

func (c *Client) executeTask(ctx context.Context, cfg Config, tk taskDTO) {
	status := "succeeded"
	errText := ""
	result := map[string]any{}

	switch tk.Kind {
	case "health_check":
		info := c.collectInfo()
		result = map[string]any{
			"hostname":      info.Hostname,
			"used_cpu_pct":  info.UsedCPUPct,
			"used_mem_pct":  info.UsedMemPct,
			"used_disk_pct": info.UsedDiskPct,
		}
	case "remote_info":
		addr, fp := c.remoteInfo()
		result = map[string]any{"remote_addr": addr, "remote_fingerprint": fp}
	case "av_scan":
		if c.hooks.RunQuickAVScan == nil {
			status = "failed"
			errText = "当前客户端暂未就绪查杀能力"
		} else {
			clean, summary, err := c.hooks.RunQuickAVScan(ctx)
			if err != nil {
				status = "failed"
				errText = err.Error()
			} else {
				result = map[string]any{"clean": clean, "summary": summary}
			}
		}
	case "clean_junk":
		if c.hooks.RunSafeClean == nil {
			status = "failed"
			errText = "当前客户端暂未就绪清理能力"
		} else {
			files, freed, err := c.hooks.RunSafeClean(ctx)
			if err != nil {
				status = "failed"
				errText = err.Error()
			} else {
				result = map[string]any{"deleted_files": files, "freed_bytes": freed}
			}
		}
	default:
		status = "failed"
		errText = "当前版本暂不支持该指令"
	}

	c.emit(fmt.Sprintf("已处理集控指令：%s（%s）", tk.Kind, status))
	_, _ = c.deviceReq(ctx, http.MethodPost, cfg, "/api/v1/agent/tasks/"+tk.ID+"/result", map[string]any{
		"status": status,
		"result": result,
		"error":  errText,
	})
}

func (c *Client) deviceReq(ctx context.Context, method string, cfg Config, path string, body any) ([]byte, error) {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, cfg.ServerURL+path, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Device "+cfg.DeviceID+"."+cfg.DeviceSecret)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return data, nil
}

func (c *Client) patrolLoop(ctx context.Context) {
	backoff := 2 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := c.runPatrolSession(ctx)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			backoff = 2 * time.Second
		}
		t := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		if backoff < 20*time.Second {
			backoff *= 2
		}
	}
}

func (c *Client) runPatrolSession(ctx context.Context) error {
	cfg := c.Config()
	wsURL, err := buildPatrolWSURL(cfg.ServerURL)
	if err != nil {
		return err
	}
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	hdr := http.Header{"Authorization": []string{"Device " + cfg.DeviceID + "." + cfg.DeviceSecret}}
	conn, _, err := dialer.DialContext(ctx, wsURL, hdr)
	if err != nil {
		return err
	}
	defer func() {
		c.mu.Lock()
		if c.wsConn == conn {
			c.wsConn = nil
			c.streamCfg.active = false
		}
		c.mu.Unlock()
		_ = conn.Close()
	}()

	c.mu.Lock()
	c.wsConn = conn
	c.mu.Unlock()

	sessCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Send initial patrol capability greeting
	_ = c.writeWSJSON(conn, map[string]any{
		"type":          "hello",
		"allow_patrol":  cfg.AllowPatrol,
		"allow_control": cfg.AllowControl,
	})

	go c.captureLoop(sessCtx, conn)

	injector := remote.NewPlatformInjector()
	conn.SetReadLimit(64 << 10)
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		if mt != websocket.TextMessage {
			continue
		}
		var msg wsInboundMsg
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		switch msg.Type {
		case "configure":
			fps := msg.FPS
			if fps < 1 {
				fps = 2
			}
			if fps > 20 {
				fps = 20
			}
			w := msg.Width
			if w < 240 {
				w = 480
			}
			if w > 1920 {
				w = 1920
			}
			q := msg.Quality
			if q < 25 {
				q = 50
			}
			if q > 90 {
				q = 90
			}
			c.mu.Lock()
			c.streamCfg = streamConfig{active: msg.Active, fps: fps, quality: q, width: w}
			c.mu.Unlock()
			c.signalCfg()
		case "input":
			cur := c.Config()
			if cur.AllowPatrol && cur.AllowControl {
				_ = injector.Inject(msg.Event)
			}
		}
	}
}

func (c *Client) captureLoop(ctx context.Context, conn *websocket.Conn) {
	var capturer remote.Capturer
	defer func() {
		if capturer != nil {
			capturer.Close()
		}
	}()
	warned := false
	for {
		if ctx.Err() != nil {
			return
		}
		c.mu.Lock()
		sc := c.streamCfg
		allow := c.cfg.AllowPatrol
		c.mu.Unlock()

		if !sc.active || !allow {
			if capturer != nil {
				capturer.Close()
				capturer = nil
			}
			select {
			case <-ctx.Done():
				return
			case <-c.cfgNotify:
				continue
			}
		}

		if capturer == nil {
			capImpl, err := remote.NewPlatformCapturer()
			if err != nil {
				if !warned {
					warned = true
					c.emit("当前设备不支持画面巡视：" + err.Error())
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
					continue
				}
			}
			capturer = capImpl
		}

		start := time.Now()
		img, err := capturer.Capture()
		if err == nil && img != nil {
			jpg, _, _, e2 := remote.EncodeJPEGFrame(img, sc.width, sc.quality)
			if e2 == nil && len(jpg) > 0 {
				if err := c.writeWSBinary(conn, jpg); err != nil {
					_ = conn.Close()
					return
				}
			}
		}

		interval := time.Second / time.Duration(sc.fps)
		wait := interval - time.Since(start)
		if wait < 10*time.Millisecond {
			wait = 10 * time.Millisecond
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-c.cfgNotify:
			t.Stop()
		case <-t.C:
		}
	}
}

func (c *Client) writeWSJSON(conn *websocket.Conn, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.wsWriteMu.Lock()
	defer c.wsWriteMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
	return conn.WriteMessage(websocket.TextMessage, data)
}

func (c *Client) writeWSBinary(conn *websocket.Conn, data []byte) error {
	c.wsWriteMu.Lock()
	defer c.wsWriteMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
	return conn.WriteMessage(websocket.BinaryMessage, data)
}

func (c *Client) signalCfg() {
	select {
	case c.cfgNotify <- struct{}{}:
	default:
	}
}

func (c *Client) collectInfo() sysinfo.Info {
	if c.hooks.CollectInfo != nil {
		return c.hooks.CollectInfo()
	}
	return sysinfo.Collect()
}

func (c *Client) avInfo() (string, string) {
	if c.hooks.AVInfo != nil {
		return c.hooks.AVInfo()
	}
	return "", "unknown"
}

func (c *Client) freezeMode() string {
	if c.hooks.FreezeMode != nil {
		return c.hooks.FreezeMode()
	}
	return "thawed"
}

func (c *Client) remoteInfo() (string, string) {
	if c.hooks.RemoteInfo != nil {
		return c.hooks.RemoteInfo()
	}
	return "", ""
}

func (c *Client) emit(msg string) {
	if c.hooks.OnEvent != nil && msg != "" {
		c.hooks.OnEvent(msg)
	}
}

func normalizeServerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("请填写集控服务地址")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("集控服务地址格式不正确")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

func buildPatrolWSURL(serverURL string) (string, error) {
	u, err := url.Parse(serverURL)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", errors.New("不支持的服务地址协议")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/api/v1/agent/patrol/ws"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func loadConfig(path string) (Config, error) {
	if path == "" {
		return Config{}, os.ErrNotExist
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func saveConfig(path string, cfg Config) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
