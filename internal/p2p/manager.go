package p2p

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/wwiinnddyy/LanDevices/internal/auth"
	"github.com/wwiinnddyy/LanDevices/internal/remote"
)

// PeerDevice represents another online device signed into the same user account.
type PeerDevice struct {
	DeviceID    string   `json:"device_id"`
	DeviceName  string   `json:"device_name"`
	OS          string   `json:"os"`
	Arch        string   `json:"arch"`
	AppVersion  string   `json:"app_version,omitempty"`
	AllowRemote bool     `json:"allow_remote"`
	PublicIP    string   `json:"public_ip,omitempty"`
	LANAddrs    []string `json:"lan_addrs,omitempty"`
	LastSeenAt  int64    `json:"last_seen_at"`
}

// Config configures the desktop same-account discovery & P2P hole-punching manager.
type Config struct {
	ServerURL   string
	STUNServer  string
	DeviceID    string
	DeviceName  string
	OS          string
	Arch        string
	AppVersion  string
	AllowRemote bool
	DevUser     string // Test-only header value when server runs in dev auth mode.
}

// Callbacks receives state and peer-list updates off the UI thread.
type Callbacks struct {
	OnPeers       func(peers []PeerDevice)
	OnStatus      func(connected bool, message string)
	OnEvent       func(message string)
	HostOptionsFn func() remote.HostOptions
}

type envelope struct {
	Type        string       `json:"type"`
	DeviceID    string       `json:"device_id,omitempty"`
	DeviceName  string       `json:"device_name,omitempty"`
	OS          string       `json:"os,omitempty"`
	Arch        string       `json:"arch,omitempty"`
	AppVersion  string       `json:"app_version,omitempty"`
	AllowRemote bool         `json:"allow_remote,omitempty"`
	LANAddrs    []string     `json:"lan_addrs,omitempty"`
	Peers       []PeerDevice `json:"peers,omitempty"`

	SessionID   string   `json:"session_id,omitempty"`
	FromID      string   `json:"from_id,omitempty"`
	ToID        string   `json:"to_id,omitempty"`
	ClientName  string   `json:"client_name,omitempty"`
	Token       string   `json:"token,omitempty"`
	AuthCode    string   `json:"auth_code,omitempty"`
	Fingerprint string   `json:"fingerprint,omitempty"`
	Candidates  []string `json:"candidates,omitempty"`
	Reason      string   `json:"reason,omitempty"`
}

type pendingReply struct {
	accepted bool
	env      envelope
}

// Prefs stores persisted account-binding preferences for P2P discovery.
type Prefs struct {
	DeviceID    string `json:"device_id"`
	ServerURL   string `json:"server_url,omitempty"`
	STUNServer  string `json:"stun_server,omitempty"`
	AllowRemote bool   `json:"allow_remote"`
}

// DefaultPrefsPath returns the per-user path storing P2P device identity and discovery prefs.
func DefaultPrefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "LanDevices", "p2p_prefs.json")
}

// LoadPrefs loads persisted P2P prefs, generating a stable random device ID on first launch.
func LoadPrefs(path string) Prefs {
	p := Prefs{AllowRemote: true}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &p)
		}
	}
	if strings.TrimSpace(p.DeviceID) == "" {
		p.DeviceID = randomHex(12)
		_ = SavePrefs(path, p)
	}
	return p
}

// SavePrefs persists P2P prefs with owner-only permissions.
func SavePrefs(path string, p Prefs) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Manager maintains the account-scoped WebSocket presence connection, discovers
// online devices signed into the same account, and coordinates STUN + UDP hole punching.
type Manager struct {
	authProvider auth.Provider
	remoteHost   *remote.Host
	cb           Callbacks

	mu          sync.Mutex
	cfg         Config
	serverSTUN  string
	connected   bool
	conn        *websocket.Conn
	writeMu     sync.Mutex
	cancelLoop  context.CancelFunc
	peers       []PeerDevice
	pending     map[string]chan pendingReply
	activeHosts map[string]*remote.PunchedHostSession
}

// NewManager creates a P2P account-binding manager.
func NewManager(ap auth.Provider, host *remote.Host, cb Callbacks) *Manager {
	return &Manager{
		authProvider: ap,
		remoteHost:   host,
		cb:           cb,
		pending:      map[string]chan pendingReply{},
		activeHosts:  map[string]*remote.PunchedHostSession{},
	}
}

