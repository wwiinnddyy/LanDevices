package relay

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	maxRelayFrameBytes = 128 << 10 // Opaque QUIC datagrams fit comfortably under 128 KiB.
	writeWait          = 8 * time.Second
	idleWait           = 45 * time.Second
)

type slot struct {
	userID  string
	host    *websocket.Conn
	client  *websocket.Conn
	hostMu  sync.Mutex
	cliMu   sync.Mutex
	created time.Time
}

// Hub pairs two authenticated WebSocket endpoints sharing (userID, sessionID)
// and forwards opaque end-to-end encrypted QUIC/TLS 1.3 datagrams between them.
// The relay cannot inspect or decrypt desktop pixels, clipboard, or files.
type Hub struct {
	mu       sync.Mutex
	sessions map[string]*slot
}

// NewHub creates an empty encrypted relay hub.
func NewHub() *Hub {
	return &Hub{sessions: map[string]*slot{}}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  32 << 10,
	WriteBufferSize: 32 << 10,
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

// ServeWS upgrades one leg ("host" or "client") of a same-account relay session.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request, userID, sessionID, role string) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" || len(sessionID) > 96 || (role != "host" && role != "client") {
		http.Error(w, "invalid relay session", http.StatusBadRequest)
		return
	}

	key := userID + "\x00" + sessionID
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(maxRelayFrameBytes)

	h.mu.Lock()
	h.gcLocked()
	sl := h.sessions[key]
	if sl == nil {
		sl = &slot{userID: userID, created: time.Now()}
		h.sessions[key] = sl
	}
	if role == "host" {
		if sl.host != nil {
			_ = sl.host.Close()
		}
		sl.host = conn
	} else {
		if sl.client != nil {
			_ = sl.client.Close()
		}
		sl.client = conn
	}
	h.mu.Unlock()

	defer func() {
		_ = conn.Close()
		h.mu.Lock()
		if cur := h.sessions[key]; cur == sl {
			var other *websocket.Conn
			if role == "host" && sl.host == conn {
				sl.host = nil
				other = sl.client
			} else if role == "client" && sl.client == conn {
				sl.client = nil
				other = sl.host
			}
			if sl.host == nil && sl.client == nil {
				delete(h.sessions, key)
			}
			if other != nil {
				_ = other.Close()
			}
		}
		h.mu.Unlock()
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(idleWait))
		mt, data, rErr := conn.ReadMessage()
		if rErr != nil {
			return
		}
		if mt != websocket.BinaryMessage || len(data) == 0 {
			continue
		}
		h.mu.Lock()
		var peer *websocket.Conn
		var pMu *sync.Mutex
		if role == "host" {
			peer = sl.client
			pMu = &sl.cliMu
		} else {
			peer = sl.host
			pMu = &sl.hostMu
		}
		h.mu.Unlock()

		if peer == nil {
			// Drop early handshake packet gracefully while the other leg finishes upgrading.
			continue
		}
		pMu.Lock()
		_ = peer.SetWriteDeadline(time.Now().Add(writeWait))
		wErr := peer.WriteMessage(websocket.BinaryMessage, data)
		pMu.Unlock()
		if wErr != nil {
			return
		}
	}
}

func (h *Hub) gcLocked() {
	cutoff := time.Now().Add(-3 * time.Minute)
	for k, sl := range h.sessions {
		if sl.host == nil && sl.client == nil && sl.created.Before(cutoff) {
			delete(h.sessions, k)
		}
	}
}
