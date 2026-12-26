package patrol

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	maxFrameBytes = 4 << 20 // 4 MiB per JPEG frame
	maxCtrlBytes  = 16 << 10
	writeWait     = 8 * time.Second
	pongWait      = 60 * time.Second
	pingPeriod    = 25 * time.Second
)

// ConfigureMsg tells an agent whether to stream and at what profile.
type ConfigureMsg struct {
	Type    string `json:"type"`
	Active  bool   `json:"active"`
	FPS     int    `json:"fps"`
	Quality int    `json:"quality"`
	Width   int    `json:"width"`
}

// InputEvent mirrors normalized mouse/keyboard events forwarded to an agent.
type InputEvent struct {
	Kind    string  `json:"k"`
	NX      float64 `json:"x,omitempty"`
	NY      float64 `json:"y,omitempty"`
	Button  int     `json:"b,omitempty"`
	DX      float64 `json:"dx,omitempty"`
	DY      float64 `json:"dy,omitempty"`
	HIDCode uint16  `json:"c,omitempty"`
}

// InputMsg wraps a viewer input event for transmission to an agent.
type InputMsg struct {
	Type  string     `json:"type"`
	Event InputEvent `json:"event"`
}

// StatusMsg notifies console viewers when the target device connects or disconnects.
type StatusMsg struct {
	Type         string `json:"type"`
	Online       bool   `json:"online"`
	AllowPatrol  bool   `json:"allow_patrol"`
	AllowControl bool   `json:"allow_control"`
	Width        int    `json:"width,omitempty"`
	Height       int    `json:"height,omitempty"`
	Message      string `json:"message,omitempty"`
}

// DeviceState summarizes an agent's live patrol capability.
type DeviceState struct {
	DeviceID     string `json:"device_id"`
	Online       bool   `json:"online"`
	AllowPatrol  bool   `json:"allow_patrol"`
	AllowControl bool   `json:"allow_control"`
	Viewers      int    `json:"viewers"`
}

type agentHelloMsg struct {
	Type         string `json:"type"`
	AllowPatrol  bool   `json:"allow_patrol"`
	AllowControl bool   `json:"allow_control"`
	Width        int    `json:"width,omitempty"`
	Height       int    `json:"height,omitempty"`
}

type viewerClientMsg struct {
	Type  string     `json:"type"`
	Mode  string     `json:"mode,omitempty"`
	Event InputEvent `json:"event,omitempty"`
}

type agentConn struct {
	deviceID     string
	conn         *websocket.Conn
	mu           sync.Mutex
	allowPatrol  bool
	allowControl bool
	width        int
	height       int
	closed       chan struct{}
}

func (a *agentConn) writeJSON(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return a.writeRaw(websocket.TextMessage, data)
}

func (a *agentConn) writeRaw(msgType int, data []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_ = a.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return a.conn.WriteMessage(msgType, data)
}

type viewerConn struct {
	conn       *websocket.Conn
	mu         sync.Mutex
	mode       string // "wall" or "focus"
	canControl bool
	frames     chan []byte
	done       chan struct{}
	closeOnce  sync.Once
}

func (v *viewerConn) writeJSON(msg any) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = v.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return v.conn.WriteMessage(websocket.TextMessage, data)
}

func (v *viewerConn) writeFrame(frame []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = v.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return v.conn.WriteMessage(websocket.BinaryMessage, frame)
}

func (v *viewerConn) close() {
	v.closeOnce.Do(func() {
		close(v.done)
		_ = v.conn.Close()
	})
}

// Hub relays screen frames and gated input events between outbound device agents
// and authenticated console viewers.
type Hub struct {
	mu       sync.RWMutex
	agents   map[string]*agentConn
	viewers  map[string]map[*viewerConn]struct{}
	upgrader websocket.Upgrader
}

// NewHub creates a new patrol relay hub.
func NewHub() *Hub {
	return &Hub{
		agents:  map[string]*agentConn{},
		viewers: map[string]map[*viewerConn]struct{}{},
		upgrader: websocket.Upgrader{
			ReadBufferSize:  16 << 10,
			WriteBufferSize: 64 << 10,
			CheckOrigin:     allowSameOrLocalOrigin,
		},
	}
}

func allowSameOrLocalOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	host := u.Hostname()
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// OnlineStates returns live patrol status for the subset of candidate device IDs that are connected.
func (h *Hub) OnlineStates(candidateIDs map[string]struct{}) []DeviceState {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var out []DeviceState
	for id, ag := range h.agents {
		if _, ok := candidateIDs[id]; !ok {
			continue
		}
		out = append(out, DeviceState{
			DeviceID:     id,
			Online:       true,
			AllowPatrol:  ag.allowPatrol,
			AllowControl: ag.allowControl,
			Viewers:      len(h.viewers[id]),
		})
	}
	return out
}

// ServeAgentWS handles the outbound WebSocket connection from an enrolled desktop client.
func (h *Hub) ServeAgentWS(w http.ResponseWriter, r *http.Request, deviceID string) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	// Clear inherited HTTP server deadlines for long-lived streaming.
	if raw := conn.UnderlyingConn(); raw != nil {
		_ = raw.SetDeadline(time.Time{})
	}
	conn.SetReadLimit(maxFrameBytes)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	ag := &agentConn{
		deviceID:     deviceID,
		conn:         conn,
		allowPatrol:  true,
		allowControl: true,
		closed:       make(chan struct{}),
	}

	h.mu.Lock()
	if prev := h.agents[deviceID]; prev != nil {
		_ = prev.conn.Close()
	}
	h.agents[deviceID] = ag
	cfg, hasViewers := h.computeConfigLocked(deviceID)
	h.mu.Unlock()

	h.broadcastStatus(deviceID, ag, true, "")
	if hasViewers {
		_ = ag.writeJSON(cfg)
	}

	// Keepalive ping goroutine
	go func() {
		ticker := time.NewTicker(pingPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-ag.closed:
				return
			case <-ticker.C:
				if err := ag.writeRaw(websocket.PingMessage, nil); err != nil {
					_ = conn.Close()
					return
				}
			}
		}
	}()

	defer func() {
		close(ag.closed)
		_ = conn.Close()
		h.mu.Lock()
		if h.agents[deviceID] == ag {
			delete(h.agents, deviceID)
			h.mu.Unlock()
			h.broadcastStatus(deviceID, nil, false, "设备已断开巡视通道")
		} else {
			h.mu.Unlock()
		}
	}()

	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		switch msgType {
		case websocket.BinaryMessage:
			h.mu.RLock()
			allowed := ag.allowPatrol
			h.mu.RUnlock()
			if allowed {
				h.fanoutFrame(deviceID, data)
			}
		case websocket.TextMessage:
			var hello agentHelloMsg
			if err := json.Unmarshal(data, &hello); err == nil && hello.Type == "hello" {
				h.mu.Lock()
				ag.allowPatrol = hello.AllowPatrol
				ag.allowControl = hello.AllowControl
				if hello.Width > 0 {
					ag.width = hello.Width
				}
				if hello.Height > 0 {
					ag.height = hello.Height
				}
				cfg, _ := h.computeConfigLocked(deviceID)
				h.mu.Unlock()
				_ = ag.writeJSON(cfg)
				h.broadcastStatus(deviceID, ag, true, "")
			}
		}
	}
}

