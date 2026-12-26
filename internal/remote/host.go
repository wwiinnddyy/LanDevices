package remote

import (
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/jpeg"
	"net"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
)

// HostOptions configures the built-in QUIC direct remote desktop host.
type HostOptions struct {
	Addr         string // e.g. ":52888" or "127.0.0.1:0"
	Password     string // 6-char access code; auto-generated when empty
	FPS          int    // 1..60, defaults to 18
	JPEGQuality  int    // 30..95, defaults to 72
	MaxWidth     int    // downscale target width; defaults to 1280
	AllowControl bool
	Capturer       Capturer // optional override for tests
	Injector       Injector // optional override for tests
	ReceiveDir     string   // optional override for incoming files
	OnEvent        func(msg string)
	OnClipboard    func(text string)
	OnFileReceived func(name, path string)
}

// HostInfo describes the running built-in host listener.
type HostInfo struct {
	Running      bool
	ListenAddr   string
	Password     string
	Fingerprint  string
	PeerAddr     string
	PeerConnected bool
	AllowControl bool
	FramesSent   uint64
}

type failRecord struct {
	count int
	until time.Time
}

// Host runs a built-in, zero-relay QUIC + TLS 1.3 remote desktop server inside LanDevices.
type Host struct {
	mu           sync.Mutex
	listener     *quic.Listener
	cancel       context.CancelFunc
	opts         HostOptions
	password     string
	fingerprint  string
	peerAddr     string
	allowControl atomic.Bool
	framesSent   atomic.Uint64
	activeConn   *quic.Conn
	activeCtrl   *quic.Stream
	activeWmu    sync.Mutex
	fails        map[string]failRecord
	running      bool
	wg           sync.WaitGroup
}

// NewHost initializes a built-in Host instance.
func NewHost() *Host {
	return &Host{fails: map[string]failRecord{}}
}

// Start begins accepting direct QUIC remote assistance sessions (no relay server).
func (h *Host) Start(opts HostOptions) (HostInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.running {
		return h.infoLocked(), errors.New("本机远控服务已在运行")
	}

	addr := opts.Addr
	if addr == "" {
		addr = fmt.Sprintf(":%d", DefaultPort)
	}
	pwd := opts.Password
	if pwd == "" {
		var err error
		pwd, err = GeneratePassword()
		if err != nil {
			return HostInfo{}, err
		}
	} else if err := ValidateConnectionPassword(pwd); err != nil {
		return HostInfo{}, err
	}
	if opts.FPS <= 0 {
		opts.FPS = 18
	}
	if opts.FPS > 60 {
		opts.FPS = 60
	}
	if opts.JPEGQuality < 30 || opts.JPEGQuality > 95 {
		opts.JPEGQuality = 72
	}
	if opts.MaxWidth <= 0 {
		opts.MaxWidth = 1280
	}

	// Ensure capture capability exists on this OS before opening the UDP port.
	if opts.Capturer == nil {
		capProbe, err := newPlatformCapturer()
		if err != nil {
			return HostInfo{}, err
		}
		capProbe.Close()
	}

	cert, fp, err := generateSelfSignedCert()
	if err != nil {
		return HostInfo{}, fmt.Errorf("生成 TLS 证书失败：%w", err)
	}
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{ALPN},
		MinVersion:   tls.VersionTLS13,
	}
	qCfg := &quic.Config{
		KeepAlivePeriod: 5 * time.Second,
		MaxIdleTimeout:  30 * time.Second,
	}
	ln, err := quic.ListenAddr(addr, tlsCfg, qCfg)
	if err != nil {
		return HostInfo{}, fmt.Errorf("监听 QUIC 端口 %s 失败：%w", addr, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	h.listener = ln
	h.cancel = cancel
	h.opts = opts
	h.password = pwd
	h.fingerprint = fp
	h.peerAddr = ""
	h.activeConn = nil
	h.running = true
	h.allowControl.Store(opts.AllowControl)
	h.framesSent.Store(0)
	h.fails = map[string]failRecord{}

	h.wg.Add(1)
	go h.acceptLoop(ctx, ln)

	return h.infoLocked(), nil
}

// Stop shuts down the host listener and disconnects any active peer cleanly.
func (h *Host) Stop() {
	h.mu.Lock()
	if !h.running {
		h.mu.Unlock()
		return
	}
	h.running = false
	cancel := h.cancel
	ln := h.listener
	conn := h.activeConn
	h.cancel = nil
	h.listener = nil
	h.activeConn = nil
	h.peerAddr = ""
	h.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.CloseWithError(0, "host stopped")
	}
	if ln != nil {
		_ = ln.Close()
	}
	h.wg.Wait()
}

