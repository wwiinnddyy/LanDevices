package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/wwiinnddyy/LanDevices/server/internal/auth"
	"github.com/wwiinnddyy/LanDevices/server/internal/patrol"
	"github.com/wwiinnddyy/LanDevices/server/internal/rbac"
	"github.com/wwiinnddyy/LanDevices/server/internal/relay"
	"github.com/wwiinnddyy/LanDevices/server/internal/signaling"
	"github.com/wwiinnddyy/LanDevices/server/internal/store"
)

// Config controls authentication, public SPA metadata, and CORS for the SaaS server.
type Config struct {
	BrandName     string
	LogtoEndpoint string
	LogtoAppID    string
	LogtoAudience string
	STUNAddr      string
	ClientVersion string
	ClientNotes   string
	DevAuthMode   bool
	WebFS         fs.FS
}

// Server exposes the multi-tenant REST API, agent endpoints, and embedded React SPA.
type Server struct {
	store     store.Store
	verifier  *auth.Verifier
	patrol    *patrol.Hub
	signaling *signaling.Hub
	relay     *relay.Hub
	cfg       Config
	mux       *http.ServeMux
}

type ctxKey string

const (
	ctxPrincipal ctxKey = "principal"
	ctxMember    ctxKey = "member"
	ctxDevice    ctxKey = "device"
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}$`)

// New builds a configured HTTP server ready to bind.
func New(st store.Store, verifier *auth.Verifier, cfg Config) *Server {
	if cfg.BrandName == "" {
		cfg.BrandName = "阑山设备集控"
	}
	s := &Server{
		store:     st,
		verifier:  verifier,
		patrol:    patrol.NewHub(),
		signaling: signaling.NewHub(),
		relay:     relay.NewHub(),
		cfg:       cfg,
		mux:       http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	// Public metadata & health
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/meta", s.handleMeta)
	s.mux.HandleFunc("GET /api/v1/rules/latest", s.handleLatestRule)

	// Device enrollment & agent polling (no user JWT required)
	s.mux.HandleFunc("POST /api/v1/enroll", s.handleEnroll)
	s.mux.HandleFunc("POST /api/v1/agent/heartbeat", s.requireDevice(s.handleHeartbeat))
	s.mux.HandleFunc("GET /api/v1/agent/tasks", s.requireDevice(s.handleAgentClaimTasks))
	s.mux.HandleFunc("POST /api/v1/agent/tasks/{taskID}/result", s.requireDevice(s.handleAgentTaskResult))
	s.mux.HandleFunc("GET /api/v1/agent/patrol/ws", s.requireDevice(s.handleAgentPatrolWS))

	// Console authenticated user endpoints
	s.mux.HandleFunc("GET /api/v1/me", s.requireUser(s.handleMe))
	s.mux.HandleFunc("GET /api/v1/orgs", s.requireUser(s.handleListOrgs))
	s.mux.HandleFunc("POST /api/v1/orgs", s.requireUser(s.handleCreateOrg))

	// Same-account device discovery, P2P hole-punch signaling & encrypted relay fallback
	s.mux.HandleFunc("GET /api/v1/p2p/peers", s.requireUser(s.handleP2PPeers))
	s.mux.HandleFunc("GET /api/v1/p2p/ws", s.requireUser(s.handleP2PWS))
	s.mux.HandleFunc("GET /api/v1/p2p/relay/{sessionID}", s.requireUser(s.handleP2PRelayWS))

	// Organization-scoped RBAC endpoints
	s.mux.HandleFunc("GET /api/v1/orgs/{orgID}/overview", s.requireOrgPerm(rbac.PermOrgRead, s.handleOverview))
	s.mux.HandleFunc("GET /api/v1/orgs/{orgID}/members", s.requireOrgPerm(rbac.PermMemberRead, s.handleListMembers))
	s.mux.HandleFunc("POST /api/v1/orgs/{orgID}/members", s.requireOrgPerm(rbac.PermMemberWrite, s.handleUpsertMember))
	s.mux.HandleFunc("PATCH /api/v1/orgs/{orgID}/members/{userID}", s.requireOrgPerm(rbac.PermMemberWrite, s.handlePatchMember))
	s.mux.HandleFunc("DELETE /api/v1/orgs/{orgID}/members/{userID}", s.requireOrgPerm(rbac.PermMemberWrite, s.handleDeleteMember))

	s.mux.HandleFunc("GET /api/v1/orgs/{orgID}/tokens", s.requireOrgPerm(rbac.PermTokenManage, s.handleListTokens))
	s.mux.HandleFunc("POST /api/v1/orgs/{orgID}/tokens", s.requireOrgPerm(rbac.PermTokenManage, s.handleCreateToken))
	s.mux.HandleFunc("DELETE /api/v1/orgs/{orgID}/tokens/{tokenID}", s.requireOrgPerm(rbac.PermTokenManage, s.handleRevokeToken))

	s.mux.HandleFunc("GET /api/v1/orgs/{orgID}/devices", s.requireOrgPerm(rbac.PermDeviceRead, s.handleListDevices))
	s.mux.HandleFunc("GET /api/v1/orgs/{orgID}/devices/{deviceID}", s.requireOrgPerm(rbac.PermDeviceRead, s.handleGetDevice))
	s.mux.HandleFunc("DELETE /api/v1/orgs/{orgID}/devices/{deviceID}", s.requireOrgPerm(rbac.PermDeviceWrite, s.handleDeleteDevice))
	s.mux.HandleFunc("GET /api/v1/orgs/{orgID}/patrol/online", s.requireOrgPerm(rbac.PermDeviceRead, s.handlePatrolOnline))
	s.mux.HandleFunc("GET /api/v1/orgs/{orgID}/devices/{deviceID}/patrol/ws", s.requireOrgPerm(rbac.PermDeviceRead, s.handleViewerPatrolWS))

	s.mux.HandleFunc("GET /api/v1/orgs/{orgID}/tasks", s.requireOrgPerm(rbac.PermTaskRead, s.handleListTasks))
	s.mux.HandleFunc("POST /api/v1/orgs/{orgID}/tasks", s.requireOrgPerm(rbac.PermTaskCreate, s.handleCreateTasks))
	s.mux.HandleFunc("POST /api/v1/orgs/{orgID}/tasks/{taskID}/cancel", s.requireOrgPerm(rbac.PermTaskCancel, s.handleCancelTask))

	s.mux.HandleFunc("GET /api/v1/orgs/{orgID}/audit", s.requireOrgPerm(rbac.PermAuditRead, s.handleListAudit))
	s.mux.HandleFunc("POST /api/v1/orgs/{orgID}/rules", s.requireOrgPerm(rbac.PermRulesManage, s.handlePublishRule))

	// Embedded React SPA fallback
	if s.cfg.WebFS != nil {
		s.mux.HandleFunc("/", s.handleSPA)
	}
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeErr(w, http.StatusNotFound, "接口不存在")
		return
	}
	clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if clean == "" {
		clean = "index.html"
	}
	if _, err := fs.Stat(s.cfg.WebFS, clean); err != nil {
		clean = "index.html"
	}
	http.ServeFileFS(w, r, s.cfg.WebFS, clean)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "数据库未就绪")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now().UTC()})
}

func (s *Server) handleMeta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":          s.cfg.BrandName,
		"auth_endpoint":  s.cfg.LogtoEndpoint,
		"auth_app_id":    s.cfg.LogtoAppID,
		"auth_audience":  s.cfg.LogtoAudience,
		"stun_addr":      s.cfg.STUNAddr,
		"relay_enabled":  true,
		"client_version": s.cfg.ClientVersion,
		"client_notes":   s.cfg.ClientNotes,
		"dev_auth_mode":  s.cfg.DevAuthMode,
	})
}

func (s *Server) handleP2PRelayWS(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	sessionID := r.PathValue("sessionID")
	role := r.URL.Query().Get("role")
	s.relay.ServeWS(w, r, p.UserID, sessionID, role)
}

func (s *Server) handleP2PPeers(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"peers":     s.signaling.ListPeers(p.UserID),
		"stun_addr": s.cfg.STUNAddr,
	})
}

func (s *Server) handleP2PWS(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	s.signaling.ServeWS(w, r, p.UserID)
}

func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.authenticateUser(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "请先登录灵方账号")
			return
		}
		ctx := context.WithValue(r.Context(), ctxPrincipal, p)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) authenticateUser(r *http.Request) (auth.Principal, bool) {
	if s.cfg.DevAuthMode {
		raw := strings.TrimSpace(r.Header.Get("X-Dev-User"))
		if raw == "" {
			raw = strings.TrimSpace(r.URL.Query().Get("dev_user"))
		}
		if raw != "" {
			if decoded, err := url.PathUnescape(raw); err == nil {
				raw = decoded
			}
			parts := strings.SplitN(raw, ":", 3)
			id := strings.TrimSpace(parts[0])
			if id != "" {
				email, name := "", id
				if len(parts) > 1 {
					email = strings.TrimSpace(parts[1])
				}
				if len(parts) > 2 && strings.TrimSpace(parts[2]) != "" {
					name = strings.TrimSpace(parts[2])
				}
				return auth.Principal{UserID: id, Email: email, DisplayName: name}, true
			}
		}
	}
	hdr := r.Header.Get("Authorization")
	tok := ""
	if strings.HasPrefix(hdr, "Bearer ") {
		tok = strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
	} else {
		tok = strings.TrimSpace(r.URL.Query().Get("access_token"))
	}
	if tok == "" || s.verifier == nil {
		return auth.Principal{}, false
	}
	p, err := s.verifier.Verify(r.Context(), tok)
	if err != nil {
		return auth.Principal{}, false
	}
	return p, true
}

func (s *Server) requireOrgPerm(perm rbac.Permission, next http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		p := principalFrom(r)
		orgID := r.PathValue("orgID")
		mem, err := s.store.GetMember(r.Context(), orgID, p.UserID)
		if err != nil {
			writeErr(w, http.StatusForbidden, "无权访问该组织")
			return
		}
		if !rbac.Allow(mem.Role, perm) {
			writeErr(w, http.StatusForbidden, "当前角色权限不足")
			return
		}
		ctx := context.WithValue(r.Context(), ctxMember, mem)
		next(w, r.WithContext(ctx))
	})
}

func (s *Server) requireDevice(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(hdr, "Device ") {
			writeErr(w, http.StatusUnauthorized, "缺少设备认证凭据")
			return
		}
		raw := strings.TrimSpace(strings.TrimPrefix(hdr, "Device "))
		devID, secret, ok := strings.Cut(raw, ".")
		if !ok || devID == "" || secret == "" {
			writeErr(w, http.StatusUnauthorized, "设备认证格式无效")
			return
		}
		dev, err := s.store.GetDeviceByAuth(r.Context(), devID, hashSecret(secret))
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "设备认证失败")
			return
		}
		ctx := context.WithValue(r.Context(), ctxDevice, dev)
		next(w, r.WithContext(ctx))
	}
}

func principalFrom(r *http.Request) auth.Principal {
	p, _ := r.Context().Value(ctxPrincipal).(auth.Principal)
	return p
}

func memberFrom(r *http.Request) store.Member {
	m, _ := r.Context().Value(ctxMember).(store.Member)
	return m
}

func deviceFrom(r *http.Request) store.Device {
	d, _ := r.Context().Value(ctxDevice).(store.Device)
	return d
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	orgs, err := s.store.ListUserOrgs(r.Context(), p.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if orgs == nil {
		orgs = []store.Organization{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": p, "orgs": orgs})
}

func (s *Server) handleListOrgs(w http.ResponseWriter, r *http.Request) {
	orgs, err := s.store.ListUserOrgs(r.Context(), principalFrom(r).UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if orgs == nil {
		orgs = []store.Organization{}
	}
	writeJSON(w, http.StatusOK, orgs)
}

func (s *Server) handleCreateOrg(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		Slug       string `json:"slug"`
		LogtoOrgID string `json:"logto_org_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	name := strings.TrimSpace(body.Name)
	slug := strings.ToLower(strings.TrimSpace(body.Slug))
	if name == "" || !slugRe.MatchString(slug) {
		writeErr(w, http.StatusBadRequest, "请填写组织名称和合法的组织标识（小写字母、数字或短横线）")
		return
	}
	p := principalFrom(r)
	org, err := s.store.CreateOrg(r.Context(), store.Organization{
		ID:         newID("org"),
		Slug:       slug,
		Name:       name,
		LogtoOrgID: strings.TrimSpace(body.LogtoOrgID),
		Plan:       "standard",
		MaxDevices: 100,
	}, store.Member{
		UserID:      p.UserID,
		Email:       p.Email,
		DisplayName: p.DisplayName,
		Role:        rbac.RoleOwner,
	})
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "该组织标识已被占用")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r.Context(), org.ID, p, "org.create", "organization", org.ID, map[string]any{"name": name, "slug": slug})
	writeJSON(w, http.StatusCreated, org)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ov, err := s.store.GetOverview(r.Context(), r.PathValue("orgID"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if ov.RecentAudit == nil {
		ov.RecentAudit = []store.AuditLog{}
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListMembers(r.Context(), r.PathValue("orgID"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleUpsertMember(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID      string    `json:"user_id"`
		Email       string    `json:"email"`
		DisplayName string    `json:"display_name"`
		Role        rbac.Role `json:"role"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	body.UserID = strings.TrimSpace(body.UserID)
	if body.UserID == "" || !rbac.CanAssignRole(memberFrom(r).Role, body.Role) {
		writeErr(w, http.StatusForbidden, "无效的成员 ID 或无权授予该角色")
		return
	}
	orgID := r.PathValue("orgID")
	mem, err := s.store.UpsertMember(r.Context(), store.Member{
		OrgID:       orgID,
		UserID:      body.UserID,
		Email:       strings.TrimSpace(body.Email),
		DisplayName: strings.TrimSpace(body.DisplayName),
		Role:        body.Role,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r.Context(), orgID, principalFrom(r), "member.upsert", "member", mem.UserID, map[string]any{"role": mem.Role})
	writeJSON(w, http.StatusOK, mem)
}

func (s *Server) handlePatchMember(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role rbac.Role `json:"role"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	actor := memberFrom(r)
	if !rbac.CanAssignRole(actor.Role, body.Role) {
		writeErr(w, http.StatusForbidden, "无权修改为该角色")
		return
	}
	orgID := r.PathValue("orgID")
	targetID := r.PathValue("userID")
	mem, err := s.store.UpsertMember(r.Context(), store.Member{
		OrgID:  orgID,
		UserID: targetID,
		Role:   body.Role,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r.Context(), orgID, principalFrom(r), "member.role", "member", targetID, map[string]any{"role": body.Role})
	writeJSON(w, http.StatusOK, mem)
}

func (s *Server) handleDeleteMember(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	targetID := r.PathValue("userID")
	err := s.store.DeleteMember(r.Context(), orgID, targetID)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "成员不存在")
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "至少需保留一名组织拥有者")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r.Context(), orgID, principalFrom(r), "member.remove", "member", targetID, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListTokens(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListTokens(r.Context(), r.PathValue("orgID"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []store.EnrollmentToken{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name         string `json:"name"`
		MaxUses      int    `json:"max_uses"`
		ExpiresHours int    `json:"expires_hours"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "请填写令牌备注名称")
		return
	}
	rawToken := "ld_enroll_" + randomHex(20)
	var exp *time.Time
	if body.ExpiresHours > 0 {
		t := time.Now().UTC().Add(time.Duration(body.ExpiresHours) * time.Hour)
		exp = &t
	}
	orgID := r.PathValue("orgID")
	p := principalFrom(r)
	tok, err := s.store.CreateToken(r.Context(), store.EnrollmentToken{
		ID:        newID("tok"),
		OrgID:     orgID,
		Name:      name,
		TokenHash: hashSecret(rawToken),
		MaxUses:   max(0, body.MaxUses),
		ExpiresAt: exp,
		CreatedBy: p.UserID,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r.Context(), orgID, p, "token.create", "enrollment_token", tok.ID, map[string]any{"name": name, "max_uses": tok.MaxUses})
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":           tok,
		"plaintext_token": rawToken,
	})
}

func (s *Server) handleRevokeToken(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	tokID := r.PathValue("tokenID")
	if err := s.store.RevokeToken(r.Context(), orgID, tokID); err != nil {
		writeErr(w, http.StatusNotFound, "令牌不存在")
		return
	}
	s.audit(r.Context(), orgID, principalFrom(r), "token.revoke", "enrollment_token", tokID, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EnrollmentToken   string `json:"enrollment_token"`
		Name              string `json:"name"`
		Hostname          string `json:"hostname"`
		OS                string `json:"os"`
		Arch              string `json:"arch"`
		PlatformName      string `json:"platform_name"`
		CPUCount          int    `json:"cpu_count"`
		LocalIP           string `json:"local_ip"`
		AgentVersion      string `json:"agent_version"`
		AVEngine          string `json:"av_engine"`
		AVStatus          string `json:"av_status"`
		RemoteAddr        string `json:"remote_addr"`
		RemoteFingerprint string `json:"remote_fingerprint"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	rawTok := strings.TrimSpace(body.EnrollmentToken)
	if rawTok == "" {
		writeErr(w, http.StatusBadRequest, "缺少接入令牌")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = strings.TrimSpace(body.Hostname)
	}
	if name == "" {
		name = "未命名设备"
	}
	secret := randomHex(24)
	dev, err := s.store.EnrollDevice(r.Context(), hashSecret(rawTok), store.Device{
		ID:                newID("dev"),
		Name:              name,
		Hostname:          body.Hostname,
		OS:                body.OS,
		Arch:              body.Arch,
		PlatformName:      body.PlatformName,
		CPUCount:          body.CPUCount,
		LocalIP:           body.LocalIP,
		AgentVersion:      body.AgentVersion,
		AVEngine:          body.AVEngine,
		AVStatus:          body.AVStatus,
		FreezeMode:        "thawed",
		RemoteAddr:        body.RemoteAddr,
		RemoteFingerprint: body.RemoteFingerprint,
		SecretHash:        hashSecret(secret),
	})
	if errors.Is(err, store.ErrTokenBad) {
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "已达到该组织设备配额上限")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.AppendAudit(r.Context(), store.AuditLog{
		ID:         newID("aud"),
		OrgID:      dev.OrgID,
		ActorID:    dev.ID,
		ActorName:  dev.Name,
		Action:     "device.enroll",
		TargetType: "device",
		TargetID:   dev.ID,
		Detail:     mustJSON(map[string]any{"os": dev.OS, "ip": dev.LocalIP}),
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"device":        dev,
		"device_secret": secret,
	})
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	var hb store.HeartbeatInput
	if err := decodeJSON(r, &hb); err != nil {
		writeErr(w, http.StatusBadRequest, "心跳报文无效")
		return
	}
	dev, err := s.store.UpdateHeartbeat(r.Context(), deviceFrom(r).ID, hb)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"server_time": time.Now().UTC(),
		"device_id":   dev.ID,
	})
}

func (s *Server) handleAgentClaimTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.store.ClaimPendingTasks(r.Context(), deviceFrom(r).ID, 10)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tasks == nil {
		tasks = []store.Task{}
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (s *Server) handleAgentPatrolWS(w http.ResponseWriter, r *http.Request) {
	dev := deviceFrom(r)
	s.patrol.ServeAgentWS(w, r, dev.ID)
}

func (s *Server) handlePatrolOnline(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	devs, err := s.store.ListDevices(r.Context(), orgID, store.DeviceFilter{})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	allowed := make(map[string]struct{}, len(devs))
	for _, d := range devs {
		allowed[d.ID] = struct{}{}
	}
	states := s.patrol.OnlineStates(allowed)
	ids := make([]string, 0, len(states))
	for _, st := range states {
		ids = append(ids, st.DeviceID)
	}
	if states == nil {
		states = []patrol.DeviceState{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_ids": ids,
		"states":     states,
	})
}

func (s *Server) handleViewerPatrolWS(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	devID := r.PathValue("deviceID")
	if _, err := s.store.GetDevice(r.Context(), orgID, devID); err != nil {
		writeErr(w, http.StatusNotFound, "设备不存在")
		return
	}
	mem := memberFrom(r)
	canControl := rbac.Allow(mem.Role, rbac.PermTaskCreate)
	mode := r.URL.Query().Get("mode")
	s.patrol.ServeViewerWS(w, r, devID, mode, canControl)
}

func (s *Server) handleAgentTaskResult(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Status store.TaskStatus `json:"status"`
		Result json.RawMessage  `json:"result"`
		Error  string           `json:"error"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "结果报文无效")
		return
	}
	if body.Status != store.TaskSucceeded && body.Status != store.TaskFailed {
		writeErr(w, http.StatusBadRequest, "任务结果状态仅允许 succeeded 或 failed")
		return
	}
	dev := deviceFrom(r)
	task, err := s.store.CompleteTask(r.Context(), dev.ID, r.PathValue("taskID"), body.Status, body.Result, body.Error)
	if err != nil {
		writeErr(w, http.StatusNotFound, "任务不存在")
		return
	}
	_ = s.store.AppendAudit(r.Context(), store.AuditLog{
		ID:         newID("aud"),
		OrgID:      dev.OrgID,
		ActorID:    dev.ID,
		ActorName:  dev.Name,
		Action:     "task." + string(body.Status),
		TargetType: "task",
		TargetID:   task.ID,
		Detail:     mustJSON(map[string]any{"kind": task.Kind, "error": body.Error}),
	})
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	devs, err := s.store.ListDevices(r.Context(), r.PathValue("orgID"), store.DeviceFilter{
		Query:  q.Get("q"),
		Status: q.Get("status"),
		OS:     q.Get("os"),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if devs == nil {
		devs = []store.Device{}
	}
	writeJSON(w, http.StatusOK, devs)
}

func (s *Server) handleGetDevice(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	devID := r.PathValue("deviceID")
	dev, err := s.store.GetDevice(r.Context(), orgID, devID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "设备不存在")
		return
	}
	tasks, _ := s.store.ListTasks(r.Context(), orgID, devID, 20)
	if tasks == nil {
		tasks = []store.Task{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"device": dev, "tasks": tasks})
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	devID := r.PathValue("deviceID")
	if err := s.store.DeleteDevice(r.Context(), orgID, devID); err != nil {
		writeErr(w, http.StatusNotFound, "设备不存在")
		return
	}
	s.audit(r.Context(), orgID, principalFrom(r), "device.remove", "device", devID, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.ListTasks(r.Context(), r.PathValue("orgID"), r.URL.Query().Get("device_id"), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []store.Task{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateTasks(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeviceIDs []string        `json:"device_ids"`
		Kind      store.TaskKind  `json:"kind"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	if !store.ValidTaskKind(body.Kind) {
		writeErr(w, http.StatusBadRequest, "不支持的任务类型")
		return
	}
	if len(body.DeviceIDs) == 0 {
		writeErr(w, http.StatusBadRequest, "请至少选择一台目标设备")
		return
	}
	orgID := r.PathValue("orgID")
	p := principalFrom(r)
	tasks := make([]store.Task, 0, len(body.DeviceIDs))
	for _, devID := range body.DeviceIDs {
		tasks = append(tasks, store.Task{
			ID:        newID("tsk"),
			OrgID:     orgID,
			DeviceID:  strings.TrimSpace(devID),
			Kind:      body.Kind,
			Payload:   body.Payload,
			CreatedBy: p.UserID,
		})
	}
	created, err := s.store.CreateTasks(r.Context(), tasks)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "部分目标设备不存在或不属于当前组织")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r.Context(), orgID, p, "task.dispatch", "task", "", map[string]any{"kind": body.Kind, "count": len(created)})
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgID")
	taskID := r.PathValue("taskID")
	task, err := s.store.CancelTask(r.Context(), orgID, taskID)
	if err != nil {
		writeErr(w, http.StatusConflict, "任务当前状态无法取消")
		return
	}
	s.audit(r.Context(), orgID, principalFrom(r), "task.cancel", "task", taskID, nil)
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.ListAudit(r.Context(), r.PathValue("orgID"), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []store.AuditLog{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleLatestRule(w http.ResponseWriter, r *http.Request) {
	rel, err := s.store.GetLatestRule(r.Context(), r.URL.Query().Get("channel"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if rel == nil {
		writeJSON(w, http.StatusOK, map[string]any{"release": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"release": rel})
}

func (s *Server) handlePublishRule(w http.ResponseWriter, r *http.Request) {
	var body store.RuleRelease
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	if strings.TrimSpace(body.Version) == "" || strings.TrimSpace(body.SHA256) == "" || strings.TrimSpace(body.DownloadURL) == "" {
		writeErr(w, http.StatusBadRequest, "请填写版本号、校验值与下载地址")
		return
	}
	body.ID = newID("rul")
	rel, err := s.store.PublishRule(r.Context(), body)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "该规则库版本已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r.Context(), r.PathValue("orgID"), principalFrom(r), "rule.publish", "rule_release", rel.ID, map[string]any{"version": rel.Version})
	writeJSON(w, http.StatusCreated, rel)
}

func (s *Server) audit(ctx context.Context, orgID string, p auth.Principal, action, targetType, targetID string, detail map[string]any) {
	_ = s.store.AppendAudit(ctx, store.AuditLog{
		ID:         newID("aud"),
		OrgID:      orgID,
		ActorID:    p.UserID,
		ActorName:  p.DisplayName,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     mustJSON(detail),
	})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func mustJSON(v any) json.RawMessage {
	if v == nil {
		return json.RawMessage(`{}`)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return b
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newID(prefix string) string {
	return prefix + "_" + randomHex(8)
}

func hashSecret(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
