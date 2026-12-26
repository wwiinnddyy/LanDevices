package remote

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

// ClientStats reports live built-in remote viewing telemetry.
type ClientStats struct {
	Connected       bool
	PeerAddr        string
	HostName        string
	Platform        string
	PeerFingerprint string
	RemoteWidth     int
	RemoteHeight    int
	FPS             float64
	RTTMs           int64
	KBytesPerSec    float64
	FramesReceived  uint64
}

// ClientCallbacks receives decoded frames and disconnect notifications off the UI thread.
type ClientCallbacks struct {
	ReceiveDir     string
	OnFrame        func(img *image.RGBA)
	OnStats        func(stats ClientStats)
	OnDisconnect   func(err error)
	OnClipboard    func(text string)
	OnFileReceived func(name, path string)
	OnFileAck      func(name string, ok bool, errMsg string)
}

// Client connects directly to another LanDevices Host over QUIC + TLS 1.3 (no relay).
type Client struct {
	mu           sync.Mutex
	conn         *quic.Conn
	ctrlStream   *quic.Stream
	ownedTr      *quic.Transport
	ownedPktConn net.PacketConn
	writeMu      sync.Mutex
	cancel       context.CancelFunc
	stats        ClientStats
	cb           ClientCallbacks
	canvas       *image.RGBA
	wg           sync.WaitGroup
}

// NewClient creates a built-in QUIC remote viewer client.
func NewClient() *Client {
	return &Client{}
}

// Connect authenticates directly against hostAddr using password.
// When expectedFingerprint is non-empty, TLS rejects any peer whose SHA-256 fingerprint differs.
func (c *Client) Connect(ctx context.Context, rawAddr, password, expectedFingerprint, clientName string, cb ClientCallbacks) (ClientStats, error) {
	normAddr, _, _, err := ValidateDirectAddress(rawAddr)
	if err != nil {
		return ClientStats{}, err
	}
	if err := ValidateConnectionPassword(password); err != nil {
		return ClientStats{}, err
	}
	dialFn := func(dCtx context.Context, tlsCfg *tls.Config, qCfg *quic.Config) (*quic.Conn, error) {
		return quic.DialAddr(dCtx, normAddr, tlsCfg, qCfg)
	}
	return c.connectQUIC(ctx, dialFn, nil, nil, normAddr, password, expectedFingerprint, clientName, cb)
}

// ConnectPunched dials peerAddr over an already hole-punched DemuxConn socket,
// pinning the host's ephemeral TLS certificate fingerprint and authenticating with a one-time secret.
func (c *Client) ConnectPunched(ctx context.Context, demux *DemuxConn, peerAddr *net.UDPAddr, secret, expectedFingerprint, clientName string, cb ClientCallbacks) (ClientStats, error) {
	return c.ConnectPacketConn(ctx, demux, peerAddr, secret, expectedFingerprint, clientName, cb)
}

// ConnectPacketConn dials peerAddr over any net.PacketConn (DemuxConn or RelayPacketConn)
// using identical end-to-end TLS 1.3 certificate fingerprint pinning and one-time auth.
func (c *Client) ConnectPacketConn(ctx context.Context, pktConn net.PacketConn, peerAddr net.Addr, secret, expectedFingerprint, clientName string, cb ClientCallbacks) (ClientStats, error) {
	if pktConn == nil || peerAddr == nil {
		return ClientStats{}, errors.New("缺少穿透或中继连接参数")
	}
	if secret == "" {
		return ClientStats{}, errors.New("缺少一次性会话凭据")
	}
	tr := &quic.Transport{Conn: pktConn}
	dialFn := func(dCtx context.Context, tlsCfg *tls.Config, qCfg *quic.Config) (*quic.Conn, error) {
		return tr.Dial(dCtx, peerAddr, tlsCfg, qCfg)
	}
	stats, err := c.connectQUIC(ctx, dialFn, tr, pktConn, peerAddr.String(), secret, expectedFingerprint, clientName, cb)
	if err != nil {
		_ = pktConn.Close()
		_ = tr.Close()
		return ClientStats{}, err
	}
	return stats, nil
}