// SetAllowControl toggles remote mouse/keyboard input injection live during a session.
func (h *Host) SetAllowControl(allow bool) {
	h.allowControl.Store(allow)
}

// SetPassword rotates the 6-char access code for subsequent connections.
func (h *Host) SetPassword(pwd string) error {
	if err := ValidateConnectionPassword(pwd); err != nil {
		return err
	}
	h.mu.Lock()
	h.password = pwd
	h.mu.Unlock()
	return nil
}

// Info returns a snapshot of the host's current state.
func (h *Host) Info() HostInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.infoLocked()
}

func (h *Host) infoLocked() HostInfo {
	listenAddr := ""
	if h.listener != nil {
		listenAddr = h.listener.Addr().String()
	}
	return HostInfo{
		Running:       h.running,
		ListenAddr:    listenAddr,
		Password:      h.password,
		Fingerprint:   h.fingerprint,
		PeerAddr:      h.peerAddr,
		PeerConnected: h.activeConn != nil,
		AllowControl:  h.allowControl.Load(),
		FramesSent:    h.framesSent.Load(),
	}
}

func (h *Host) emit(msg string) {
	if h.opts.OnEvent != nil {
		h.opts.OnEvent(msg)
	}
}

func (h *Host) acceptLoop(ctx context.Context, ln *quic.Listener) {
	defer h.wg.Done()
	for {
		conn, err := ln.Accept(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		h.wg.Add(1)
		go func(c *quic.Conn) {
			defer h.wg.Done()
			h.handleConn(ctx, c)
		}(conn)
	}
}

func (h *Host) checkBruteForce(ip string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec, ok := h.fails[ip]
	if ok && time.Now().Before(rec.until) {
		return errors.New("验证失败次数过多，请稍后再试")
	}
	return nil
}

func (h *Host) recordFail(ip string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec := h.fails[ip]
	if time.Now().After(rec.until) && rec.count >= 5 {
		rec.count = 0
	}
	rec.count++
	if rec.count >= 5 {
		rec.until = time.Now().Add(60 * time.Second)
	}
	h.fails[ip] = rec
}

func (h *Host) clearFail(ip string) {
	h.mu.Lock()
	delete(h.fails, ip)
	h.mu.Unlock()
}

func (h *Host) handleConn(parentCtx context.Context, conn *quic.Conn) {
	h.serveQUICConn(parentCtx, conn, h.opts, "", true)
}

// PunchedHostSession holds an ephemeral QUIC listener sharing a punched DemuxConn or RelayPacketConn socket.
type PunchedHostSession struct {
	Fingerprint string

	host      *Host
	secret    string
	opts      HostOptions
	transport *quic.Transport
	listener  *quic.Listener
	pktConn   net.PacketConn
	closeOnce sync.Once
}

// PreparePunchedSession binds an ephemeral TLS 1.3 QUIC listener onto demux so the host
// can advertise Fingerprint over signaling before completing simultaneous UDP hole punching.
func (h *Host) PreparePunchedSession(demux *DemuxConn, oneTimeSecret string, opts HostOptions) (*PunchedHostSession, error) {
	return h.PreparePacketSession(demux, oneTimeSecret, opts)
}

// PreparePacketSession binds an ephemeral TLS 1.3 QUIC listener onto any net.PacketConn
// (DemuxConn for direct UDP punching, or RelayPacketConn for symmetric-NAT encrypted relay).
func (h *Host) PreparePacketSession(pktConn net.PacketConn, oneTimeSecret string, opts HostOptions) (*PunchedHostSession, error) {
	if pktConn == nil {
		return nil, errors.New("缺少底层传输通道")
	}
	if oneTimeSecret == "" {
		return nil, errors.New("缺少一次性会话凭据")
	}
	if opts.FPS <= 0 {
		opts.FPS = 18
	}
	if opts.FPS > 60 {
		opts.FPS = 60
	}
	if opts.JPEGQuality < 30 || opts.JPEGQuality > 95 {
		opts.JPEGQuality = 72
	}
	if opts.MaxWidth <= 0 {
		opts.MaxWidth = 1280
	}
	if opts.Capturer == nil {
		capProbe, err := newPlatformCapturer()
		if err != nil {
			return nil, err
		}
		capProbe.Close()
	}
	cert, fp, err := generateSelfSignedCert()
	if err != nil {
		return nil, fmt.Errorf("生成临时 TLS 证书失败：%w", err)
	}
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{ALPN},
		MinVersion:   tls.VersionTLS13,
	}
	qCfg := &quic.Config{
		KeepAlivePeriod: 5 * time.Second,
		MaxIdleTimeout:  30 * time.Second,
	}
	tr := &quic.Transport{Conn: pktConn}
	ln, err := tr.Listen(tlsCfg, qCfg)
	if err != nil {
		_ = pktConn.Close()
		_ = tr.Close()
		return nil, fmt.Errorf("启动穿透监听失败：%w", err)
	}
	h.allowControl.Store(opts.AllowControl)
	return &PunchedHostSession{
		Fingerprint: fp,
		host:        h,
		secret:      oneTimeSecret,
		opts:        opts,
		transport:   tr,
		listener:    ln,
		pktConn:     pktConn,
	}, nil
}

