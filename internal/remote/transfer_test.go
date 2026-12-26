package remote

import (
	"bytes"
	"context"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestClipboardFileTransferAndQUICOverRelay(t *testing.T) {
	// Minimal loopback binary WebSocket relay matching server/internal/relay.
	var mu sync.Mutex
	peers := map[string]*websocket.Conn{}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := r.URL.Query().Get("role")
		other := "client"
		if role == "client" {
			other = "host"
		}
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		mu.Lock()
		peers[role] = c
		mu.Unlock()
		for {
			mt, data, err := c.ReadMessage()
			if err != nil {
				return
			}
			mu.Lock()
			dst := peers[other]
			mu.Unlock()
			if dst != nil {
				_ = dst.WriteMessage(mt, data)
			}
		}
	}))
	defer ts.Close()

	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http")
	hostWS, _, err := websocket.DefaultDialer.Dial(wsBase+"?role=host", nil)
	if err != nil {
		t.Fatal(err)
	}
	cliWS, _, err := websocket.DefaultDialer.Dial(wsBase+"?role=client", nil)
	if err != nil {
		t.Fatal(err)
	}

	hostRelay := NewRelayPacketConn(hostWS, "host", "client")
	cliRelay := NewRelayPacketConn(cliWS, "client", "host")

	recvDir := t.TempDir()
	sendDir := t.TempDir()
	srcFile := filepath.Join(sendDir, "report.txt")
	wantData := bytes.Repeat([]byte("LanDevices-Encrypted-Relay-File-Transfer-"), 2000)
	if err := os.WriteFile(srcFile, wantData, 0o600); err != nil {
		t.Fatal(err)
	}

	clipCh := make(chan string, 1)
	fileCh := make(chan string, 1)

	host := NewHost()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	ps, err := host.PreparePacketSession(hostRelay, "relay-secret-999999", HostOptions{
		FPS:          8,
		JPEGQuality:  60,
		MaxWidth:     128,
		AllowControl: true,
		Capturer:     &stubCap{img: img},
		Injector:     &stubInj{},
		ReceiveDir:   recvDir,
		OnClipboard:  func(text string) { clipCh <- text },
		OnFileReceived: func(_, p string) {
			fileCh <- p
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ps.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	go func() { _ = ps.Serve(ctx) }()

	ackCh := make(chan bool, 1)
	client := NewClient()
	stats, err := client.ConnectPacketConn(ctx, cliRelay, cliRelay.PeerAddr(), "relay-secret-999999", ps.Fingerprint, "tester", ClientCallbacks{
		OnFileAck: func(_ string, ok bool, _ string) { ackCh <- ok },
	})
	if err != nil {
		t.Fatalf("ConnectPacketConn over relay failed: %v", err)
	}
	defer client.Disconnect()

	if stats.PeerFingerprint != ps.Fingerprint {
		t.Fatalf("fingerprint mismatch over relay: got %s want %s", stats.PeerFingerprint, ps.Fingerprint)
	}

	if err := client.SendClipboard("hello-encrypted-clipboard"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-clipCh:
		if got != "hello-encrypted-clipboard" {
			t.Fatalf("clipboard=%q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for clipboard sync")
	}

	if _, err := client.SendFile(srcFile, nil); err != nil {
		t.Fatal(err)
	}
	var saved string
	select {
	case saved = <-fileCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for received file")
	}
	gotData, err := os.ReadFile(saved)
	if err != nil || !bytes.Equal(gotData, wantData) {
		t.Fatalf("transferred file mismatch: err=%v len=%d want=%d", err, len(gotData), len(wantData))
	}
	select {
	case ok := <-ackCh:
		if !ok {
			t.Fatal("expected positive file ack")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for file ack")
	}
}
