package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/wwiinnddyy/LanDevices/server/internal/signaling"
	"github.com/wwiinnddyy/LanDevices/server/internal/store"
)

func dialSignaling(t *testing.T, baseURL, devUser string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + "/api/v1/p2p/ws?dev_user=" + devUser
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial signaling ws (%s): %v", devUser, err)
	}
	return conn
}

func readEnvOfType(t *testing.T, conn *websocket.Conn, want string) signaling.Envelope {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(deadline)
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read ws waiting for %s: %v", want, err)
		}
		var env signaling.Envelope
		if json.Unmarshal(data, &env) != nil {
			continue
		}
		if env.Type == want {
			return env
		}
	}
	t.Fatalf("timed out waiting for %s", want)
	return signaling.Envelope{}
}

func TestSameAccountSignalingAndAccountIsolation(t *testing.T) {
	ms := store.NewMemoryStore()
	srv := New(ms, nil, Config{DevAuthMode: true, STUNAddr: "stun.example.com:3478"})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	// Two devices under account A, one device under account B.
	a1 := dialSignaling(t, ts.URL, "user-a:a@lincube.top:A")
	defer a1.Close()
	a2 := dialSignaling(t, ts.URL, "user-a:a@lincube.top:A")
	defer a2.Close()
	b1 := dialSignaling(t, ts.URL, "user-b:b@lincube.top:B")
	defer b1.Close()

	_ = a1.WriteJSON(signaling.Envelope{Type: "register", DeviceID: "dev-a1", DeviceName: "Office-PC", OS: "windows", Arch: "amd64", AllowRemote: true, LANAddrs: []string{"192.168.1.10:50001"}})
	_ = a2.WriteJSON(signaling.Envelope{Type: "register", DeviceID: "dev-a2", DeviceName: "Home-PC", OS: "windows", Arch: "amd64", AllowRemote: true, LANAddrs: []string{"192.168.1.20:50002"}})
	_ = b1.WriteJSON(signaling.Envelope{Type: "register", DeviceID: "dev-b1", DeviceName: "Other-PC", OS: "linux", Arch: "amd64", AllowRemote: true})

	// Wait until a1 sees both dev-a1 and dev-a2, and never sees dev-b1.
	deadline := time.Now().Add(2 * time.Second)
	sawBoth := false
	for time.Now().Before(deadline) {
		_ = a1.SetReadDeadline(deadline)
		_, data, err := a1.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var env signaling.Envelope
		if json.Unmarshal(data, &env) != nil || env.Type != "peers" {
			continue
		}
		var hasA1, hasA2 bool
		for _, p := range env.Peers {
			if p.DeviceID == "dev-b1" {
				t.Fatalf("cross-account leak: user-a saw dev-b1")
			}
			if p.DeviceID == "dev-a1" {
				hasA1 = true
			}
			if p.DeviceID == "dev-a2" {
				hasA2 = true
			}
		}
		if hasA1 && hasA2 {
			sawBoth = true
			break
		}
	}
	if !sawBoth {
		t.Fatal("dev-a1 did not receive peers list with dev-a2")
	}

	// REST endpoint returns same-account peers and STUN address.
	rec := doReq(t, srv, http.MethodGet, "/api/v1/p2p/peers", map[string]string{"X-Dev-User": "user-a:a@lincube.top:A"}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/p2p/peers: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "dev-a2") || strings.Contains(rec.Body.String(), "dev-b1") {
		t.Fatalf("unexpected peers response: %s", rec.Body.String())
	}

	// Cross-account p2p_request MUST be rejected as offline / unreachable.
	_ = a1.WriteJSON(signaling.Envelope{Type: "p2p_request", SessionID: "s-cross", ToID: "dev-b1", Token: "tok-1"})
	rej := readEnvOfType(t, a1, "p2p_reject")
	if rej.SessionID != "s-cross" {
		t.Fatalf("expected cross-account reject for s-cross, got %+v", rej)
	}

	// Same-account p2p_request and p2p_accept relay cleanly.
	_ = a1.WriteJSON(signaling.Envelope{Type: "p2p_request", SessionID: "s-ok", ToID: "dev-a2", Token: "tok-2", Candidates: []string{"192.168.1.10:50001"}})
	reqEnv := readEnvOfType(t, a2, "p2p_request")
	if reqEnv.FromID != "dev-a1" || reqEnv.SessionID != "s-ok" || reqEnv.Token != "tok-2" {
		t.Fatalf("unexpected relayed p2p_request: %+v", reqEnv)
	}
	_ = a2.WriteJSON(signaling.Envelope{Type: "p2p_accept", SessionID: "s-ok", ToID: "dev-a1", AuthCode: "sec-123", Fingerprint: "AA-BB", Candidates: []string{"192.168.1.20:50002"}})
	accEnv := readEnvOfType(t, a1, "p2p_accept")
	if accEnv.FromID != "dev-a2" || accEnv.AuthCode != "sec-123" || accEnv.Fingerprint != "AA-BB" {
		t.Fatalf("unexpected relayed p2p_accept: %+v", accEnv)
	}
}
