package signaling

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	maxMsgBytes     = 64 << 10
	maxPeersPerUser = 100
	writeWait       = 8 * time.Second
	pongWait        = 60 * time.Second
	pingPeriod      = 25 * time.Second
)

// PeerInfo describes an online client device signed into the same user account.
type PeerInfo struct {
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

// Envelope is the JSON protocol message exchanged over GET /api/v1/p2p/ws.
type Envelope struct {
	Type        string     `json:"type"`
	DeviceID    string     `json:"device_id,omitempty"`
	DeviceName  string     `json:"device_name,omitempty"`
	OS          string     `json:"os,omitempty"`
	Arch        string     `json:"arch,omitempty"`
	AppVersion  string     `json:"app_version,omitempty"`
	AllowRemote bool       `json:"allow_remote,omitempty"`
	LANAddrs    []string   `json:"lan_addrs,omitempty"`
	Peers       []PeerInfo `json:"peers,omitempty"`

	// P2P hole-punch signaling fields (strictly relayed within the same userID).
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

type peerConn struct {
	userID  string
	info    PeerInfo
	conn    *websocket.Conn
	writeMu sync.Mutex
	done    chan struct{}
}

func (p *peerConn) sendJSON(msg Envelope) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_ = p.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return p.conn.WriteMessage(websocket.TextMessage, data)
}

// Hub maintains per-account online device presence and relays P2P hole-punching
// signaling exclusively between devices authenticated under the exact same userID.
type Hub struct {
	mu    sync.RWMutex
	users map[string]map[string]*peerConn
}

// NewHub creates an empty account-scoped P2P signaling hub.
func NewHub() *Hub {
	return &Hub{users: map[string]map[string]*peerConn{}}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 8192,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		return strings.EqualFold(u.Host, r.Host)
	},
}

// ListPeers returns a sorted snapshot of online devices belonging to userID.
func (h *Hub) ListPeers(userID string) []PeerInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()
	bucket := h.users[userID]
	if len(bucket) == 0 {
		return []PeerInfo{}
	}
	out := make([]PeerInfo, 0, len(bucket))
	for _, p := range bucket {
		out = append(out, p.info)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DeviceName != out[j].DeviceName {
			return out[i].DeviceName < out[j].DeviceName
		}
		return out[i].DeviceID < out[j].DeviceID
	})
	return out
}

// ServeWS upgrades an authenticated user device connection and handles presence + P2P signaling.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request, userID string) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	conn.SetReadLimit(maxMsgBytes)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	pubIP := remoteClientIP(r)
	peer := &peerConn{
		userID: userID,
		info:   PeerInfo{PublicIP: pubIP, LastSeenAt: time.Now().Unix()},
		conn:   conn,
		done:   make(chan struct{}),
	}
	defer close(peer.done)

	// Ping loop to detect half-open connections cleanly.
	go func() {
		ticker := time.NewTicker(pingPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				peer.writeMu.Lock()
				_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
				pErr := conn.WriteMessage(websocket.PingMessage, nil)
				peer.writeMu.Unlock()
				if pErr != nil {
					_ = conn.Close()
					return
				}
			case <-peer.done:
				return
			}
		}
	}()

	registered := false
	defer func() {
		if registered {
			h.unregister(userID, peer.info.DeviceID, peer)
		}
	}()

	for {
		mt, data, rErr := conn.ReadMessage()
		if rErr != nil {
			return
		}
		if mt != websocket.TextMessage {
			continue
		}
		var env Envelope
		if json.Unmarshal(data, &env) != nil {
			continue
		}
		switch env.Type {
		case "register", "update":
			devID := strings.TrimSpace(env.DeviceID)
			if devID == "" || len(devID) > 128 {
				_ = peer.sendJSON(Envelope{Type: "error", Reason: "设备标识无效"})
				continue
			}
			if !registered {
				peer.info.DeviceID = devID
			} else if devID != peer.info.DeviceID {
				continue
			}
			name := strings.TrimSpace(env.DeviceName)
			if name == "" {
				name = devID
			}
			if len(name) > 80 {
				name = name[:80]
			}
			peer.info.DeviceName = name
			peer.info.OS = strings.TrimSpace(env.OS)
			peer.info.Arch = strings.TrimSpace(env.Arch)
			peer.info.AppVersion = strings.TrimSpace(env.AppVersion)
			peer.info.AllowRemote = env.AllowRemote
			peer.info.LANAddrs = trimStrings(env.LANAddrs, 8)
			peer.info.LastSeenAt = time.Now().Unix()

			if !h.register(userID, peer) {
				_ = peer.sendJSON(Envelope{Type: "error", Reason: "该账号下在线设备数已达上限"})
				return
			}
			registered = true
			h.broadcastPeers(userID)

		case "list_peers":
			if !registered {
				continue
			}
			_ = peer.sendJSON(Envelope{Type: "peers", Peers: h.ListPeers(userID)})

		case "p2p_request", "p2p_accept", "p2p_reject", "p2p_cancel", "p2p_relay_fallback", "p2p_relay_ready":
			if !registered {
				continue
			}
			targetID := strings.TrimSpace(env.ToID)
			if targetID == "" || targetID == peer.info.DeviceID {
				continue
			}
			env.FromID = peer.info.DeviceID
			env.Candidates = trimStrings(env.Candidates, 16)
			if !h.relay(userID, targetID, env) && env.Type == "p2p_request" {
				_ = peer.sendJSON(Envelope{
					Type:      "p2p_reject",
					SessionID: env.SessionID,
					FromID:    targetID,
					ToID:      peer.info.DeviceID,
					Reason:    "目标设备当前不在线",
				})
			}
		}
	}
}

func (h *Hub) register(userID string, peer *peerConn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	bucket := h.users[userID]
	if bucket == nil {
		bucket = map[string]*peerConn{}
		h.users[userID] = bucket
	}
	if _, exists := bucket[peer.info.DeviceID]; !exists && len(bucket) >= maxPeersPerUser {
		return false
	}
	if prev := bucket[peer.info.DeviceID]; prev != nil && prev != peer {
		_ = prev.conn.Close()
	}
	bucket[peer.info.DeviceID] = peer
	return true
}

func (h *Hub) unregister(userID, devID string, peer *peerConn) {
	h.mu.Lock()
	bucket := h.users[userID]
	removed := false
	if bucket != nil && bucket[devID] == peer {
		delete(bucket, devID)
		removed = true
		if len(bucket) == 0 {
			delete(h.users, userID)
		}
	}
	h.mu.Unlock()
	if removed {
		h.broadcastPeers(userID)
	}
}

func (h *Hub) broadcastPeers(userID string) {
	peers := h.ListPeers(userID)
	h.mu.RLock()
	bucket := h.users[userID]
	conns := make([]*peerConn, 0, len(bucket))
	for _, p := range bucket {
		conns = append(conns, p)
	}
	h.mu.RUnlock()

	msg := Envelope{Type: "peers", Peers: peers}
	for _, p := range conns {
		_ = p.sendJSON(msg)
	}
}

func (h *Hub) relay(userID, targetID string, env Envelope) bool {
	h.mu.RLock()
	var target *peerConn
	if bucket := h.users[userID]; bucket != nil {
		target = bucket[targetID]
	}
	h.mu.RUnlock()
	if target == nil {
		return false
	}
	return target.sendJSON(env) == nil
}

func trimStrings(in []string, maxCount int) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, min(len(in), maxCount))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || len(s) > 128 {
			continue
		}
		out = append(out, s)
		if len(out) >= maxCount {
			break
		}
	}
	return out
}

func remoteClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(first)
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return strings.Trim(host, "[]")
}