// ServeViewerWS handles a browser console viewer subscribing to a device's patrol stream.
func (h *Hub) ServeViewerWS(w http.ResponseWriter, r *http.Request, deviceID string, mode string, canControl bool) {
	if mode != "focus" {
		mode = "wall"
	}
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	if raw := conn.UnderlyingConn(); raw != nil {
		_ = raw.SetDeadline(time.Time{})
	}
	conn.SetReadLimit(maxCtrlBytes)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	vc := &viewerConn{
		conn:       conn,
		mode:       mode,
		canControl: canControl,
		frames:     make(chan []byte, 1), // drop stale frames instead of queueing latency
		done:       make(chan struct{}),
	}

	h.mu.Lock()
	if h.viewers[deviceID] == nil {
		h.viewers[deviceID] = map[*viewerConn]struct{}{}
	}
	h.viewers[deviceID][vc] = struct{}{}
	ag := h.agents[deviceID]
	cfg, _ := h.computeConfigLocked(deviceID)
	h.mu.Unlock()

	if ag != nil {
		_ = vc.writeJSON(StatusMsg{
			Type:         "status",
			Online:       true,
			AllowPatrol:  ag.allowPatrol,
			AllowControl: ag.allowControl,
			Width:        ag.width,
			Height:       ag.height,
		})
		_ = ag.writeJSON(cfg)
	} else {
		_ = vc.writeJSON(StatusMsg{
			Type:    "status",
			Online:  false,
			Message: "目标设备暂未建立巡视连接",
		})
	}

	// Writer goroutine for latest JPEG frames and keepalive pings
	go func() {
		ticker := time.NewTicker(pingPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-vc.done:
				return
			case frame := <-vc.frames:
				if err := vc.writeFrame(frame); err != nil {
					vc.close()
					return
				}
			case <-ticker.C:
				vc.mu.Lock()
				_ = vc.conn.SetWriteDeadline(time.Now().Add(writeWait))
				err := vc.conn.WriteMessage(websocket.PingMessage, nil)
				vc.mu.Unlock()
				if err != nil {
					vc.close()
					return
				}
			}
		}
	}()

	defer func() {
		vc.close()
		h.mu.Lock()
		if set := h.viewers[deviceID]; set != nil {
			delete(set, vc)
			if len(set) == 0 {
				delete(h.viewers, deviceID)
			}
		}
		ag := h.agents[deviceID]
		cfg, _ := h.computeConfigLocked(deviceID)
		h.mu.Unlock()
		if ag != nil {
			_ = ag.writeJSON(cfg)
		}
	}()

	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		if msgType != websocket.TextMessage {
			continue
		}
		var msg viewerClientMsg
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		switch msg.Type {
		case "mode":
			if msg.Mode == "focus" || msg.Mode == "wall" {
				h.mu.Lock()
				vc.mode = msg.Mode
				ag := h.agents[deviceID]
				cfg, _ := h.computeConfigLocked(deviceID)
				h.mu.Unlock()
				if ag != nil {
					_ = ag.writeJSON(cfg)
				}
			}
		case "input":
			if !vc.canControl {
				continue
			}
			h.mu.RLock()
			ag := h.agents[deviceID]
			allowed := ag != nil && ag.allowControl && ag.allowPatrol
			h.mu.RUnlock()
			if allowed {
				_ = ag.writeJSON(InputMsg{Type: "input", Event: msg.Event})
			}
		}
	}
}

func (h *Hub) computeConfigLocked(deviceID string) (ConfigureMsg, bool) {
	ag := h.agents[deviceID]
	set := h.viewers[deviceID]
	if ag == nil || !ag.allowPatrol || len(set) == 0 {
		return ConfigureMsg{Type: "configure", Active: false}, len(set) > 0
	}
	wantFocus := false
	for v := range set {
		if v.mode == "focus" {
			wantFocus = true
			break
		}
	}
	if wantFocus {
		return ConfigureMsg{Type: "configure", Active: true, FPS: 12, Quality: 68, Width: 1280}, true
	}
	return ConfigureMsg{Type: "configure", Active: true, FPS: 2, Quality: 52, Width: 480}, true
}

func (h *Hub) fanoutFrame(deviceID string, data []byte) {
	// Make a safe read-only copy so concurrent viewers never share mutable read buffer slices.
	frame := make([]byte, len(data))
	copy(frame, data)

	h.mu.RLock()
	set := h.viewers[deviceID]
	targets := make([]*viewerConn, 0, len(set))
	for v := range set {
		targets = append(targets, v)
	}
	h.mu.RUnlock()

	for _, v := range targets {
		select {
		case v.frames <- frame:
		default:
			// Replace stale frame with the newest frame.
			select {
			case <-v.frames:
			default:
			}
			select {
			case v.frames <- frame:
			default:
			}
		}
	}
}

func (h *Hub) broadcastStatus(deviceID string, ag *agentConn, online bool, message string) {
	msg := StatusMsg{Type: "status", Online: online, Message: message}
	if ag != nil {
		msg.AllowPatrol = ag.allowPatrol
		msg.AllowControl = ag.allowControl
		msg.Width = ag.width
		msg.Height = ag.height
	}
	h.mu.RLock()
	set := h.viewers[deviceID]
	targets := make([]*viewerConn, 0, len(set))
	for v := range set {
		targets = append(targets, v)
	}
	h.mu.RUnlock()
	for _, v := range targets {
		_ = v.writeJSON(msg)
	}
}