// Start begins (or restarts) the signaling loop for cfg.
func (m *Manager) Start(cfg Config) {
	m.Stop()
	cfg.ServerURL = strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")
	cfg.STUNServer = strings.TrimSpace(cfg.STUNServer)
	if cfg.ServerURL == "" {
		m.notifyStatus(false, "尚未填写设备发现服务地址")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.cfg = cfg
	m.cancelLoop = cancel
	m.mu.Unlock()
	go m.runLoop(ctx, cfg)
}

// Stop disconnects from signaling and closes any active punched host sessions.
func (m *Manager) Stop() {
	m.mu.Lock()
	cancel := m.cancelLoop
	conn := m.conn
	m.cancelLoop = nil
	m.conn = nil
	m.connected = false
	m.peers = nil
	hosts := m.activeHosts
	m.activeHosts = map[string]*remote.PunchedHostSession{}
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
	for _, h := range hosts {
		h.Close()
	}
	if m.cb.OnPeers != nil {
		m.cb.OnPeers(nil)
	}
}

// UpdateAllowRemote updates whether this device accepts incoming same-account connections.
func (m *Manager) UpdateAllowRemote(allow bool) {
	m.mu.Lock()
	m.cfg.AllowRemote = allow
	cfg := m.cfg
	connected := m.connected
	m.mu.Unlock()
	if connected {
		_ = m.sendRegister(cfg, "update")
	}
}

// RefreshPeers requests a fresh device list from signaling.
func (m *Manager) RefreshPeers() {
	_ = m.sendJSON(envelope{Type: "list_peers"})
}

// Connected reports whether the signaling channel is currently online.
func (m *Manager) Connected() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.connected
}

// Peers returns the latest online device list excluding this device itself.
func (m *Manager) Peers() []PeerDevice {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]PeerDevice, len(m.peers))
	copy(out, m.peers)
	return out
}

func (m *Manager) stunList() []string {
	m.mu.Lock()
	custom := m.cfg.STUNServer
	srv := m.serverSTUN
	m.mu.Unlock()
	var list []string
	if custom != "" {
		list = append(list, custom)
	}
	if srv != "" && srv != custom {
		list = append(list, srv)
	}
	list = append(list, remote.DefaultSTUNServers...)
	return list
}

func (m *Manager) runLoop(ctx context.Context, cfg Config) {
	m.fetchServerSTUN(ctx, cfg.ServerURL)
	backoff := 2 * time.Second

	for {
		if ctx.Err() != nil {
			return
		}
		err := m.connectAndServe(ctx, cfg)
		m.mu.Lock()
		m.connected = false
		m.conn = nil
		m.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			m.notifyStatus(false, err.Error())
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if backoff < 15*time.Second {
			backoff *= 2
		}
	}
}

func (m *Manager) fetchServerSTUN(ctx context.Context, serverURL string) {
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, serverURL+"/api/v1/meta", nil)
	if err != nil {
		return
	}
	resp, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var meta struct {
		STUNAddr string `json:"stun_addr"`
	}
	if json.NewDecoder(resp.Body).Decode(&meta) == nil && strings.TrimSpace(meta.STUNAddr) != "" {
		m.mu.Lock()
		m.serverSTUN = strings.TrimSpace(meta.STUNAddr)
		m.mu.Unlock()
	}
}

func (m *Manager) connectAndServe(ctx context.Context, cfg Config) error {
	wsURL, err := buildWSURL(cfg.ServerURL)
	if err != nil {
		return err
	}
	hdr := http.Header{}
	if cfg.DevUser != "" {
		hdr.Set("X-Dev-User", cfg.DevUser)
	} else {
		tp, ok := m.authProvider.(auth.TokenProvider)
		if !ok {
			return errors.New("当前账号模式不支持设备发现")
		}
		tok, tErr := tp.EnsureToken(ctx)
		if tErr != nil {
			return errors.New("请先登录灵方账号后再启用设备发现")
		}
		hdr.Set("Authorization", "Bearer "+tok)
	}

	m.notifyStatus(false, "正在连接设备发现服务…")
	dialer := websocket.Dialer{HandshakeTimeout: 8 * time.Second}
	conn, resp, err := dialer.DialContext(ctx, wsURL, hdr)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return errors.New("账号验证未通过，请重新登录灵方账号")
		}
		return fmt.Errorf("无法连接设备发现服务：%w", err)
	}
	defer conn.Close()

	m.mu.Lock()
	m.conn = conn
	m.connected = true
	curCfg := m.cfg
	m.mu.Unlock()

	if err := m.sendRegister(curCfg, "register"); err != nil {
		return err
	}
	m.notifyStatus(true, "已接入同账号设备发现")

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	for {
		_, data, rErr := conn.ReadMessage()
		if rErr != nil {
			return errors.New("设备发现连接已断开，正在重连…")
		}
		var env envelope
		if json.Unmarshal(data, &env) != nil {
			continue
		}
		m.handleEnvelope(ctx, env)
	}
}

