package remote

import (
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// RelayAddr is a synthetic net.Addr identifying the opaque encrypted peer behind the relay.
type RelayAddr string

func (RelayAddr) Network() string { return "relay" }
func (a RelayAddr) String() string { return string(a) }

// RelayPacketConn adapts a binary WebSocket stream to net.PacketConn so quic-go
// runs the exact same end-to-end encrypted TLS 1.3 session over the relay when
// direct UDP hole punching fails (symmetric NAT fallback). The relay server
// forwards opaque ciphertext frames and never sees TLS keys or desktop pixels.
type RelayPacketConn struct {
	ws      *websocket.Conn
	peer    net.Addr
	local   net.Addr
	writeMu sync.Mutex

	readCh     chan []byte
	done       chan struct{}
	closed     atomic.Bool
	deadlineMu sync.Mutex
	readDL     time.Time
	closeOnce  sync.Once
	wg         sync.WaitGroup
}

// NewRelayPacketConn wraps an established WebSocket connection as a net.PacketConn.
func NewRelayPacketConn(ws *websocket.Conn, localTag, peerTag string) *RelayPacketConn {
	r := &RelayPacketConn{
		ws:     ws,
		local:  RelayAddr(localTag),
		peer:   RelayAddr(peerTag),
		readCh: make(chan []byte, 512),
		done:   make(chan struct{}),
	}
	r.wg.Add(1)
	go r.readLoop()
	return r
}

func (r *RelayPacketConn) readLoop() {
	defer r.wg.Done()
	defer r.Close()
	for {
		mt, data, err := r.ws.ReadMessage()
		if err != nil {
			return
		}
		if mt != websocket.BinaryMessage || len(data) == 0 {
			continue
		}
		cp := make([]byte, len(data))
		copy(cp, data)
		select {
		case r.readCh <- cp:
		case <-r.done:
			return
		default:
			// Drop oldest burst frame under extreme congestion so QUIC handles loss recovery cleanly.
		}
	}
}

func (r *RelayPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	var timer *time.Timer
	var timerCh <-chan time.Time
	r.deadlineMu.Lock()
	dl := r.readDL
	r.deadlineMu.Unlock()
	if !dl.IsZero() {
		rem := time.Until(dl)
		if rem <= 0 {
			return 0, nil, errDeadline{}
		}
		timer = time.NewTimer(rem)
		defer timer.Stop()
		timerCh = timer.C
	}
	select {
	case data := <-r.readCh:
		return copy(p, data), r.peer, nil
	case <-r.done:
		return 0, nil, net.ErrClosed
	case <-timerCh:
		return 0, nil, errDeadline{}
	}
}

func (r *RelayPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	if r.closed.Load() {
		return 0, net.ErrClosed
	}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	_ = r.ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := r.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (r *RelayPacketConn) Close() error {
	var err error
	r.closeOnce.Do(func() {
		r.closed.Store(true)
		close(r.done)
		err = r.ws.Close()
	})
	return err
}

func (r *RelayPacketConn) LocalAddr() net.Addr { return r.local }

func (r *RelayPacketConn) SetDeadline(t time.Time) error {
	r.deadlineMu.Lock()
	r.readDL = t
	r.deadlineMu.Unlock()
	return r.ws.SetWriteDeadline(t)
}

func (r *RelayPacketConn) SetReadDeadline(t time.Time) error {
	r.deadlineMu.Lock()
	r.readDL = t
	r.deadlineMu.Unlock()
	return nil
}

func (r *RelayPacketConn) SetWriteDeadline(t time.Time) error {
	return r.ws.SetWriteDeadline(t)
}

// PeerAddr returns the synthetic relay destination address for quic.Transport.Dial.
func (r *RelayPacketConn) PeerAddr() net.Addr {
	if r.peer == nil {
		return RelayAddr("peer")
	}
	return r.peer
}
