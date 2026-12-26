package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/wwiinnddyy/LanDevices/server/internal/patrol"
	"github.com/wwiinnddyy/LanDevices/server/internal/store"
)

func doReq(t *testing.T, h http.Handler, method, path string, headers map[string]string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMultiTenantRBACAndTaskDispatchFlow(t *testing.T) {
	ms := store.NewMemoryStore()
	srv := New(ms, nil, Config{DevAuthMode: true})
	ownerH := map[string]string{"X-Dev-User": "u-owner:owner@lincube.top:管理员"}
	viewerH := map[string]string{"X-Dev-User": "u-viewer:viewer@lincube.top:访客"}
	outsiderH := map[string]string{"X-Dev-User": "u-other:other@lincube.top:外人"}

	// 1. Owner creates organization
	rec := doReq(t, srv, "POST", "/api/v1/orgs", ownerH, map[string]any{"name": "示例学校", "slug": "demo-school"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create org failed: %d %s", rec.Code, rec.Body.String())
	}
	var org store.Organization
	_ = json.Unmarshal(rec.Body.Bytes(), &org)

	// 2. Outsider cannot read org overview
	if r := doReq(t, srv, "GET", "/api/v1/orgs/"+org.ID+"/overview", outsiderH, nil); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for outsider, got %d", r.Code)
	}

	// 3. Owner adds viewer member
	if r := doReq(t, srv, "POST", "/api/v1/orgs/"+org.ID+"/members", ownerH, map[string]any{
		"user_id": "u-viewer", "email": "viewer@lincube.top", "display_name": "访客", "role": "viewer",
	}); r.Code != http.StatusOK {
		t.Fatalf("add viewer failed: %d %s", r.Code, r.Body.String())
	}

	// 4. Owner creates enrollment token
	rec = doReq(t, srv, "POST", "/api/v1/orgs/"+org.ID+"/tokens", ownerH, map[string]any{"name": "教室批次", "max_uses": 5})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create token failed: %d %s", rec.Code, rec.Body.String())
	}
	var tokResp struct {
		Plaintext string `json:"plaintext_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tokResp)

	// 5. Device enrolls and sends heartbeat
	rec = doReq(t, srv, "POST", "/api/v1/enroll", nil, map[string]any{
		"enrollment_token": tokResp.Plaintext,
		"name":             "A301-PC01",
		"hostname":         "A301-PC01",
		"os":               "windows",
		"arch":             "amd64",
		"local_ip":         "192.168.10.21",
		"av_engine":        "内置 ZAV",
		"av_status":        "ready",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("enroll failed: %d %s", rec.Code, rec.Body.String())
	}
	var enrResp struct {
		Device       store.Device `json:"device"`
		DeviceSecret string       `json:"device_secret"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &enrResp)
	devAuth := map[string]string{"Authorization": "Device " + enrResp.Device.ID + "." + enrResp.DeviceSecret}

	if r := doReq(t, srv, "POST", "/api/v1/agent/heartbeat", devAuth, map[string]any{
		"used_mem_pct": 42.5, "used_disk_pct": 61.0, "remote_addr": "192.168.10.21:52888", "remote_fingerprint": "AAAA-BBBB-CCCC-DDDD",
	}); r.Code != http.StatusOK {
		t.Fatalf("heartbeat failed: %d %s", r.Code, r.Body.String())
	}

	// 6. Viewer can read devices but CANNOT dispatch tasks
	if r := doReq(t, srv, "GET", "/api/v1/orgs/"+org.ID+"/devices", viewerH, nil); r.Code != http.StatusOK {
		t.Fatalf("viewer list devices failed: %d", r.Code)
	}
	if r := doReq(t, srv, "POST", "/api/v1/orgs/"+org.ID+"/tasks", viewerH, map[string]any{
		"device_ids": []string{enrResp.Device.ID}, "kind": "av_scan",
	}); r.Code != http.StatusForbidden {
		t.Fatalf("viewer dispatch must be 403, got %d", r.Code)
	}

	// 7. Owner dispatches task -> Agent claims -> Agent completes
	rec = doReq(t, srv, "POST", "/api/v1/orgs/"+org.ID+"/tasks", ownerH, map[string]any{
		"device_ids": []string{enrResp.Device.ID}, "kind": "av_scan", "payload": map[string]any{"scope": "quick"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("dispatch task failed: %d %s", rec.Code, rec.Body.String())
	}
	var created []store.Task
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	rec = doReq(t, srv, "GET", "/api/v1/agent/tasks", devAuth, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("agent claim failed: %d", rec.Code)
	}
	var claimed []store.Task
	_ = json.Unmarshal(rec.Body.Bytes(), &claimed)
	if len(claimed) != 1 || claimed[0].ID != created[0].ID || claimed[0].Status != store.TaskRunning {
		t.Fatalf("unexpected claimed tasks: %+v", claimed)
	}

	if r := doReq(t, srv, "POST", "/api/v1/agent/tasks/"+claimed[0].ID+"/result", devAuth, map[string]any{
		"status": "succeeded", "result": map[string]any{"threats": 0},
	}); r.Code != http.StatusOK {
		t.Fatalf("complete task failed: %d %s", r.Code, r.Body.String())
	}

	// 8. Overview reflects online device + audit logs
	rec = doReq(t, srv, "GET", "/api/v1/orgs/"+org.ID+"/overview", ownerH, nil)
	var ov store.OrgOverview
	_ = json.Unmarshal(rec.Body.Bytes(), &ov)
	if ov.TotalDevices != 1 || ov.OnlineDevices != 1 || len(ov.RecentAudit) == 0 {
		t.Fatalf("unexpected overview: %+v", ov)
	}
}

func TestPatrolHubFrameFanoutAndRBAC(t *testing.T) {
	ms := store.NewMemoryStore()
	srv := New(ms, nil, Config{DevAuthMode: true})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	ownerH := map[string]string{"X-Dev-User": "u-owner:owner@lincube.top:管理员"}

	rec := doReq(t, srv, "POST", "/api/v1/orgs", ownerH, map[string]any{"name": "巡视测试学校", "slug": "patrol-school"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create org: %d %s", rec.Code, rec.Body.String())
	}
	var org store.Organization
	_ = json.Unmarshal(rec.Body.Bytes(), &org)

	if r := doReq(t, srv, "POST", "/api/v1/orgs/"+org.ID+"/members", ownerH, map[string]any{
		"user_id": "u-viewer", "email": "viewer@lincube.top", "display_name": "访客", "role": "viewer",
	}); r.Code != http.StatusOK {
		t.Fatalf("add viewer: %d", r.Code)
	}

	rec = doReq(t, srv, "POST", "/api/v1/orgs/"+org.ID+"/tokens", ownerH, map[string]any{"name": "测试批次", "max_uses": 5})
	var tokResp struct {
		Plaintext string `json:"plaintext_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tokResp)

	rec = doReq(t, srv, "POST", "/api/v1/enroll", nil, map[string]any{
		"enrollment_token": tokResp.Plaintext,
		"name":             "LAB-PC01",
		"hostname":         "LAB-PC01",
		"os":               "windows",
		"arch":             "amd64",
	})
	var enrResp struct {
		Device       store.Device `json:"device"`
		DeviceSecret string       `json:"device_secret"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &enrResp)

	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http")

	// 1. Agent connects outbound patrol WS
	agHdr := http.Header{"Authorization": []string{"Device " + enrResp.Device.ID + "." + enrResp.DeviceSecret}}
	agConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/api/v1/agent/patrol/ws", agHdr)
	if err != nil {
		t.Fatalf("agent ws dial: %v", err)
	}
	defer agConn.Close()
	if err := agConn.WriteJSON(map[string]any{"type": "hello", "allow_patrol": true, "allow_control": true, "width": 1280, "height": 720}); err != nil {
		t.Fatalf("agent hello: %v", err)
	}

	// Wait briefly for hub registration
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r := doReq(t, srv, "GET", "/api/v1/orgs/"+org.ID+"/patrol/online", ownerH, nil)
		if r.Code == http.StatusOK && strings.Contains(r.Body.String(), enrResp.Device.ID) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	r := doReq(t, srv, "GET", "/api/v1/orgs/"+org.ID+"/patrol/online", ownerH, nil)
	if !strings.Contains(r.Body.String(), enrResp.Device.ID) {
		t.Fatalf("device not reported online in patrol: %s", r.Body.String())
	}

	// 2. Read-only viewer connects in wall mode
	viewerURL := wsBase + "/api/v1/orgs/" + org.ID + "/devices/" + enrResp.Device.ID + "/patrol/ws?mode=wall&dev_user=u-viewer%3Aviewer%40lincube.top%3A%E8%AE%BF%E5%AE%A2"
	vwConn, _, err := websocket.DefaultDialer.Dial(viewerURL, nil)
	if err != nil {
		t.Fatalf("viewer ws dial: %v", err)
	}
	defer vwConn.Close()

	// Expect agent to receive active=true wall config
	_ = agConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var cfg patrol.ConfigureMsg
	for i := 0; i < 4; i++ {
		if err := agConn.ReadJSON(&cfg); err != nil {
			t.Fatalf("agent read configure: %v", err)
		}
		if cfg.Type == "configure" && cfg.Active {
			break
		}
	}
	if !cfg.Active || cfg.Width != 480 {
		t.Fatalf("expected wall configure active=true width=480, got %+v", cfg)
	}

	// 3. Agent sends fake JPEG bytes -> viewer receives binary frame
	fakeFrame := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x01, 0x02, 0xFF, 0xD9}
	if err := agConn.WriteMessage(websocket.BinaryMessage, fakeFrame); err != nil {
		t.Fatalf("agent send frame: %v", err)
	}
	_ = vwConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	gotFrame := false
	for i := 0; i < 4; i++ {
		mt, data, err := vwConn.ReadMessage()
		if err != nil {
			t.Fatalf("viewer read: %v", err)
		}
		if mt == websocket.BinaryMessage {
			if !bytes.Equal(data, fakeFrame) {
				t.Fatalf("frame mismatch: %x != %x", data, fakeFrame)
			}
			gotFrame = true
			break
		}
	}
	if !gotFrame {
		t.Fatalf("viewer did not receive binary frame")
	}

	// 4. Read-only viewer sends input -> MUST be blocked by RBAC
	if err := vwConn.WriteJSON(map[string]any{"type": "input", "event": map[string]any{"k": "down", "x": 0.5, "y": 0.5}}); err != nil {
		t.Fatalf("viewer write input: %v", err)
	}

	// 5. Owner connects in focus mode -> agent receives focus config (width=1280) and owner's input passes through
	ownerURL := wsBase + "/api/v1/orgs/" + org.ID + "/devices/" + enrResp.Device.ID + "/patrol/ws?mode=focus&dev_user=u-owner%3Aowner%40lincube.top%3A%E7%AE%A1%E7%90%86%E5%91%98"
	owConn, _, err := websocket.DefaultDialer.Dial(ownerURL, nil)
	if err != nil {
		t.Fatalf("owner ws dial: %v", err)
	}
	defer owConn.Close()

	_ = agConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	gotFocus := false
	for i := 0; i < 5; i++ {
		var raw map[string]any
		if err := agConn.ReadJSON(&raw); err != nil {
			t.Fatalf("agent read focus cfg: %v", err)
		}
		if raw["type"] == "configure" && raw["width"] == float64(1280) {
			gotFocus = true
			break
		}
		if raw["type"] == "input" {
			t.Fatalf("read-only viewer input leaked to agent: %+v", raw)
		}
	}
	if !gotFocus {
		t.Fatalf("expected agent to receive focus configure (width=1280)")
	}

	if err := owConn.WriteJSON(map[string]any{"type": "input", "event": map[string]any{"k": "down", "x": 0.42, "y": 0.64}}); err != nil {
		t.Fatalf("owner write input: %v", err)
	}
	_ = agConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var inMsg patrol.InputMsg
	if err := agConn.ReadJSON(&inMsg); err != nil {
		t.Fatalf("agent read owner input: %v", err)
	}
	if inMsg.Type != "input" || inMsg.Event.Kind != "down" || inMsg.Event.NX != 0.42 {
		t.Fatalf("unexpected input forwarded: %+v", inMsg)
	}
}