// Serve accepts one incoming punched QUIC peer and streams screen/input until disconnect.
func (s *PunchedHostSession) Serve(ctx context.Context) error {
	defer s.Close()
	conn, err := s.listener.Accept(ctx)
	if err != nil {
		return err
	}
	s.host.serveQUICConn(ctx, conn, s.opts, s.secret, false)
	return nil
}

// Close shuts down the ephemeral listener, packet conn, and transport cleanly.
func (s *PunchedHostSession) Close() {
	s.closeOnce.Do(func() {
		if s.listener != nil {
			_ = s.listener.Close()
		}
		// Close packet conn before transport so quic-go's listener goroutine unblocks immediately.
		if s.pktConn != nil {
			_ = s.pktConn.Close()
		}
		if s.transport != nil {
			_ = s.transport.Close()
		}
	})
}

// SendClipboard pushes UTF-8 text to the currently connected remote controller.
func (h *Host) SendClipboard(text string) error {
	if len(text) > maxClipboardBytes {
		return errors.New("剪贴板文本超过上限（256 KB）")
	}
	h.mu.Lock()
	s := h.activeCtrl
	h.mu.Unlock()
	if s == nil {
		return errors.New("当前没有已连接的主控端")
	}
	data, err := json.Marshal(clipPayload{Text: text})
	if err != nil {
		return err
	}
	h.activeWmu.Lock()
	defer h.activeWmu.Unlock()
	return writeMsg(s, msgClipSync, data)
}

// SendFile streams a local file to the currently connected remote controller with SHA-256 verification.
func (h *Host) SendFile(filePath string, onProgress func(sent, total int64)) (string, error) {
	h.mu.Lock()
	s := h.activeCtrl
	h.mu.Unlock()
	if s == nil {
		return "", errors.New("当前没有已连接的主控端")
	}
	return streamFileChunks(filePath, func(mt byte, payload []byte) error {
		h.activeWmu.Lock()
		defer h.activeWmu.Unlock()
		return writeMsg(s, mt, payload)
	}, onProgress)
}

