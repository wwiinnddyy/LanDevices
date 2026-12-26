package api

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/wwiinnddyy/LanDevices/server/internal/store"
)

func TestEncryptedRelayPairingAndIsolation(t *testing.T) {
	ms := store.NewMemoryStore()
	srv := New(ms, nil, Config{DevAuthMode: true, ClientVersion: "0.2.0"})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	dial := func(devUser, sessionID, role string) *websocket.Conn {
		t.Helper()
		u := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/v1/p2p/relay/" + sessionID + "?role=" + role + "&dev_user=" + devUser
		c, _, err := websocket.DefaultDialer.Dial(u, nil)
		if err != nil {
			t.Fatalf("dial relay (%s/%s): %v", devUser, role, err)
		}
		return c
	}

	hostConn := dial("u1:u1@test:U1", "sess-1", "host")
	defer hostConn.Close()
	cliConn := dial("u1:u1@test:U1", "sess-1", "client")
	defer cliConn.Close()
	otherConn := dial("u2:u2@test:U2", "sess-1", "client")
	defer otherConn.Close()

	payload := []byte{0xC0, 0x01, 0x02, 0x03, 0xDE, 0xAD, 0xBE, 0xEF}
	if err := cliConn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
		t.Fatal(err)
	}
	_ = hostConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	mt, got, err := hostConn.ReadMessage()
	if err != nil || mt != websocket.BinaryMessage || !bytes.Equal(got, payload) {
		t.Fatalf("host did not receive opaque relay frame: mt=%d got=%x err=%v", mt, got, err)
	}

	// Ensure user u2 on the same sessionID receives zero frames.
	_ = otherConn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err := otherConn.ReadMessage(); err == nil {
		t.Fatal("cross-account relay isolation broken: u2 received u1 frame")
	}
}
