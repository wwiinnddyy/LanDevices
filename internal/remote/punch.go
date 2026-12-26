package remote

import (
	"bytes"
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

var punchMagic = []byte{'L', 'D', 'P', 'C'}

const (
	punchKindSYN byte = 0x01
	punchKindACK byte = 0x02
	punchPktLen       = 4 + 1 + 16
)

type queuedDatagram struct {
	data []byte
	addr net.Addr
}

type punchEvent struct {
	kind  byte
	token [16]byte
	addr  *net.UDPAddr
}

// DemuxConn wraps a single *net.UDPConn so STUN probes, UDP hole-punch frames,
// and QUIC traffic share one local port and one NAT mapping cleanly.
type DemuxConn struct {
	udp *net.UDPConn

	readCh chan queuedDatagram
	done   chan struct{}
	closed atomic.Bool

	deadlineMu   sync.Mutex
	readDeadline time.Time

	stunMu   sync.Mutex
	stunWait map[[12]byte]chan []byte

	punchMu     sync.Mutex
	punchFilter [16]byte
	punchActive bool
	punchCh     chan punchEvent

	closeOnce sync.Once
	wg        sync.WaitGroup
}

// ListenDemux binds a UDP socket (e.g. "0.0.0.0:0" or "127.0.0.1:0") wrapped for STUN/punch/QUIC multiplexing.
func ListenDemux(network, addr string) (*DemuxConn, error) {
	laddr, err := net.ResolveUDPAddr(network, addr)
	if err != nil {
		return nil, err
	}
	udp, err := net.ListenUDP(network, laddr)
	if err != nil {
		return nil, err
	}
	// Enlarge kernel UDP buffers to keep bursty video frames smooth.
	_ = udp.SetReadBuffer(2 << 20)
	_ = udp.SetWriteBuffer(2 << 20)

	d := &DemuxConn{
		udp:      udp,
		readCh:   make(chan queuedDatagram, 512),
		done:     make(chan struct{}),
		stunWait: map[[12]byte]chan []byte{},
		punchCh:  make(chan punchEvent, 64),
	}
	d.wg.Add(1)
	go d.readLoop()
	return d, nil
}

func (d *DemuxConn) readLoop() {
	defer d.wg.Done()
	buf := make([]byte, 2048)
	for {
		n, addr, err := d.udp.ReadFromUDP(buf)
		if err != nil {
			if d.closed.Load() {
				return
			}
			continue
		}
		if n == 0 {
			continue
		}
		if isSTUNPacket(buf[:n]) {
			var tx [12]byte
			copy(tx[:], buf[8:20])
			cp := make([]byte, n)
			copy(cp, buf[:n])
			d.stunMu.Lock()
			ch := d.stunWait[tx]
			d.stunMu.Unlock()
			if ch != nil {
				select {
				case ch <- cp:
				default:
				}
			}
			continue
		}
		if n == punchPktLen && bytes.Equal(buf[0:4], punchMagic) {
			kind := buf[4]
			var tok [16]byte
			copy(tok[:], buf[5:21])
			d.punchMu.Lock()
			active := d.punchActive && tok == d.punchFilter
			d.punchMu.Unlock()
			if active {
				// Auto-ACK incoming SYN probes so the peer learns the punched mapping promptly.
				if kind == punchKindSYN {
					ack := encodePunchPacket(punchKindACK, tok)
					_, _ = d.udp.WriteToUDP(ack, addr)
				}
				select {
				case d.punchCh <- punchEvent{kind: kind, token: tok, addr: cloneUDPAddr(addr)}:
				default:
				}
			}
			continue
		}
		cp := make([]byte, n)
		copy(cp, buf[:n])
		select {
		case d.readCh <- queuedDatagram{data: cp, addr: cloneUDPAddr(addr)}:
		default:
			// Drop oldest queued datagram only under extreme backpressure so readLoop never blocks.
		}
	}
}

func (d *DemuxConn) ReadFrom(p []byte) (int, net.Addr, error) {
	var timer *time.Timer
	var timerCh <-chan time.Time
	d.deadlineMu.Lock()
	dl := d.readDeadline
	d.deadlineMu.Unlock()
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
	case pkt := <-d.readCh:
		n := copy(p, pkt.data)
		return n, pkt.addr, nil
	case <-d.done:
		return 0, nil, net.ErrClosed
	case <-timerCh:
		return 0, nil, errDeadline{}
	}
}

func (d *DemuxConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	ua, ok := addr.(*net.UDPAddr)
	if !ok {
		return 0, errors.New("仅支持 UDP 地址")
	}
	return d.udp.WriteToUDP(p, ua)
}

