package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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