func (c *Client) connectQUIC(
	ctx context.Context,
	dialFn func(context.Context, *tls.Config, *quic.Config) (*quic.Conn, error),
	ownedTr *quic.Transport,
	ownedPktConn net.PacketConn,
	displayAddr, password, expectedFingerprint, clientName string,
	cb ClientCallbacks,
) (ClientStats, error) {
	c.Disconnect()

	var peerFP string
	wantFP := strings.ToUpper(strings.TrimSpace(expectedFingerprint))
	tlsCfg := &tls.Config{
		InsecureSkipVerify: true, // Verified via VerifyPeerCertificate SHA-256 fingerprint pinning below.
		NextProtos:         []string{ALPN},
		MinVersion:         tls.VersionTLS13,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("对端未提供 TLS 证书")
			}
			fp := certFingerprint(rawCerts[0])
			if wantFP != "" && fp != wantFP {
				return fmt.Errorf("对端证书指纹不匹配（期望 %s，实际 %s）", wantFP, fp)
			}
			peerFP = fp
			return nil
		},
	}
	qCfg := &quic.Config{
		KeepAlivePeriod: 5 * time.Second,
		MaxIdleTimeout:  30 * time.Second,
	}

	dialCtx, cancelDial := context.WithTimeout(ctx, 8*time.Second)
	defer cancelDial()
	conn, err := dialFn(dialCtx, tlsCfg, qCfg)
	if err != nil {
		return ClientStats{}, fmt.Errorf("直连 %s 失败：%w", displayAddr, err)
	}
	ctrlStream, err := conn.OpenStreamSync(dialCtx)
	if err != nil {
		_ = conn.CloseWithError(0, "open control stream failed")
		return ClientStats{}, fmt.Errorf("创建控制流失败：%w", err)
	}

	if err := writeJSON(ctrlStream, msgAuthReq, authRequest{
		Password:   password,
		ClientName: clientName,
	}); err != nil {
		_ = conn.CloseWithError(0, "auth send failed")
		return ClientStats{}, fmt.Errorf("发送认证请求失败：%w", err)
	}

	mt, body, err := readMsg(ctrlStream)
	if err != nil || mt != msgAuthResp {
		_ = conn.CloseWithError(0, "auth read failed")
		return ClientStats{}, errors.New("读取对端认证响应失败")
	}
	var resp authResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		_ = conn.CloseWithError(0, "auth decode failed")
		return ClientStats{}, errors.New("认证响应格式无效")
	}
	if !resp.OK {
		_ = conn.CloseWithError(0, "auth rejected")
		if resp.Error == "" {
			resp.Error = "对端拒绝了连接"
		}
		return ClientStats{}, errors.New(resp.Error)
	}

	sessCtx, cancel := context.WithCancel(context.Background())
	stats := ClientStats{
		Connected:       true,
		PeerAddr:        displayAddr,
		HostName:        resp.HostName,
		Platform:        resp.Platform,
		PeerFingerprint: peerFP,
		RemoteWidth:     resp.Width,
		RemoteHeight:    resp.Height,
	}

	c.mu.Lock()
	c.conn = conn
	c.ctrlStream = ctrlStream
	c.ownedTr = ownedTr
	c.ownedPktConn = ownedPktConn
	c.cancel = cancel
	c.stats = stats
	c.cb = cb
	c.canvas = nil
	c.mu.Unlock()

	c.wg.Add(3)
	go c.recvFrames(sessCtx, conn)
	go c.recvControl(sessCtx, ctrlStream)
	go c.pingLoop(sessCtx, ctrlStream)

	return stats, nil
}

// SendInput sends a normalized mouse/keyboard event over the reliable QUIC control stream.
func (c *Client) SendInput(ev InputEvent) error {
	c.mu.Lock()
	s := c.ctrlStream
	c.mu.Unlock()
	if s == nil {
		return errors.New("尚未建立远程连接")
	}
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return writeMsg(s, msgInput, data)
}

// SendClipboard pushes UTF-8 text to the remote host over the encrypted control stream.
func (c *Client) SendClipboard(text string) error {
	if len(text) > maxClipboardBytes {
		return errors.New("剪贴板文本超过上限（256 KB）")
	}
	c.mu.Lock()
	s := c.ctrlStream
	c.mu.Unlock()
	if s == nil {
		return errors.New("尚未建立远程连接")
	}
	data, err := json.Marshal(clipPayload{Text: text})
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return writeMsg(s, msgClipSync, data)
}

// SendFile streams a local file to the remote host with SHA-256 integrity verification.
func (c *Client) SendFile(filePath string, onProgress func(sent, total int64)) (string, error) {
	c.mu.Lock()
	s := c.ctrlStream
	c.mu.Unlock()
	if s == nil {
		return "", errors.New("尚未建立远程连接")
	}
	return streamFileChunks(filePath, func(mt byte, payload []byte) error {
		c.writeMu.Lock()
		defer c.writeMu.Unlock()
		return writeMsg(s, mt, payload)
	}, onProgress)
}

// Stats returns a snapshot of the live viewer telemetry.
func (c *Client) Stats() ClientStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stats
}

// Disconnect closes the active QUIC remote session and waits for background readers to exit.
func (c *Client) Disconnect() {
	c.mu.Lock()
	conn := c.conn
	ctrl := c.ctrlStream
	ownedTr := c.ownedTr
	ownedPktConn := c.ownedPktConn
	cancel := c.cancel
	if conn == nil && ctrl == nil && cancel == nil && ownedTr == nil && ownedPktConn == nil {
		c.mu.Unlock()
		return
	}
	c.conn = nil
	c.ctrlStream = nil
	c.ownedTr = nil
	c.ownedPktConn = nil
	c.cancel = nil
	c.stats.Connected = false
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if ctrl != nil {
		_ = ctrl.Close()
	}
	if conn != nil {
		_ = conn.CloseWithError(0, "client disconnected")
	}
	c.wg.Wait()
	if ownedPktConn != nil {
		_ = ownedPktConn.Close()
	}
	if ownedTr != nil {
		_ = ownedTr.Close()
	}
}

