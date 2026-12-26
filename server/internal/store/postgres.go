package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wwiinnddyy/LanDevices/server/internal/rbac"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// PostgresStore implements Store on top of PostgreSQL via pgxpool.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// OpenPostgres connects to PostgreSQL and executes embedded idempotent schema migrations.
func OpenPostgres(ctx context.Context, dsn string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	ps := &PostgresStore{pool: pool}
	if err := ps.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return ps, nil
}

func (p *PostgresStore) Close()                      { p.pool.Close() }
func (p *PostgresStore) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

func (p *PostgresStore) migrate(ctx context.Context) error {
	if _, err := p.pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	for _, version := range []string{"001_init.sql", "002_cpu_pct.sql"} {
		var exists bool
		if err := p.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, version).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		sqlBytes, err := migrationFS.ReadFile("migrations/" + version)
		if err != nil {
			return err
		}
		tx, err := p.pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("apply migration %s: %w", version, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, version); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (p *PostgresStore) ListUserOrgs(ctx context.Context, userID string) ([]Organization, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT o.id, o.slug, o.name, o.logto_org_id, o.plan, o.max_devices, m.role, o.created_at
		FROM organizations o
		JOIN org_members m ON m.org_id = o.id
		WHERE m.user_id = $1
		ORDER BY o.created_at ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Organization
	for rows.Next() {
		var o Organization
		var role string
		if err := rows.Scan(&o.ID, &o.Slug, &o.Name, &o.LogtoOrgID, &o.Plan, &o.MaxDevices, &role, &o.CreatedAt); err != nil {
			return nil, err
		}
		o.Role = rbac.Role(role)
		out = append(out, o)
	}
	return out, rows.Err()
}

func (p *PostgresStore) CreateOrg(ctx context.Context, org Organization, owner Member) (Organization, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Organization{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	err = tx.QueryRow(ctx, `
		INSERT INTO organizations(id, slug, name, logto_org_id, plan, max_devices)
		VALUES($1, $2, $3, $4, $5, $6)
		RETURNING created_at`,
		org.ID, org.Slug, org.Name, org.LogtoOrgID, org.Plan, org.MaxDevices,
	).Scan(&org.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return Organization{}, ErrConflict
		}
		return Organization{}, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO org_members(org_id, user_id, email, display_name, role)
		VALUES($1, $2, $3, $4, $5)`,
		org.ID, owner.UserID, owner.Email, owner.DisplayName, string(owner.Role),
	)
	if err != nil {
		return Organization{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Organization{}, err
	}
	org.Role = owner.Role
	return org, nil
}

func (p *PostgresStore) GetMember(ctx context.Context, orgID, userID string) (Member, error) {
	var m Member
	var role string
	err := p.pool.QueryRow(ctx, `
		SELECT org_id, user_id, email, display_name, role, created_at
		FROM org_members WHERE org_id=$1 AND user_id=$2`, orgID, userID).
		Scan(&m.OrgID, &m.UserID, &m.Email, &m.DisplayName, &role, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, ErrNotFound
	}
	m.Role = rbac.Role(role)
	return m, err
}

func (p *PostgresStore) ListMembers(ctx context.Context, orgID string) ([]Member, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT org_id, user_id, email, display_name, role, created_at
		FROM org_members WHERE org_id=$1 ORDER BY created_at ASC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		var role string
		if err := rows.Scan(&m.OrgID, &m.UserID, &m.Email, &m.DisplayName, &role, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Role = rbac.Role(role)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (p *PostgresStore) UpsertMember(ctx context.Context, m Member) (Member, error) {
	var role string
	err := p.pool.QueryRow(ctx, `
		INSERT INTO org_members(org_id, user_id, email, display_name, role)
		VALUES($1, $2, $3, $4, $5)
		ON CONFLICT (org_id, user_id) DO UPDATE SET
			role = EXCLUDED.role,
			email = CASE WHEN EXCLUDED.email <> '' THEN EXCLUDED.email ELSE org_members.email END,
			display_name = CASE WHEN EXCLUDED.display_name <> '' THEN EXCLUDED.display_name ELSE org_members.display_name END
		RETURNING org_id, user_id, email, display_name, role, created_at`,
		m.OrgID, m.UserID, m.Email, m.DisplayName, string(m.Role),
	).Scan(&m.OrgID, &m.UserID, &m.Email, &m.DisplayName, &role, &m.CreatedAt)
	m.Role = rbac.Role(role)
	return m, err
}

func (p *PostgresStore) DeleteMember(ctx context.Context, orgID, userID string) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var role string
	if err := tx.QueryRow(ctx, `SELECT role FROM org_members WHERE org_id=$1 AND user_id=$2 FOR UPDATE`, orgID, userID).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if isOwnerRole(rbac.Role(role)) {
		var owners int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM org_members WHERE org_id=$1 AND role='owner'`, orgID).Scan(&owners); err != nil {
			return err
		}
		if owners <= 1 {
			return ErrConflict
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM org_members WHERE org_id=$1 AND user_id=$2`, orgID, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *PostgresStore) ListTokens(ctx context.Context, orgID string) ([]EnrollmentToken, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, org_id, name, max_uses, used_count, expires_at, created_by, created_at, revoked_at
		FROM enrollment_tokens WHERE org_id=$1 ORDER BY created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EnrollmentToken
	for rows.Next() {
		var t EnrollmentToken
		if err := rows.Scan(&t.ID, &t.OrgID, &t.Name, &t.MaxUses, &t.UsedCount, &t.ExpiresAt, &t.CreatedBy, &t.CreatedAt, &t.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *PostgresStore) CreateToken(ctx context.Context, tok EnrollmentToken) (EnrollmentToken, error) {
	err := p.pool.QueryRow(ctx, `
		INSERT INTO enrollment_tokens(id, org_id, name, token_hash, max_uses, expires_at, created_by)
		VALUES($1, $2, $3, $4, $5, $6, $7)
		RETURNING created_at`,
		tok.ID, tok.OrgID, tok.Name, tok.TokenHash, tok.MaxUses, tok.ExpiresAt, tok.CreatedBy,
	).Scan(&tok.CreatedAt)
	return tok, err
}

func (p *PostgresStore) RevokeToken(ctx context.Context, orgID, tokenID string) error {
	ct, err := p.pool.Exec(ctx, `UPDATE enrollment_tokens SET revoked_at=NOW() WHERE id=$1 AND org_id=$2 AND revoked_at IS NULL`, tokenID, orgID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresStore) EnrollDevice(ctx context.Context, tokenHash string, d Device) (Device, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Device{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tokID, orgID string
	var maxUses, usedCount int
	var expiresAt, revokedAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT id, org_id, max_uses, used_count, expires_at, revoked_at
		FROM enrollment_tokens WHERE token_hash=$1 FOR UPDATE`, tokenHash).
		Scan(&tokID, &orgID, &maxUses, &usedCount, &expiresAt, &revokedAt)
	if errors.Is(err, pgx.ErrNoRows) || revokedAt != nil {
		return Device{}, ErrTokenBad
	}
	if err != nil {
		return Device{}, err
	}
	if expiresAt != nil && time.Now().After(*expiresAt) {
		return Device{}, ErrTokenBad
	}
	if maxUses > 0 && usedCount >= maxUses {
		return Device{}, ErrTokenBad
	}

	var maxDevices, curDevices int
	if err := tx.QueryRow(ctx, `SELECT max_devices FROM organizations WHERE id=$1`, orgID).Scan(&maxDevices); err != nil {
		return Device{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM devices WHERE org_id=$1`, orgID).Scan(&curDevices); err != nil {
		return Device{}, err
	}
	if maxDevices > 0 && curDevices >= maxDevices {
		return Device{}, ErrConflict
	}

	if _, err := tx.Exec(ctx, `UPDATE enrollment_tokens SET used_count = used_count + 1 WHERE id=$1`, tokID); err != nil {
		return Device{}, err
	}
	d.OrgID = orgID
	err = tx.QueryRow(ctx, `
		INSERT INTO devices(id, org_id, name, hostname, os, arch, platform_name, cpu_count, used_cpu_pct, local_ip, total_mem, used_mem_pct, total_disk, used_disk_pct, agent_version, av_engine, av_status, freeze_mode, remote_addr, remote_fingerprint, secret_hash)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
		RETURNING last_seen_at, created_at, updated_at`,
		d.ID, d.OrgID, d.Name, d.Hostname, d.OS, d.Arch, d.PlatformName, d.CPUCount, d.UsedCPUPct, d.LocalIP,
		d.TotalMem, d.UsedMemPct, d.TotalDisk, d.UsedDiskPct, d.AgentVersion, d.AVEngine, d.AVStatus,
		d.FreezeMode, d.RemoteAddr, d.RemoteFingerprint, d.SecretHash,
	).Scan(&d.LastSeenAt, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return Device{}, err
	}
	d.Online = true
	return d, tx.Commit(ctx)
}

func (p *PostgresStore) GetDeviceByAuth(ctx context.Context, deviceID, secretHash string) (Device, error) {
	var d Device
	err := p.pool.QueryRow(ctx, `
		SELECT id, org_id, name, hostname, os, arch, platform_name, cpu_count, used_cpu_pct, local_ip, total_mem, used_mem_pct, total_disk, used_disk_pct, agent_version, av_engine, av_status, freeze_mode, remote_addr, remote_fingerprint, last_seen_at, created_at, updated_at
		FROM devices WHERE id=$1 AND secret_hash=$2`, deviceID, secretHash).
		Scan(&d.ID, &d.OrgID, &d.Name, &d.Hostname, &d.OS, &d.Arch, &d.PlatformName, &d.CPUCount, &d.UsedCPUPct, &d.LocalIP,
			&d.TotalMem, &d.UsedMemPct, &d.TotalDisk, &d.UsedDiskPct, &d.AgentVersion, &d.AVEngine, &d.AVStatus,
			&d.FreezeMode, &d.RemoteAddr, &d.RemoteFingerprint, &d.LastSeenAt, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	d.Online = time.Since(d.LastSeenAt) <= OnlineWindow
	return d, err
}

func (p *PostgresStore) ListDevices(ctx context.Context, orgID string, f DeviceFilter) ([]Device, error) {
	q := strings.ToLower(strings.TrimSpace(f.Query))
	osF := strings.ToLower(strings.TrimSpace(f.OS))
	rows, err := p.pool.Query(ctx, `
		SELECT id, org_id, name, hostname, os, arch, platform_name, cpu_count, used_cpu_pct, local_ip, total_mem, used_mem_pct, total_disk, used_disk_pct, agent_version, av_engine, av_status, freeze_mode, remote_addr, remote_fingerprint, last_seen_at, created_at, updated_at
		FROM devices WHERE org_id=$1
		AND ($2='' OR LOWER(os)=$2)
		AND ($3='' OR LOWER(name || ' ' || hostname || ' ' || local_ip || ' ' || platform_name) LIKE '%' || $3 || '%')
		ORDER BY last_seen_at DESC`, orgID, osF, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	var out []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.OrgID, &d.Name, &d.Hostname, &d.OS, &d.Arch, &d.PlatformName, &d.CPUCount, &d.UsedCPUPct, &d.LocalIP,
			&d.TotalMem, &d.UsedMemPct, &d.TotalDisk, &d.UsedDiskPct, &d.AgentVersion, &d.AVEngine, &d.AVStatus,
			&d.FreezeMode, &d.RemoteAddr, &d.RemoteFingerprint, &d.LastSeenAt, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		d.Online = now.Sub(d.LastSeenAt) <= OnlineWindow
		if f.Status == "online" && !d.Online {
			continue
		}
		if f.Status == "offline" && d.Online {
			continue
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetDevice(ctx context.Context, orgID, deviceID string) (Device, error) {
	var d Device
	err := p.pool.QueryRow(ctx, `
		SELECT id, org_id, name, hostname, os, arch, platform_name, cpu_count, used_cpu_pct, local_ip, total_mem, used_mem_pct, total_disk, used_disk_pct, agent_version, av_engine, av_status, freeze_mode, remote_addr, remote_fingerprint, last_seen_at, created_at, updated_at
		FROM devices WHERE org_id=$1 AND id=$2`, orgID, deviceID).
		Scan(&d.ID, &d.OrgID, &d.Name, &d.Hostname, &d.OS, &d.Arch, &d.PlatformName, &d.CPUCount, &d.UsedCPUPct, &d.LocalIP,
			&d.TotalMem, &d.UsedMemPct, &d.TotalDisk, &d.UsedDiskPct, &d.AgentVersion, &d.AVEngine, &d.AVStatus,
			&d.FreezeMode, &d.RemoteAddr, &d.RemoteFingerprint, &d.LastSeenAt, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	d.Online = time.Since(d.LastSeenAt) <= OnlineWindow
	return d, err
}

func (p *PostgresStore) DeleteDevice(ctx context.Context, orgID, deviceID string) error {
	ct, err := p.pool.Exec(ctx, `DELETE FROM devices WHERE org_id=$1 AND id=$2`, orgID, deviceID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresStore) UpdateHeartbeat(ctx context.Context, deviceID string, hb HeartbeatInput) (Device, error) {
	var d Device
	err := p.pool.QueryRow(ctx, `
		UPDATE devices SET
			hostname = CASE WHEN $2 <> '' THEN $2 ELSE hostname END,
			os = CASE WHEN $3 <> '' THEN $3 ELSE os END,
			arch = CASE WHEN $4 <> '' THEN $4 ELSE arch END,
			platform_name = CASE WHEN $5 <> '' THEN $5 ELSE platform_name END,
			cpu_count = CASE WHEN $6 > 0 THEN $6 ELSE cpu_count END,
			used_cpu_pct = $7,
			local_ip = CASE WHEN $8 <> '' THEN $8 ELSE local_ip END,
			total_mem = CASE WHEN $9 > 0 THEN $9 ELSE total_mem END,
			used_mem_pct = $10,
			total_disk = CASE WHEN $11 > 0 THEN $11 ELSE total_disk END,
			used_disk_pct = $12,
			agent_version = CASE WHEN $13 <> '' THEN $13 ELSE agent_version END,
			av_engine = CASE WHEN $14 <> '' THEN $14 ELSE av_engine END,
			av_status = CASE WHEN $15 <> '' THEN $15 ELSE av_status END,
			freeze_mode = CASE WHEN $16 <> '' THEN $16 ELSE freeze_mode END,
			remote_addr = CASE WHEN $17 <> '' THEN $17 ELSE remote_addr END,
			remote_fingerprint = CASE WHEN $18 <> '' THEN $18 ELSE remote_fingerprint END,
			last_seen_at = NOW(),
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, org_id, name, hostname, os, arch, platform_name, cpu_count, used_cpu_pct, local_ip, total_mem, used_mem_pct, total_disk, used_disk_pct, agent_version, av_engine, av_status, freeze_mode, remote_addr, remote_fingerprint, last_seen_at, created_at, updated_at`,
		deviceID, hb.Hostname, hb.OS, hb.Arch, hb.PlatformName, hb.CPUCount, hb.UsedCPUPct, hb.LocalIP,
		hb.TotalMem, hb.UsedMemPct, hb.TotalDisk, hb.UsedDiskPct, hb.AgentVersion,
		hb.AVEngine, hb.AVStatus, hb.FreezeMode, hb.RemoteAddr, hb.RemoteFingerprint,
	).Scan(&d.ID, &d.OrgID, &d.Name, &d.Hostname, &d.OS, &d.Arch, &d.PlatformName, &d.CPUCount, &d.UsedCPUPct, &d.LocalIP,
		&d.TotalMem, &d.UsedMemPct, &d.TotalDisk, &d.UsedDiskPct, &d.AgentVersion, &d.AVEngine, &d.AVStatus,
		&d.FreezeMode, &d.RemoteAddr, &d.RemoteFingerprint, &d.LastSeenAt, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	d.Online = true
	return d, err
}

func (p *PostgresStore) CreateTasks(ctx context.Context, tasks []Task) ([]Task, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	out := make([]Task, 0, len(tasks))
	for _, t := range tasks {
		var devName string
		if err := tx.QueryRow(ctx, `SELECT name FROM devices WHERE id=$1 AND org_id=$2`, t.DeviceID, t.OrgID).Scan(&devName); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrNotFound
			}
			return nil, err
		}
		if len(t.Payload) == 0 {
			t.Payload = json.RawMessage(`{}`)
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO tasks(id, org_id, device_id, kind, payload, status, created_by)
			VALUES($1,$2,$3,$4,$5,'pending',$6)
			RETURNING created_at`,
			t.ID, t.OrgID, t.DeviceID, string(t.Kind), t.Payload, t.CreatedBy,
		).Scan(&t.CreatedAt); err != nil {
			return nil, err
		}
		t.Status = TaskPending
		t.DeviceName = devName
		out = append(out, t)
	}
	return out, tx.Commit(ctx)
}

func (p *PostgresStore) ListTasks(ctx context.Context, orgID, deviceID string, limit int) ([]Task, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := p.pool.Query(ctx, `
		SELECT t.id, t.org_id, t.device_id, d.name, t.kind, t.payload, t.status, t.result, t.error, t.created_by, t.created_at, t.started_at, t.finished_at
		FROM tasks t JOIN devices d ON d.id = t.device_id
		WHERE t.org_id=$1 AND ($2='' OR t.device_id=$2)
		ORDER BY t.created_at DESC LIMIT $3`, orgID, deviceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		var t Task
		var kind, status string
		if err := rows.Scan(&t.ID, &t.OrgID, &t.DeviceID, &t.DeviceName, &kind, &t.Payload, &status, &t.Result, &t.Error, &t.CreatedBy, &t.CreatedAt, &t.StartedAt, &t.FinishedAt); err != nil {
			return nil, err
		}
		t.Kind = TaskKind(kind)
		t.Status = TaskStatus(status)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *PostgresStore) ClaimPendingTasks(ctx context.Context, deviceID string, limit int) ([]Task, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := p.pool.Query(ctx, `
		WITH claimed AS (
			SELECT id FROM tasks
			WHERE device_id=$1 AND status='pending'
			ORDER BY created_at ASC
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE tasks t SET status='running', started_at=NOW()
		FROM claimed WHERE t.id = claimed.id
		RETURNING t.id, t.org_id, t.device_id, t.kind, t.payload, t.status, t.created_by, t.created_at, t.started_at`, deviceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		var t Task
		var kind, status string
		if err := rows.Scan(&t.ID, &t.OrgID, &t.DeviceID, &kind, &t.Payload, &status, &t.CreatedBy, &t.CreatedAt, &t.StartedAt); err != nil {
			return nil, err
		}
		t.Kind = TaskKind(kind)
		t.Status = TaskStatus(status)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *PostgresStore) CompleteTask(ctx context.Context, deviceID, taskID string, status TaskStatus, result json.RawMessage, errText string) (Task, error) {
	var t Task
	var kind, st string
	err := p.pool.QueryRow(ctx, `
		UPDATE tasks SET status=$3, result=$4, error=$5, finished_at=NOW()
		WHERE id=$1 AND device_id=$2
		RETURNING id, org_id, device_id, kind, payload, status, result, error, created_by, created_at, started_at, finished_at`,
		taskID, deviceID, string(status), result, errText,
	).Scan(&t.ID, &t.OrgID, &t.DeviceID, &kind, &t.Payload, &st, &t.Result, &t.Error, &t.CreatedBy, &t.CreatedAt, &t.StartedAt, &t.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	t.Kind = TaskKind(kind)
	t.Status = TaskStatus(st)
	return t, err
}

func (p *PostgresStore) CancelTask(ctx context.Context, orgID, taskID string) (Task, error) {
	var t Task
	var kind, st string
	err := p.pool.QueryRow(ctx, `
		UPDATE tasks SET status='cancelled', finished_at=NOW()
		WHERE id=$1 AND org_id=$2 AND status IN ('pending', 'running')
		RETURNING id, org_id, device_id, kind, payload, status, result, error, created_by, created_at, started_at, finished_at`,
		taskID, orgID,
	).Scan(&t.ID, &t.OrgID, &t.DeviceID, &kind, &t.Payload, &st, &t.Result, &t.Error, &t.CreatedBy, &t.CreatedAt, &t.StartedAt, &t.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrConflict
	}
	t.Kind = TaskKind(kind)
	t.Status = TaskStatus(st)
	return t, err
}

func (p *PostgresStore) AppendAudit(ctx context.Context, log AuditLog) error {
	if len(log.Detail) == 0 {
		log.Detail = json.RawMessage(`{}`)
	}
	_, err := p.pool.Exec(ctx, `
		INSERT INTO audit_logs(id, org_id, actor_id, actor_name, action, target_type, target_id, detail)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		log.ID, log.OrgID, log.ActorID, log.ActorName, log.Action, log.TargetType, log.TargetID, log.Detail,
	)
	return err
}

func (p *PostgresStore) ListAudit(ctx context.Context, orgID string, limit int) ([]AuditLog, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := p.pool.Query(ctx, `
		SELECT id, org_id, actor_id, actor_name, action, target_type, target_id, detail, created_at
		FROM audit_logs WHERE org_id=$1 ORDER BY created_at DESC LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditLog
	for rows.Next() {
		var l AuditLog
		if err := rows.Scan(&l.ID, &l.OrgID, &l.ActorID, &l.ActorName, &l.Action, &l.TargetType, &l.TargetID, &l.Detail, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetOverview(ctx context.Context, orgID string) (OrgOverview, error) {
	devs, err := p.ListDevices(ctx, orgID, DeviceFilter{})
	if err != nil {
		return OrgOverview{}, err
	}
	ov := OrgOverview{
		ByOS:       map[string]int{},
		ByAVStatus: map[string]int{},
	}
	var cpuSum, memSum, diskSum float64
	for _, d := range devs {
		ov.TotalDevices++
		if d.Online {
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
	_ = p.pool.QueryRow(ctx, `SELECT COUNT(*) FROM tasks WHERE org_id=$1 AND status='pending'`, orgID).Scan(&ov.PendingTasks)
	_ = p.pool.QueryRow(ctx, `SELECT COUNT(*) FROM tasks WHERE org_id=$1 AND status='running'`, orgID).Scan(&ov.RunningTasks)
	_ = p.pool.QueryRow(ctx, `SELECT COUNT(*) FROM tasks WHERE org_id=$1 AND status='failed'`, orgID).Scan(&ov.FailedTasks)
	ov.LatestRule, _ = p.GetLatestRule(ctx, "stable")
	ov.RecentAudit, _ = p.ListAudit(ctx, orgID, 8)
	return ov, nil
}

func (p *PostgresStore) GetLatestRule(ctx context.Context, channel string) (*RuleRelease, error) {
	if channel == "" {
		channel = "stable"
	}
	var r RuleRelease
	err := p.pool.QueryRow(ctx, `
		SELECT id, channel, version, sha256, size_bytes, download_url, notes, published_at
		FROM rule_releases WHERE channel=$1 ORDER BY published_at DESC LIMIT 1`, channel).
		Scan(&r.ID, &r.Channel, &r.Version, &r.SHA256, &r.SizeBytes, &r.DownloadURL, &r.Notes, &r.PublishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

func (p *PostgresStore) PublishRule(ctx context.Context, r RuleRelease) (RuleRelease, error) {
	if r.Channel == "" {
		r.Channel = "stable"
	}
	err := p.pool.QueryRow(ctx, `
		INSERT INTO rule_releases(id, channel, version, sha256, size_bytes, download_url, notes)
		VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING published_at`,
		r.ID, r.Channel, r.Version, r.SHA256, r.SizeBytes, r.DownloadURL, r.Notes,
	).Scan(&r.PublishedAt)
	if isUniqueViolation(err) {
		return RuleRelease{}, ErrConflict
	}
	return r, err
}