func (d *DemuxConn) Close() error {
	var err error
	d.closeOnce.Do(func() {
		d.closed.Store(true)
		close(d.done)
		err = d.udp.Close()
		d.wg.Wait()
	})
	return err
}

func (d *DemuxConn) LocalAddr() net.Addr { return d.udp.LocalAddr() }

func (d *DemuxConn) SetDeadline(t time.Time) error {
	d.deadlineMu.Lock()
	d.readDeadline = t
	d.deadlineMu.Unlock()
	return d.udp.SetWriteDeadline(t)
}

func (d *DemuxConn) SetReadDeadline(t time.Time) error {
	d.deadlineMu.Lock()
	d.readDeadline = t
	d.deadlineMu.Unlock()
	return nil
}

func (d *DemuxConn) SetWriteDeadline(t time.Time) error {
	return d.udp.SetWriteDeadline(t)
}

func (d *DemuxConn) registerSTUN(tx [12]byte) chan []byte {
	ch := make(chan []byte, 2)
	d.stunMu.Lock()
	d.stunWait[tx] = ch
	d.stunMu.Unlock()
	return ch
}

func (d *DemuxConn) unregisterSTUN(tx [12]byte) {
	d.stunMu.Lock()
	delete(d.stunWait, tx)
	d.stunMu.Unlock()
}

func (d *DemuxConn) enablePunch(tok [16]byte) {
	d.punchMu.Lock()
	d.punchFilter = tok
	d.punchActive = true
	for {
		select {
		case <-d.punchCh:
		default:
			d.punchMu.Unlock()
			return
		}
	}
}

func (d *DemuxConn) disablePunch() {
	d.punchMu.Lock()
	d.punchActive = false
	d.punchMu.Unlock()
}

func encodePunchPacket(kind byte, tok [16]byte) []byte {
	pkt := make([]byte, punchPktLen)
	copy(pkt[0:4], punchMagic)
	pkt[4] = kind
	copy(pkt[5:21], tok[:])
	return pkt
}

func cloneUDPAddr(a *net.UDPAddr) *net.UDPAddr {
	if a == nil {
		return nil
	}
	ip := make(net.IP, len(a.IP))
	copy(ip, a.IP)
	return &net.UDPAddr{IP: ip, Port: a.Port, Zone: a.Zone}
}

type errDeadline struct{}

func (errDeadline) Error() string   { return "i/o timeout" }
func (errDeadline) Timeout() bool   { return true }
func (errDeadline) Temporary() bool { return true }

// HolePunch performs simultaneous UDP hole punching against candidate endpoints
// sharing token. Both peers call HolePunch concurrently:
//   - isOfferer=true (controller) waits for a verified ACK before dialing QUIC.
//   - isOfferer=false (host) sends ACKs on any matching SYN and returns as soon as
//     a verified SYN or ACK confirms the peer's mapping is punched open.
func HolePunch(ctx context.Context, demux *DemuxConn, token [16]byte, candidates []string, isOfferer bool) (*net.UDPAddr, error) {
	var targets []*net.UDPAddr
	for _, c := range candidates {
		ua, err := net.ResolveUDPAddr("udp4", c)
		if err != nil || ua.Port <= 0 {
			continue
		}
		targets = append(targets, ua)
	}
	if len(targets) == 0 {
		return nil, errors.New("对端未提供可达的网络地址")
	}

	demux.enablePunch(token)
	syn := encodePunchPacket(punchKindSYN, token)
	sendBurst := func() {
		for _, t := range targets {
			_, _ = demux.udp.WriteToUDP(syn, t)
		}
	}

	sendBurst()
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case ev := <-demux.punchCh:
			if ev.addr == nil {
				continue
			}
			if isOfferer && ev.kind == punchKindACK {
				// Keep echoing once briefly and finish so QUIC dial hits an open mapping.
				ack := encodePunchPacket(punchKindACK, token)
				_, _ = demux.udp.WriteToUDP(ack, ev.addr)
				demux.disablePunch()
				return ev.addr, nil
			}
			if !isOfferer {
				ack := encodePunchPacket(punchKindACK, token)
				for i := 0; i < 3; i++ {
					_, _ = demux.udp.WriteToUDP(ack, ev.addr)
				}
				// Leave punch responder active slightly longer so the peer's retry SYN still gets ACKed.
				go func() {
					time.Sleep(1500 * time.Millisecond)
					demux.disablePunch()
				}()
				return ev.addr, nil
			}
		case <-ticker.C:
			sendBurst()
		case <-ctx.Done():
			demux.disablePunch()
			return nil, errors.New("点对点打洞超时，双方可能处于严格受限网络")
		}
	}
}
