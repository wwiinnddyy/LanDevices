package remote

import (
	"context"
	"image"
	"image/color"
	"sync"
	"testing"
	"time"
)

type fakeCapturer struct {
	img *image.RGBA
}

func (f *fakeCapturer) Bounds() image.Rectangle { return f.img.Bounds() }
func (f *fakeCapturer) Capture() (*image.RGBA, error) {
	return f.img, nil
}
func (f *fakeCapturer) Close() {}

type recordingInjector struct {
	mu     sync.Mutex
	events []InputEvent
	ch     chan InputEvent
}

func (r *recordingInjector) Inject(ev InputEvent) error {
	r.mu.Lock()
	r.events = append(r.events, ev)
	r.mu.Unlock()
	select {
	case r.ch <- ev:
	default:
	}
	return nil
}

func TestValidateDirectAddressAndPassword(t *testing.T) {
	cases := []struct {
		in       string
		wantNorm string
		wantErr  bool
	}{
		{"192.168.1.25", "192.168.1.25:52888", false},
		{"192.168.1.25:55001", "192.168.1.25:55001", false},
		{"2001:db8::20", "[2001:db8::20]:52888", false},
		{"[2001:db8::20]:53000", "[2001:db8::20]:53000", false},
		{"mini.local", "mini.local:52888", false},
		{"", "", true},
		{"http://127.0.0.1", "", true},
		{"127.0.0.1:99999", "", true},
	}
	for _, tc := range cases {
		norm, _, _, err := ValidateDirectAddress(tc.in)
		if (err != nil) != tc.wantErr || (err == nil && norm != tc.wantNorm) {
			t.Errorf("ValidateDirectAddress(%q) = (%q, %v), want (%q, err=%v)", tc.in, norm, err, tc.wantNorm, tc.wantErr)
		}
	}
	pwd, err := GeneratePassword()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateConnectionPassword(pwd); err != nil {
		t.Fatalf("generated password invalid: %v", err)
	}
	if err := ValidateConnectionPassword("12"); err == nil {
		t.Errorf("short password should fail")
	}
}

func TestQUICLoopbackStreamAndInput(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 2, G: 132, B: 199, A: 255})
		}
	}
	inj := &recordingInjector{ch: make(chan InputEvent, 4)}
	host := NewHost()
	info, err := host.Start(HostOptions{
		Addr:         "127.0.0.1:0",
		Password:     "Ab12Cd",
		FPS:          20,
		JPEGQuality:  80,
		MaxWidth:     640,
		AllowControl: true,
		Capturer:     &fakeCapturer{img: img},
		Injector:     inj,
	})
	if err != nil {
		t.Fatalf("host.Start: %v", err)
	}
	defer host.Stop()

	// Wrong password must be rejected.
	badClient := NewClient()
	if _, err := badClient.Connect(context.Background(), info.ListenAddr, "Wrong1", info.Fingerprint, "tester", ClientCallbacks{}); err == nil {
		t.Fatal("expected wrong password rejection")
	}

	// Wrong fingerprint must be rejected.
	if _, err := badClient.Connect(context.Background(), info.ListenAddr, "Ab12Cd", "0000-0000-0000-0000", "tester", ClientCallbacks{}); err == nil {
		t.Fatal("expected fingerprint mismatch rejection")
	}

	// Valid connection streams real frame and forwards input event.
	frameCh := make(chan *image.RGBA, 2)
	client := NewClient()
	stats, err := client.Connect(context.Background(), info.ListenAddr, "Ab12Cd", info.Fingerprint, "tester", ClientCallbacks{
		OnFrame: func(f *image.RGBA) {
			select {
			case frameCh <- f:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	defer client.Disconnect()

	if stats.PeerFingerprint != info.Fingerprint || stats.RemoteWidth != 320 || stats.RemoteHeight != 180 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	select {
	case got := <-frameCh:
		if got.Bounds().Dx() != 320 || got.Bounds().Dy() != 180 {
			t.Fatalf("unexpected frame size: %v", got.Bounds())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for streamed frame")
	}

	if err := client.SendInput(InputEvent{Kind: InputDown, NX: 0.5, NY: 0.5, Button: 0}); err != nil {
		t.Fatalf("SendInput: %v", err)
	}
	select {
	case ev := <-inj.ch:
		if ev.Kind != InputDown || ev.NX != 0.5 || ev.NY != 0.5 {
			t.Fatalf("unexpected injected event: %+v", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for injected input event")
	}
}
