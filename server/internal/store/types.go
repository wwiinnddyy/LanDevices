package store

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/wwiinnddyy/LanDevices/server/internal/rbac"
)

// OnlineWindow defines how recently a device must have sent a heartbeat to be marked online.
const OnlineWindow = 90 * time.Second

var (
	ErrNotFound = errors.New("资源不存在")
	ErrConflict = errors.New("资源冲突或已存在")
	ErrInvalid  = errors.New("参数无效")
	ErrTokenBad = errors.New("接入令牌无效、已过期或已达使用上限")
)

type Organization struct {
	ID         string    `json:"id"`
	Slug       string    `json:"slug"`
	Name       string    `json:"name"`
	LogtoOrgID string    `json:"logto_org_id,omitempty"`
	Plan       string    `json:"plan"`
	MaxDevices int       `json:"max_devices"`
	Role       rbac.Role `json:"role,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type Member struct {
	OrgID       string    `json:"org_id"`
	UserID      string    `json:"user_id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Role        rbac.Role `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
}

type EnrollmentToken struct {
	ID        string     `json:"id"`
	OrgID     string     `json:"org_id"`
	Name      string     `json:"name"`
	TokenHash string     `json:"-"`
	MaxUses   int        `json:"max_uses"`
	UsedCount int        `json:"used_count"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	CreatedBy string     `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

type Device struct {
	ID                string    `json:"id"`
	OrgID             string    `json:"org_id"`
	Name              string    `json:"name"`
	Hostname          string    `json:"hostname"`
	OS                string    `json:"os"`
	Arch              string    `json:"arch"`
	PlatformName      string    `json:"platform_name"`
	CPUCount          int       `json:"cpu_count"`
	UsedCPUPct        float64   `json:"used_cpu_pct"`
	LocalIP           string    `json:"local_ip"`
	TotalMem          int64     `json:"total_mem"`
	UsedMemPct        float64   `json:"used_mem_pct"`
	TotalDisk         int64     `json:"total_disk"`
	UsedDiskPct       float64   `json:"used_disk_pct"`
	AgentVersion      string    `json:"agent_version"`
	AVEngine          string    `json:"av_engine"`
	AVStatus          string    `json:"av_status"`
	FreezeMode        string    `json:"freeze_mode"`
	RemoteAddr        string    `json:"remote_addr"`
	RemoteFingerprint string    `json:"remote_fingerprint"`
	SecretHash        string    `json:"-"`
	Online            bool      `json:"online"`
	LastSeenAt        time.Time `json:"last_seen_at"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type TaskKind string

const (
	TaskHealthCheck TaskKind = "health_check"
	TaskAVScan      TaskKind = "av_scan"
	TaskCleanJunk   TaskKind = "clean_junk"
	TaskFreezeMode  TaskKind = "freeze_mode"
	TaskRemoteInfo  TaskKind = "remote_info"
)

func ValidTaskKind(k TaskKind) bool {
	switch k {
	case TaskHealthCheck, TaskAVScan, TaskCleanJunk, TaskFreezeMode, TaskRemoteInfo:
		return true
	default:
		return false
	}
}

type TaskStatus string

const (
	TaskPending   TaskStatus = "pending"
	TaskRunning   TaskStatus = "running"
	TaskSucceeded TaskStatus = "succeeded"
	TaskFailed    TaskStatus = "failed"
	TaskCancelled TaskStatus = "cancelled"
)

type Task struct {
	ID         string          `json:"id"`
	OrgID      string          `json:"org_id"`
	DeviceID   string          `json:"device_id"`
	DeviceName string          `json:"device_name,omitempty"`
	Kind       TaskKind        `json:"kind"`
	Payload    json.RawMessage `json:"payload"`
	Status     TaskStatus      `json:"status"`
	Result     json.RawMessage `json:"result,omitempty"`
	Error      string          `json:"error,omitempty"`
	CreatedBy  string          `json:"created_by"`
	CreatedAt  time.Time       `json:"created_at"`
	StartedAt  *time.Time      `json:"started_at,omitempty"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
}

type AuditLog struct {
	ID         string          `json:"id"`
	OrgID      string          `json:"org_id"`
	ActorID    string          `json:"actor_id"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	Detail     json.RawMessage `json:"detail"`
	CreatedAt  time.Time       `json:"created_at"`
}

type RuleRelease struct {
	ID          string    `json:"id"`
	Channel     string    `json:"channel"`
	Version     string    `json:"version"`
	SHA256      string    `json:"sha256"`
	SizeBytes   int64     `json:"size_bytes"`
	DownloadURL string    `json:"download_url"`
	Notes       string    `json:"notes"`
	PublishedAt time.Time `json:"published_at"`
}

type OrgOverview struct {
	TotalDevices  int            `json:"total_devices"`
	OnlineDevices int            `json:"online_devices"`
	PendingTasks  int            `json:"pending_tasks"`
	RunningTasks  int            `json:"running_tasks"`
	FailedTasks   int            `json:"failed_tasks"`
	AvgCPUPct     float64        `json:"avg_cpu_pct"`
	AvgMemPct     float64        `json:"avg_mem_pct"`
	AvgDiskPct    float64        `json:"avg_disk_pct"`
	ByOS          map[string]int `json:"by_os"`
	ByAVStatus    map[string]int `json:"by_av_status"`
	LatestRule    *RuleRelease   `json:"latest_rule,omitempty"`
	RecentAudit   []AuditLog     `json:"recent_audit"`
}

type DeviceFilter struct {
	Query  string
	Status string // "online", "offline", ""
	OS     string
}

type HeartbeatInput struct {
	Hostname          string  `json:"hostname"`
	OS                string  `json:"os"`
	Arch              string  `json:"arch"`
	PlatformName      string  `json:"platform_name"`
	CPUCount          int     `json:"cpu_count"`
	UsedCPUPct        float64 `json:"used_cpu_pct"`
	LocalIP           string  `json:"local_ip"`
	TotalMem          int64   `json:"total_mem"`
	UsedMemPct        float64 `json:"used_mem_pct"`
	TotalDisk         int64   `json:"total_disk"`
	UsedDiskPct       float64 `json:"used_disk_pct"`
	AgentVersion      string  `json:"agent_version"`
	AVEngine          string  `json:"av_engine"`
	AVStatus          string  `json:"av_status"`
	FreezeMode        string  `json:"freeze_mode"`
	RemoteAddr        string  `json:"remote_addr"`
	RemoteFingerprint string  `json:"remote_fingerprint"`
}
