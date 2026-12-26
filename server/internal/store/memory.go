package store

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryStore implements Store cleanly in memory for unit tests and local preview.
type MemoryStore struct {
	mu      sync.RWMutex
	orgs    map[string]Organization
	members map[string]map[string]Member // orgID -> userID -> Member
	tokens  map[string]EnrollmentToken
	devices map[string]Device
	tasks   map[string]Task
	audits  map[string][]AuditLog
	rules   []RuleRelease
}

// NewMemoryStore initializes an empty thread-safe MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		orgs:    map[string]Organization{},
		members: map[string]map[string]Member{},
		tokens:  map[string]EnrollmentToken{},
		devices: map[string]Device{},
		tasks:   map[string]Task{},
		audits:  map[string][]AuditLog{},
	}
}

func (m *MemoryStore) Close()               {}
func (m *MemoryStore) Ping(context.Context) error { return nil }

func (m *MemoryStore) ListUserOrgs(_ context.Context, userID string) ([]Organization, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Organization
	for orgID, members := range m.members {
		if mem, ok := members[userID]; ok {
			o := m.orgs[orgID]
			o.Role = mem.Role
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *MemoryStore) CreateOrg(_ context.Context, org Organization, owner Member) (Organization, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.orgs {
		if existing.Slug == org.Slug {
			return Organization{}, ErrConflict
		}
	}
	now := time.Now().UTC()
	if org.CreatedAt.IsZero() {
		org.CreatedAt = now
	}
	if owner.CreatedAt.IsZero() {
		owner.CreatedAt = now
	}
	owner.OrgID = org.ID
	m.orgs[org.ID] = org
	m.members[org.ID] = map[string]Member{owner.UserID: owner}
	org.Role = owner.Role
	return org, nil
}

func (m *MemoryStore) GetMember(_ context.Context, orgID, userID string) (Member, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mem, ok := m.members[orgID][userID]
	if !ok {
		return Member{}, ErrNotFound
	}
	return mem, nil
}

func (m *MemoryStore) ListMembers(_ context.Context, orgID string) ([]Member, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Member
	for _, mem := range m.members[orgID] {
		out = append(out, mem)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *MemoryStore) UpsertMember(_ context.Context, mem Member) (Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.orgs[mem.OrgID]; !ok {
		return Member{}, ErrNotFound
	}
	if m.members[mem.OrgID] == nil {
		m.members[mem.OrgID] = map[string]Member{}
	}
	if prev, ok := m.members[mem.OrgID][mem.UserID]; ok {
		mem.CreatedAt = prev.CreatedAt
		if mem.Email == "" {
			mem.Email = prev.Email
		}
		if mem.DisplayName == "" {
			mem.DisplayName = prev.DisplayName
		}
	} else if mem.CreatedAt.IsZero() {
		mem.CreatedAt = time.Now().UTC()
	}
	m.members[mem.OrgID][mem.UserID] = mem
	return mem, nil
}

func (m *MemoryStore) DeleteMember(_ context.Context, orgID, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	mem, ok := m.members[orgID][userID]
	if !ok {
		return ErrNotFound
	}
	if isOwnerRole(mem.Role) {
		owners := 0
		for _, other := range m.members[orgID] {
			if isOwnerRole(other.Role) {
				owners++
			}
		}
		if owners <= 1 {
			return ErrConflict
		}
	}
	delete(m.members[orgID], userID)
	return nil
}

func (m *MemoryStore) ListTokens(_ context.Context, orgID string) ([]EnrollmentToken, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []EnrollmentToken
	for _, t := range m.tokens {
		if t.OrgID == orgID {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *MemoryStore) CreateToken(_ context.Context, tok EnrollmentToken) (EnrollmentToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.orgs[tok.OrgID]; !ok {
		return EnrollmentToken{}, ErrNotFound
	}
	if tok.CreatedAt.IsZero() {
		tok.CreatedAt = time.Now().UTC()
	}
	m.tokens[tok.ID] = tok
	return tok, nil
}

func (m *MemoryStore) RevokeToken(_ context.Context, orgID, tokenID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tok, ok := m.tokens[tokenID]
	if !ok || tok.OrgID != orgID {
		return ErrNotFound
	}
	now := time.Now().UTC()
	tok.RevokedAt = &now
	m.tokens[tokenID] = tok
	return nil
}

func (m *MemoryStore) EnrollDevice(_ context.Context, tokenHash string, d Device) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var matchID string
	var tok EnrollmentToken
	now := time.Now().UTC()
	for id, t := range m.tokens {
		if t.TokenHash == tokenHash {
			matchID, tok = id, t
			break
		}
	}
	if matchID == "" || tok.RevokedAt != nil {
		return Device{}, ErrTokenBad
	}
	if tok.ExpiresAt != nil && now.After(*tok.ExpiresAt) {
		return Device{}, ErrTokenBad
	}
	if tok.MaxUses > 0 && tok.UsedCount >= tok.MaxUses {
		return Device{}, ErrTokenBad
	}
	org := m.orgs[tok.OrgID]
	if org.MaxDevices > 0 {
		cnt := 0
		for _, dev := range m.devices {
			if dev.OrgID == tok.OrgID {
				cnt++
			}
		}
		if cnt >= org.MaxDevices {
			return Device{}, ErrConflict
		}
	}
	tok.UsedCount++
	m.tokens[matchID] = tok
	d.OrgID = tok.OrgID
	d.CreatedAt = now
	d.UpdatedAt = now
	d.LastSeenAt = now
	d.Online = true
	m.devices[d.ID] = d
	return d, nil
}

func (m *MemoryStore) GetDeviceByAuth(_ context.Context, deviceID, secretHash string) (Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.devices[deviceID]
	if !ok || d.SecretHash != secretHash {
		return Device{}, ErrNotFound
	}
	d.Online = time.Since(d.LastSeenAt) <= OnlineWindow
	return d, nil
}

func (m *MemoryStore) ListDevices(_ context.Context, orgID string, f DeviceFilter) ([]Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(f.Query))
	osF := strings.ToLower(strings.TrimSpace(f.OS))
	now := time.Now()
	var out []Device
	for _, d := range m.devices {
		if d.OrgID != orgID {
			continue
		}
		d.Online = now.Sub(d.LastSeenAt) <= OnlineWindow
		if f.Status == "online" && !d.Online {
			continue
		}
		if f.Status == "offline" && d.Online {
			continue
		}
		if osF != "" && strings.ToLower(d.OS) != osF {
			continue
		}
		if q != "" {
			hay := strings.ToLower(d.Name + " " + d.Hostname + " " + d.LocalIP + " " + d.PlatformName)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeenAt.After(out[j].LastSeenAt) })
	return out, nil
}

func (m *MemoryStore) GetDevice(_ context.Context, orgID, deviceID string) (Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.devices[deviceID]
	if !ok || d.OrgID != orgID {
		return Device{}, ErrNotFound
	}
	d.Online = time.Since(d.LastSeenAt) <= OnlineWindow
	return d, nil
}

func (m *MemoryStore) DeleteDevice(_ context.Context, orgID, deviceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[deviceID]
	if !ok || d.OrgID != orgID {
		return ErrNotFound
	}
	delete(m.devices, deviceID)
	for id, t := range m.tasks {
		if t.DeviceID == deviceID {
			delete(m.tasks, id)
		}
	}
	return nil
}

func (m *MemoryStore) UpdateHeartbeat(_ context.Context, deviceID string, hb HeartbeatInput) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[deviceID]
	if !ok {
		return Device{}, ErrNotFound
	}
	now := time.Now().UTC()
	if hb.Hostname != "" {
		d.Hostname = hb.Hostname
	}
	if hb.OS != "" {
		d.OS = hb.OS
	}
	if hb.Arch != "" {
		d.Arch = hb.Arch
	}
	if hb.PlatformName != "" {
		d.PlatformName = hb.PlatformName
	}
	if hb.CPUCount > 0 {
		d.CPUCount = hb.CPUCount
	}
	d.UsedCPUPct = hb.UsedCPUPct
	if hb.LocalIP != "" {
		d.LocalIP = hb.LocalIP
	}
	if hb.TotalMem > 0 {
		d.TotalMem = hb.TotalMem
	}
	d.UsedMemPct = hb.UsedMemPct
	if hb.TotalDisk > 0 {
		d.TotalDisk = hb.TotalDisk
	}
	d.UsedDiskPct = hb.UsedDiskPct
	if hb.AgentVersion != "" {
		d.AgentVersion = hb.AgentVersion
	}
	if hb.AVEngine != "" {
		d.AVEngine = hb.AVEngine
	}
	if hb.AVStatus != "" {
		d.AVStatus = hb.AVStatus
	}
	if hb.FreezeMode != "" {
		d.FreezeMode = hb.FreezeMode
	}
	if hb.RemoteAddr != "" {
		d.RemoteAddr = hb.RemoteAddr
	}
	if hb.RemoteFingerprint != "" {
		d.RemoteFingerprint = hb.RemoteFingerprint
	}
	d.LastSeenAt = now
	d.UpdatedAt = now
	d.Online = true
	m.devices[deviceID] = d
	return d, nil
}

func (m *MemoryStore) CreateTasks(_ context.Context, tasks []Task) ([]Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	out := make([]Task, 0, len(tasks))
	for _, t := range tasks {
		dev, ok := m.devices[t.DeviceID]
		if !ok || dev.OrgID != t.OrgID {
			return nil, ErrNotFound
		}
		if t.CreatedAt.IsZero() {
			t.CreatedAt = now
		}
		if len(t.Payload) == 0 {
			t.Payload = json.RawMessage(`{}`)
		}
		t.Status = TaskPending
		t.DeviceName = dev.Name
		m.tasks[t.ID] = t
		out = append(out, t)
	}
	return out, nil
}

func (m *MemoryStore) ListTasks(_ context.Context, orgID, deviceID string, limit int) ([]Task, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 {
		limit = 100
	}
	var out []Task
	for _, t := range m.tasks {
		if t.OrgID != orgID {
			continue
		}
		if deviceID != "" && t.DeviceID != deviceID {
			continue
		}
		if d, ok := m.devices[t.DeviceID]; ok {
			t.DeviceName = d.Name
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryStore) ClaimPendingTasks(_ context.Context, deviceID string, limit int) ([]Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 10
	}
	now := time.Now().UTC()
	var ids []string
	for id, t := range m.tasks {
		if t.DeviceID == deviceID && t.Status == TaskPending {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return m.tasks[ids[i]].CreatedAt.Before(m.tasks[ids[j]].CreatedAt) })
	var out []Task
	for _, id := range ids {
		if len(out) >= limit {
			break
		}
		t := m.tasks[id]
		t.Status = TaskRunning
		t.StartedAt = &now
		m.tasks[id] = t
		out = append(out, t)
	}
	return out, nil
}

func (m *MemoryStore) CompleteTask(_ context.Context, deviceID, taskID string, status TaskStatus, result json.RawMessage, errText string) (Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok || t.DeviceID != deviceID {
		return Task{}, ErrNotFound
	}
	now := time.Now().UTC()
	t.Status = status
	t.Result = result
	t.Error = errText
	t.FinishedAt = &now
	m.tasks[taskID] = t
	return t, nil
}

func (m *MemoryStore) CancelTask(_ context.Context, orgID, taskID string) (Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok || t.OrgID != orgID {
		return Task{}, ErrNotFound
	}
	if t.Status != TaskPending && t.Status != TaskRunning {
		return Task{}, ErrConflict
	}
	now := time.Now().UTC()
	t.Status = TaskCancelled
	t.FinishedAt = &now
	m.tasks[taskID] = t
	return t, nil
}

func (m *MemoryStore) AppendAudit(_ context.Context, log AuditLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now().UTC()
	}
	if len(log.Detail) == 0 {
		log.Detail = json.RawMessage(`{}`)
	}
	m.audits[log.OrgID] = append([]AuditLog{log}, m.audits[log.OrgID]...)
	if len(m.audits[log.OrgID]) > 200 {
		m.audits[log.OrgID] = m.audits[log.OrgID][:200]
	}
	return nil
}

func (m *MemoryStore) ListAudit(_ context.Context, orgID string, limit int) ([]AuditLog, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 {
		limit = 100
	}
	src := m.audits[orgID]
	if len(src) > limit {
		src = src[:limit]
	}
	return slices.Clone(src), nil
}

func (m *MemoryStore) GetOverview(_ context.Context, orgID string) (OrgOverview, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ov := OrgOverview{
		ByOS:       map[string]int{},
		ByAVStatus: map[string]int{},
	}
	now := time.Now()
	var cpuSum, memSum, diskSum float64
	for _, d := range m.devices {
		if d.OrgID != orgID {
			continue
		}
		ov.TotalDevices++
		if now.Sub(d.LastSeenAt) <= OnlineWindow {
			ov.OnlineDevices++
		}
		osKey := d.OS
		if osKey == "" {
			osKey = "other"
		}
		ov.ByOS[osKey]++
		avKey := d.AVStatus
		if avKey == "" {
			avKey = "unknown"
		}
		ov.ByAVStatus[avKey]++
		cpuSum += d.UsedCPUPct
		memSum += d.UsedMemPct
		diskSum += d.UsedDiskPct
	}
	if ov.TotalDevices > 0 {
		ov.AvgCPUPct = cpuSum / float64(ov.TotalDevices)
		ov.AvgMemPct = memSum / float64(ov.TotalDevices)
		ov.AvgDiskPct = diskSum / float64(ov.TotalDevices)
	}
	for _, t := range m.tasks {
		if t.OrgID != orgID {
			continue
		}
		switch t.Status {
		case TaskPending:
			ov.PendingTasks++
		case TaskRunning:
			ov.RunningTasks++
		case TaskFailed:
			ov.FailedTasks++
		}
	}
	if len(m.rules) > 0 {
		r := m.rules[0]
		ov.LatestRule = &r
	}
	recent := m.audits[orgID]
	if len(recent) > 8 {
		recent = recent[:8]
	}
	ov.RecentAudit = slices.Clone(recent)
	return ov, nil
}

func (m *MemoryStore) GetLatestRule(_ context.Context, channel string) (*RuleRelease, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if channel == "" {
		channel = "stable"
	}
	for _, r := range m.rules {
		if r.Channel == channel {
			cp := r
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *MemoryStore) PublishRule(_ context.Context, r RuleRelease) (RuleRelease, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ex := range m.rules {
		if ex.Version == r.Version {
			return RuleRelease{}, ErrConflict
		}
	}
	if r.Channel == "" {
		r.Channel = "stable"
	}
	if r.PublishedAt.IsZero() {
		r.PublishedAt = time.Now().UTC()
	}
	m.rules = append([]RuleRelease{r}, m.rules...)
	return r, nil
}
