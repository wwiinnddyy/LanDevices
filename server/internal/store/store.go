package store

import (
	"context"
	"encoding/json"

	"github.com/wwiinnddyy/LanDevices/server/internal/rbac"
)

// Store defines the multi-tenant persistence contract backed by PostgreSQL in production
// and an in-memory store for deterministic unit tests / local preview.
type Store interface {
	Close()
	Ping(ctx context.Context) error

	// Organizations & RBAC
	ListUserOrgs(ctx context.Context, userID string) ([]Organization, error)
	CreateOrg(ctx context.Context, org Organization, owner Member) (Organization, error)
	GetMember(ctx context.Context, orgID, userID string) (Member, error)
	ListMembers(ctx context.Context, orgID string) ([]Member, error)
	UpsertMember(ctx context.Context, m Member) (Member, error)
	DeleteMember(ctx context.Context, orgID, userID string) error

	// Enrollment tokens
	ListTokens(ctx context.Context, orgID string) ([]EnrollmentToken, error)
	CreateToken(ctx context.Context, tok EnrollmentToken) (EnrollmentToken, error)
	RevokeToken(ctx context.Context, orgID, tokenID string) error

	// Devices & enrollment
	EnrollDevice(ctx context.Context, tokenHash string, d Device) (Device, error)
	GetDeviceByAuth(ctx context.Context, deviceID, secretHash string) (Device, error)
	ListDevices(ctx context.Context, orgID string, f DeviceFilter) ([]Device, error)
	GetDevice(ctx context.Context, orgID, deviceID string) (Device, error)
	DeleteDevice(ctx context.Context, orgID, deviceID string) error
	UpdateHeartbeat(ctx context.Context, deviceID string, hb HeartbeatInput) (Device, error)

	// Task dispatch queue
	CreateTasks(ctx context.Context, tasks []Task) ([]Task, error)
	ListTasks(ctx context.Context, orgID string, deviceID string, limit int) ([]Task, error)
	ClaimPendingTasks(ctx context.Context, deviceID string, limit int) ([]Task, error)
	CompleteTask(ctx context.Context, deviceID, taskID string, status TaskStatus, result json.RawMessage, errText string) (Task, error)
	CancelTask(ctx context.Context, orgID, taskID string) (Task, error)

	// Audit & overview
	AppendAudit(ctx context.Context, log AuditLog) error
	ListAudit(ctx context.Context, orgID string, limit int) ([]AuditLog, error)
	GetOverview(ctx context.Context, orgID string) (OrgOverview, error)

	// ZAV signature rule releases
	GetLatestRule(ctx context.Context, channel string) (*RuleRelease, error)
	PublishRule(ctx context.Context, r RuleRelease) (RuleRelease, error)
}

func isOwnerRole(r rbac.Role) bool { return r == rbac.RoleOwner }
