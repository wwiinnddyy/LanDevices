CREATE TABLE IF NOT EXISTS organizations (
    id           TEXT PRIMARY KEY,
    slug         TEXT NOT NULL UNIQUE,
    name         TEXT NOT NULL,
    logto_org_id TEXT NOT NULL DEFAULT '',
    plan         TEXT NOT NULL DEFAULT 'standard',
    max_devices  INTEGER NOT NULL DEFAULT 100,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS org_members (
    org_id       TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id      TEXT NOT NULL,
    email        TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL DEFAULT '',
    role         TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'operator', 'viewer')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (org_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_org_members_user ON org_members(user_id);

CREATE TABLE IF NOT EXISTS enrollment_tokens (
    id          TEXT PRIMARY KEY,
    org_id      TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    token_hash  TEXT NOT NULL UNIQUE,
    max_uses    INTEGER NOT NULL DEFAULT 0, -- 0 means unlimited until revoked/expired
    used_count  INTEGER NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ,
    created_by  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_enroll_tokens_org ON enrollment_tokens(org_id);

CREATE TABLE IF NOT EXISTS devices (
    id                 TEXT PRIMARY KEY,
    org_id             TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    hostname           TEXT NOT NULL DEFAULT '',
    os                 TEXT NOT NULL DEFAULT '',
    arch               TEXT NOT NULL DEFAULT '',
    platform_name      TEXT NOT NULL DEFAULT '',
    cpu_count          INTEGER NOT NULL DEFAULT 0,
    local_ip           TEXT NOT NULL DEFAULT '',
    total_mem          BIGINT NOT NULL DEFAULT 0,
    used_mem_pct       DOUBLE PRECISION NOT NULL DEFAULT 0,
    total_disk         BIGINT NOT NULL DEFAULT 0,
    used_disk_pct      DOUBLE PRECISION NOT NULL DEFAULT 0,
    agent_version      TEXT NOT NULL DEFAULT '',
    av_engine          TEXT NOT NULL DEFAULT '',
    av_status          TEXT NOT NULL DEFAULT 'unknown',
    freeze_mode        TEXT NOT NULL DEFAULT 'thawed',
    remote_addr        TEXT NOT NULL DEFAULT '',
    remote_fingerprint TEXT NOT NULL DEFAULT '',
    secret_hash        TEXT NOT NULL UNIQUE,
    last_seen_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_devices_org ON devices(org_id);
CREATE INDEX IF NOT EXISTS idx_devices_org_seen ON devices(org_id, last_seen_at DESC);

CREATE TABLE IF NOT EXISTS tasks (
    id          TEXT PRIMARY KEY,
    org_id      TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    device_id   TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('health_check', 'av_scan', 'clean_junk', 'freeze_mode', 'remote_info')),
    payload     JSONB NOT NULL DEFAULT '{}'::jsonb,
    status      TEXT NOT NULL CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')) DEFAULT 'pending',
    result      JSONB,
    error       TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at  TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_tasks_org_created ON tasks(org_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tasks_device_pending ON tasks(device_id, status, created_at ASC);

CREATE TABLE IF NOT EXISTS audit_logs (
    id          TEXT PRIMARY KEY,
    org_id      TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    actor_id    TEXT NOT NULL,
    actor_name  TEXT NOT NULL DEFAULT '',
    action      TEXT NOT NULL,
    target_type TEXT NOT NULL DEFAULT '',
    target_id   TEXT NOT NULL DEFAULT '',
    detail      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_org_created ON audit_logs(org_id, created_at DESC);

CREATE TABLE IF NOT EXISTS rule_releases (
    id           TEXT PRIMARY KEY,
    channel      TEXT NOT NULL DEFAULT 'stable',
    version      TEXT NOT NULL UNIQUE,
    sha256       TEXT NOT NULL,
    size_bytes   BIGINT NOT NULL DEFAULT 0,
    download_url TEXT NOT NULL,
    notes        TEXT NOT NULL DEFAULT '',
    published_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
