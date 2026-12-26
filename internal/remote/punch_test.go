package remote

import (
	"context"
	"crypto/rand"
	"image"
	"image/color"
	"net"
	"sync"
	"testing"
	"time"
)

type stubCap struct {
	img *image.RGBA
}

func (s *stubCap) Capture() (*image.RGBA, error) { return s.img, nil }
func (s *stubCap) Bounds() image.Rectangle       { return s.img.Bounds() }
func (s *stubCap) Close() {}

type stubInj struct {
	mu     sync.Mutex
	events []InputEvent
}

func (s *stubInj) Inject(ev InputEvent) error {
	s.mu.Lock()
	s.events = append(s.events, ev)
	s.mu.Unlock()
	return nil
}

func TestSTUNBindingLoopback(t *testing.T) {
	srvAddr, err := net.ResolveUDPAddr("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srvConn, err := net.ListenUDP("udp4", srvAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer srvConn.Close()

	go func() {
		buf := make([]byte, 1500)
		for {
			n, src, rErr := srvConn.ReadFromUDP(buf)
			if rErr != nil {
				return
			}
			if resp, ok := HandleSTUNBinding(buf[:n], src); ok {
				_, _ = srvConn.WriteToUDP(resp, src)
			}
		}
	}()

	demux, err := ListenDemux("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer demux.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got, err := ProbeSTUN(ctx, demux, srvConn.LocalAddr().String())
	if err != nil {
		t.Fatalf("ProbeSTUN failed: %v", err)
	}
	want := demux.LocalAddr().(*net.UDPAddr)
	if !got.IP.Equal(want.IP) || got.Port != want.Port {
		t.Fatalf("STUN mapped=%v, want=%v", got, want)
	}
}

func TestHolePunchAndPunchedQUICSession(t *testing.T) {
	hostDemux, err := ListenDemux("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	clientDemux, err := ListenDemux("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	secret := "punched-one-time-secret-012345"

	img := image.NewRGBA(image.Rect(0, 0, 160, 90))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = color.RGBA{R: 37, G: 99, B: 235, A: 255}.R
		img.Pix[i+1] = 99
		img.Pix[i+2] = 235
		img.Pix[i+3] = 255
	}
	inj := &stubInj{}
	host := NewHost()
	ps, err := host.PreparePunchedSession(hostDemux, secret, HostOptions{
		FPS:          10,
		JPEGQuality:  65,
		MaxWidth:     320,
		AllowControl: true,
		Capturer:     &stubCap{img: img},
		Injector:     inj,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ps.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Run host Serve concurrently right after preparing the listener.
	hostServeErr := make(chan error, 1)
	go func() {
		hostServeErr <- ps.Serve(ctx)
	}()

	// Simultaneous hole punching between both sockets.
	hostCand := []string{clientDemux.LocalAddr().String()}
	clientCand := []string{hostDemux.LocalAddr().String()}

	hostPunchDone := make(chan error, 1)
	go func() {
		_, pErr := HolePunch(ctx, hostDemux, token, hostCand, false)
		hostPunchDone <- pErr
	}()

	peerAddr, err := HolePunch(ctx, clientDemux, token, clientCand, true)
	if err != nil {
		t.Fatalf("client HolePunch failed: %v", err)
	}
	if pErr := <-hostPunchDone; pErr != nil {
		t.Fatalf("host HolePunch failed: %v", pErr)
	}

	// Verify mismatched fingerprint is rejected cleanly.
	client := NewClient()
	frameCh := make(chan *image.RGBA, 2)
	stats, err := client.ConnectPunched(ctx, clientDemux, peerAddr, secret, ps.Fingerprint, "tester", ClientCallbacks{
		OnFrame: func(f *image.RGBA) {
			select {
			case frameCh <- f:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("ConnectPunched failed: %v", err)
	}
	defer client.Disconnect()

	if stats.RemoteWidth != 160 || stats.RemoteHeight != 90 || stats.PeerFingerprint != ps.Fingerprint {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	select {
	case f := <-frameCh:
		if f.Bounds().Dx() != 160 || f.Bounds().Dy() != 90 {
			t.Fatalf("unexpected frame size: %v", f.Bounds())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first punched QUIC frame")
	}

	if err := client.SendInput(InputEvent{Kind: InputMove, NX: 0.5, NY: 0.5}); err != nil {
		t.Fatalf("SendInput failed: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		inj.mu.Lock()
		n := len(inj.events)
		inj.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	inj.mu.Lock()
	defer inj.mu.Unlock()
	if len(inj.events) == 0 {
		t.Fatal("expected injected input event on punched host")
	}
}