func (m *Manager) sendRegister(cfg Config, typ string) error {
	return m.sendJSON(envelope{
		Type:        typ,
		DeviceID:    cfg.DeviceID,
		DeviceName:  cfg.DeviceName,
		OS:          cfg.OS,
		Arch:        cfg.Arch,
		AppVersion:  cfg.AppVersion,
		AllowRemote: cfg.AllowRemote,
		LANAddrs:    remote.GatherLocalCandidates(remote.DefaultPort),
	})
}

func (m *Manager) sendJSON(env envelope) error {
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return errors.New("设备发现服务尚未连接")
	}
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(6 * time.Second))
	return conn.WriteJSON(env)
}

func (m *Manager) handleEnvelope(ctx context.Context, env envelope) {
	switch env.Type {
	case "peers":
		m.mu.Lock()
		selfID := m.cfg.DeviceID
		filtered := make([]PeerDevice, 0, len(env.Peers))
		for _, p := range env.Peers {
			if p.DeviceID == selfID {
				continue
			}
			filtered = append(filtered, p)
		}
		m.peers = filtered
		m.mu.Unlock()
		if m.cb.OnPeers != nil {
			m.cb.OnPeers(filtered)
		}

	case "p2p_accept":
		m.deliverPending(env.SessionID, pendingReply{accepted: true, env: env})
	case "p2p_reject":
		m.deliverPending(env.SessionID, pendingReply{accepted: false, env: env})

	case "p2p_request":
		go m.handleIncomingRequest(ctx, env)
	}
}

func (m *Manager) deliverPending(sessionID string, rep pendingReply) {
	m.mu.Lock()
	ch := m.pending[sessionID]
	delete(m.pending, sessionID)
	m.mu.Unlock()
	if ch != nil {
		select {
		case ch <- rep:
		default:
		}
	}
}

func (m *Manager) handleIncomingRequest(parentCtx context.Context, req envelope) {
	m.mu.Lock()
	allow := m.cfg.AllowRemote
	m.mu.Unlock()
	if !allow {
		_ = m.sendJSON(envelope{
			Type:      "p2p_reject",
			SessionID: req.SessionID,
			ToID:      req.FromID,
			Reason:    "对方已关闭同账号免密直连",
		})
		return
	}
	tokBytes, err := hex.DecodeString(req.Token)
	if err != nil || len(tokBytes) != 16 {
		_ = m.sendJSON(envelope{
			Type:      "p2p_reject",
			SessionID: req.SessionID,
			ToID:      req.FromID,
			Reason:    "打洞凭据无效",
		})
		return
	}
	var token [16]byte
	copy(token[:], tokBytes)

	demux, err := remote.ListenDemux("udp4", "0.0.0.0:0")
	if err != nil {
		_ = m.sendJSON(envelope{
			Type:      "p2p_reject",
			SessionID: req.SessionID,
			ToID:      req.FromID,
			Reason:    "无法创建本地连接通道",
		})
		return
	}

	cands := remote.GatherCandidates(parentCtx, demux, m.stunList())
	authCode := randomHex(16)
	var opts remote.HostOptions
	if m.cb.HostOptionsFn != nil {
		opts = m.cb.HostOptionsFn()
	}
	ps, err := m.remoteHost.PreparePunchedSession(demux, authCode, opts)
	if err != nil {
		_ = demux.Close()
		_ = m.sendJSON(envelope{
			Type:      "p2p_reject",
			SessionID: req.SessionID,
			ToID:      req.FromID,
			Reason:    err.Error(),
		})
		return
	}

	m.mu.Lock()
	m.activeHosts[req.SessionID] = ps
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.activeHosts, req.SessionID)
		m.mu.Unlock()
		ps.Close()
	}()

	if m.cb.OnEvent != nil && req.ClientName != "" {
		m.cb.OnEvent("正在响应同账号设备连接：" + req.ClientName)
	}

	sessCtx, cancelSess := context.WithCancel(parentCtx)
	defer cancelSess()
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = ps.Serve(sessCtx)
	}()

	if err := m.sendJSON(envelope{
		Type:        "p2p_accept",
		SessionID:   req.SessionID,
		ToID:        req.FromID,
		AuthCode:    authCode,
		Fingerprint: ps.Fingerprint,
		Candidates:  cands.Candidates,
	}); err != nil {
		cancelSess()
		return
	}

	punchCtx, cancelPunch := context.WithTimeout(sessCtx, 8*time.Second)
	_, pErr := remote.HolePunch(punchCtx, demux, token, req.Candidates, false)
	cancelPunch()
	if pErr != nil {
		cancelSess()
		return
	}
	<-serveDone
}