func (c *Client) notifyDisconnect(err error) {
	c.mu.Lock()
	if !c.stats.Connected {
		c.mu.Unlock()
		return
	}
	c.stats.Connected = false
	cb := c.cb
	cancel := c.cancel
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if cb.OnDisconnect != nil {
		cb.OnDisconnect(err)
	}
}

func (c *Client) recvFrames(ctx context.Context, conn *quic.Conn) {
	defer c.wg.Done()
	stream, err := conn.AcceptUniStream(ctx)
	if err != nil {
		if ctx.Err() == nil {
			c.notifyDisconnect(err)
		}
		return
	}
	defer stream.CancelRead(0)

	winStart := time.Now()
	var winFrames int
	var winBytes int64

	for {
		mt, payload, rErr := readMsg(stream)
		if rErr != nil {
			if ctx.Err() == nil {
				c.notifyDisconnect(rErr)
			}
			return
		}
		if mt != msgFrame {
			continue
		}
		hdr, jpegBytes, pErr := decodeFramePacket(payload)
		if pErr != nil {
			continue
		}
		decoded, dErr := jpeg.Decode(bytes.NewReader(jpegBytes))
		if dErr != nil {
			continue
		}

		// Produce a fresh RGBA frame copy so the UI bitmap never races with decoding.
		var out *image.RGBA
		b := decoded.Bounds()
		if hdr.X == 0 && hdr.Y == 0 {
			out = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
			draw.Draw(out, out.Bounds(), decoded, b.Min, draw.Src)
		} else {
			c.mu.Lock()
			if c.canvas == nil {
				c.canvas = image.NewRGBA(image.Rect(0, 0, int(hdr.W), int(hdr.H)))
			}
			draw.Draw(c.canvas, image.Rect(int(hdr.X), int(hdr.Y), int(hdr.X)+b.Dx(), int(hdr.Y)+b.Dy()), decoded, b.Min, draw.Src)
			out = image.NewRGBA(c.canvas.Bounds())
			copy(out.Pix, c.canvas.Pix)
			c.mu.Unlock()
		}

		winFrames++
		winBytes += int64(len(payload))
		c.mu.Lock()
		c.stats.FramesReceived++
		if elapsed := time.Since(winStart).Seconds(); elapsed >= 0.8 {
			c.stats.FPS = float64(winFrames) / elapsed
			c.stats.KBytesPerSec = float64(winBytes) / 1024.0 / elapsed
			winStart = time.Now()
			winFrames = 0
			winBytes = 0
		}
		cb := c.cb
		st := c.stats
		c.mu.Unlock()

		if cb.OnFrame != nil {
			cb.OnFrame(out)
		}
		if cb.OnStats != nil {
			cb.OnStats(st)
		}
	}
}

func (c *Client) recvControl(ctx context.Context, stream *quic.Stream) {
	defer c.wg.Done()
	c.mu.Lock()
	cbInit := c.cb
	c.mu.Unlock()
	recv := newFileReceiver(cbInit.ReceiveDir, cbInit.OnFileReceived)
	defer recv.closeAll()

	for {
		mt, body, err := readMsg(stream)
		if err != nil {
			if ctx.Err() == nil {
				c.notifyDisconnect(err)
			}
			return
		}
		switch mt {
		case msgPong:
			if len(body) >= 8 {
				sent := int64(binary.BigEndian.Uint64(body[:8]))
				rtt := time.Now().UnixMilli() - sent
				if rtt < 0 {
					rtt = 0
				}
				c.mu.Lock()
				c.stats.RTTMs = rtt
				cb := c.cb
				st := c.stats
				c.mu.Unlock()
				if cb.OnStats != nil {
					cb.OnStats(st)
				}
			}
		case msgClipSync:
			c.mu.Lock()
			fn := c.cb.OnClipboard
			c.mu.Unlock()
			if fn != nil && len(body) <= maxClipboardBytes+64 {
				var cp clipPayload
				if json.Unmarshal(body, &cp) == nil {
					fn(cp.Text)
				}
			}
		case msgFileBegin:
			_ = recv.handleBegin(body)
		case msgFileChunk:
			_ = recv.handleChunk(body)
		case msgFileEnd:
			ack, _ := recv.handleEnd(body)
			c.writeMu.Lock()
			_ = writeJSON(stream, msgFileAck, ack)
			c.writeMu.Unlock()
		case msgFileAck:
			var ack fileAckMsg
			if json.Unmarshal(body, &ack) == nil {
				c.mu.Lock()
				fn := c.cb.OnFileAck
				c.mu.Unlock()
				if fn != nil {
					fn(ack.Name, ack.OK, ack.Error)
				}
			}
		}
	}
}

func (c *Client) pingLoop(ctx context.Context, stream *quic.Stream) {
	defer c.wg.Done()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var buf [8]byte
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			binary.BigEndian.PutUint64(buf[:], uint64(time.Now().UnixMilli()))
			c.writeMu.Lock()
			err := writeMsg(stream, msgPing, buf[:])
			c.writeMu.Unlock()
			if err != nil {
				return
			}
		}
	}
}