func (h *Host) serveQUICConn(parentCtx context.Context, conn *quic.Conn, opts HostOptions, overrideSecret string, enforceBruteForce bool) {
	defer func() {
		_ = conn.CloseWithError(0, "session ended")
	}()

	remoteIP, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil {
		remoteIP = conn.RemoteAddr().String()
	}

	ctrlStream, err := conn.AcceptStream(parentCtx)
	if err != nil {
		return
	}
	defer ctrlStream.Close()

	// Auth handshake
	mt, payload, err := readMsg(ctrlStream)
	if err != nil || mt != msgAuthReq {
		_ = writeJSON(ctrlStream, msgAuthResp, authResponse{OK: false, Error: "认证请求无效"})
		return
	}
	if enforceBruteForce {
		if err := h.checkBruteForce(remoteIP); err != nil {
			_ = writeJSON(ctrlStream, msgAuthResp, authResponse{OK: false, Error: err.Error()})
			return
		}
	}
	var req authRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		_ = writeJSON(ctrlStream, msgAuthResp, authResponse{OK: false, Error: "认证报文解析失败"})
		return
	}

	h.mu.Lock()
	expected := overrideSecret
	if expected == "" {
		expected = h.password
	}
	busy := h.activeConn != nil
	h.mu.Unlock()

	if subtle.ConstantTimeCompare([]byte(req.Password), []byte(expected)) != 1 {
		if enforceBruteForce {
			h.recordFail(remoteIP)
		}
		_ = writeJSON(ctrlStream, msgAuthResp, authResponse{OK: false, Error: "访问验证码错误"})
		if opts.OnEvent != nil {
			opts.OnEvent("远控连接被拒绝（认证失败）：" + remoteIP)
		}
		return
	}
	if busy {
		_ = writeJSON(ctrlStream, msgAuthResp, authResponse{OK: false, Error: "当前已有主控端连接中"})
		return
	}
	if enforceBruteForce {
		h.clearFail(remoteIP)
	}

	capImpl := opts.Capturer
	ownsCap := false
	if capImpl == nil {
		capImpl, err = newPlatformCapturer()
		if err != nil {
			_ = writeJSON(ctrlStream, msgAuthResp, authResponse{OK: false, Error: err.Error()})
			return
		}
		ownsCap = true
	}
	if ownsCap {
		defer capImpl.Close()
	}
	inj := opts.Injector
	if inj == nil {
		inj = newPlatformInjector()
	}

	bounds := capImpl.Bounds()
	hostName, _ := os.Hostname()
	if err := writeJSON(ctrlStream, msgAuthResp, authResponse{
		OK:       true,
		Width:    bounds.Dx(),
		Height:   bounds.Dy(),
		HostName: hostName,
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
	}); err != nil {
		return
	}

	h.mu.Lock()
	h.activeConn = conn
	h.activeCtrl = ctrlStream
	h.peerAddr = conn.RemoteAddr().String()
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		if h.activeConn == conn {
			h.activeConn = nil
			h.activeCtrl = nil
			h.peerAddr = ""
		}
		h.mu.Unlock()
		if opts.OnEvent != nil {
			opts.OnEvent("远控会话已断开：" + remoteIP)
		}
	}()

	if opts.OnEvent != nil {
		opts.OnEvent("主控端已连接：" + remoteIP)
	}

	// Open a dedicated server-initiated unidirectional stream for video frames.
	videoStream, err := conn.OpenUniStreamSync(parentCtx)
	if err != nil {
		return
	}
	defer videoStream.Close()

	sessCtx, cancelSess := context.WithCancel(parentCtx)
	defer cancelSess()

	recv := newFileReceiver(opts.ReceiveDir, opts.OnFileReceived)
	defer recv.closeAll()

	var innerWG sync.WaitGroup
	innerWG.Add(1)
	go func() {
		defer innerWG.Done()
		defer cancelSess()
		for {
			mType, body, rErr := readMsg(ctrlStream)
			if rErr != nil {
				return
			}
			switch mType {
			case msgInput:
				if !h.allowControl.Load() {
					continue
				}
				var ev InputEvent
				if json.Unmarshal(body, &ev) == nil {
					_ = inj.Inject(ev)
				}
			case msgPing:
				if len(body) >= 8 {
					h.activeWmu.Lock()
					_ = writeMsg(ctrlStream, msgPong, body[:8])
					h.activeWmu.Unlock()
				}
			case msgClipSync:
				if opts.OnClipboard != nil && len(body) <= maxClipboardBytes+64 {
					var cp clipPayload
					if json.Unmarshal(body, &cp) == nil {
						opts.OnClipboard(cp.Text)
					}
				}
			case msgFileBegin:
				_ = recv.handleBegin(body)
			case msgFileChunk:
				_ = recv.handleChunk(body)
			case msgFileEnd:
				ack, _ := recv.handleEnd(body)
				h.activeWmu.Lock()
				_ = writeJSON(ctrlStream, msgFileAck, ack)
				h.activeWmu.Unlock()
			}
		}
	}()

	// Video frame loop
	interval := time.Second / time.Duration(opts.FPS)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var seq uint32
	var lastHash uint64
	var encBuf bytes.Buffer

	sendFrame := func(force bool) bool {
		img, cErr := capImpl.Capture()
		if cErr != nil || img == nil {
			return true
		}
		frame := img
		if img.Bounds().Dx() > opts.MaxWidth {
			frame = downscaleRGBA(img, opts.MaxWidth)
		}
		sum := sampleHash(frame)
		if !force && sum == lastHash && seq%40 != 0 {
			return true
		}
		lastHash = sum
		encBuf.Reset()
		if eErr := jpeg.Encode(&encBuf, frame, &jpeg.Options{Quality: opts.JPEGQuality}); eErr != nil {
			return true
		}
		seq++
		pkt := encodeFramePacket(frameHeader{
			Seq:  seq,
			TSMs: time.Now().UnixMilli(),
			X:    0,
			Y:    0,
			W:    uint16(frame.Bounds().Dx()),
			H:    uint16(frame.Bounds().Dy()),
		}, encBuf.Bytes())
		if wErr := writeMsg(videoStream, msgFrame, pkt); wErr != nil {
			return false
		}
		h.framesSent.Add(1)
		return true
	}

	// Send first frame immediately for snappy connect feel.
	if sendFrame(true) {
	frameLoop:
		for {
			select {
			case <-sessCtx.Done():
				break frameLoop
			case <-ticker.C:
				if !sendFrame(false) {
					break frameLoop
				}
			}
		}
	}
	cancelSess()
	_ = ctrlStream.Close()
	_ = videoStream.Close()
	innerWG.Wait()
	// Drain unused warning guard
	_ = binary.BigEndian
}

func sampleHash(img *image.RGBA) uint64 {
	h := fnv.New64a()
	pix := img.Pix
	step := 64 * 4
	for i := 0; i < len(pix); i += step {
		end := i + 16
		if end > len(pix) {
			end = len(pix)
		}
		_, _ = h.Write(pix[i:end])
	}
	return h.Sum64()
}

func downscaleRGBA(src *image.RGBA, maxW int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= maxW || maxW <= 0 {
		return src
	}
	dw := maxW
	dh := sh * dw / sw
	if dh < 1 {
		dh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := y * sh / dh
		sRow := sy * src.Stride
		dRow := y * dst.Stride
		for x := 0; x < dw; x++ {
			sx := x * sw / dw
			si := sRow + sx*4
			di := dRow + x*4
			dst.Pix[di] = src.Pix[si]
			dst.Pix[di+1] = src.Pix[si+1]
			dst.Pix[di+2] = src.Pix[si+2]
			dst.Pix[di+3] = 255
		}
	}
	return dst
}