// DialPeer discovers candidates, signals targetID under the same account, executes
// simultaneous UDP hole punching, and connects client directly over QUIC + TLS 1.3.
func (m *Manager) DialPeer(
	ctx context.Context,
	targetID string,
	client *remote.Client,
	clientName string,
	cb remote.ClientCallbacks,
) (remote.ClientStats, string, error) {
	if !m.Connected() {
		return remote.ClientStats{}, "", errors.New("请先连接设备发现服务")
	}
	demux, err := remote.ListenDemux("udp4", "0.0.0.0:0")
	if err != nil {
		return remote.ClientStats{}, "", fmt.Errorf("创建本地连接通道失败：%w", err)
	}
	closeDemux := true
	defer func() {
		if closeDemux {
			_ = demux.Close()
		}
	}()

	cands := remote.GatherCandidates(ctx, demux, m.stunList())
	if len(cands.Candidates) == 0 {
		return remote.ClientStats{}, "", errors.New("未获取到可用的本机或公网连接地址")
	}

	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return remote.ClientStats{}, "", err
	}
	sessionID := randomHex(12)
	repCh := make(chan pendingReply, 1)
	m.mu.Lock()
	m.pending[sessionID] = repCh
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.pending, sessionID)
		m.mu.Unlock()
	}()

	if err := m.sendJSON(envelope{
		Type:       "p2p_request",
		SessionID:  sessionID,
		ToID:       targetID,
		ClientName: clientName,
		Token:      hex.EncodeToString(token[:]),
		Candidates: cands.Candidates,
	}); err != nil {
		return remote.ClientStats{}, "", err
	}

	waitCtx, cancelWait := context.WithTimeout(ctx, 8*time.Second)
	defer cancelWait()
	var rep pendingReply
	select {
	case rep = <-repCh:
	case <-waitCtx.Done():
		return remote.ClientStats{}, "", errors.New("等待目标设备响应超时")
	}
	if !rep.accepted {
		msg := rep.env.Reason
		if msg == "" {
			msg = "目标设备拒绝了连接"
		}
		return remote.ClientStats{}, "", errors.New(msg)
	}

	punchCtx, cancelPunch := context.WithTimeout(ctx, 8*time.Second)
	peerAddr, err := remote.HolePunch(punchCtx, demux, token, rep.env.Candidates, true)
	cancelPunch()
	if err != nil {
		if cands.SymmetricNAT {
			return remote.ClientStats{}, "", errors.New("当前网络环境受限，未能完成直接穿透。请尝试同一局域网连接，或后续接入中继服务兜底。")
		}
		return remote.ClientStats{}, "", err
	}

	modeLabel := "公网穿透"
	if peerAddr.IP.IsPrivate() || peerAddr.IP.IsLoopback() {
		modeLabel = "局域网直连"
	}

	stats, err := client.ConnectPunched(ctx, demux, peerAddr, rep.env.AuthCode, rep.env.Fingerprint, clientName, cb)
	if err != nil {
		return remote.ClientStats{}, "", err
	}
	// Ownership of demux transferred to client (closed on Disconnect).
	closeDemux = false
	return stats, modeLabel, nil
}

func (m *Manager) notifyStatus(connected bool, msg string) {
	if m.cb.OnStatus != nil {
		m.cb.OnStatus(connected, msg)
	}
}

func buildWSURL(serverURL string) (string, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(serverURL), "/"))
	if err != nil || u.Host == "" {
		return "", errors.New("设备发现服务地址格式无效")
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
	default:
		return "", errors.New("服务地址请以 https:// 或 http:// 开头")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/api/v1/p2p/ws"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
