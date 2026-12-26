export interface Meta {
  brand: string
  auth_endpoint: string
  auth_app_id: string
  auth_audience: string
  dev_auth_mode: boolean
}

export interface Principal {
  user_id: string
  email: string
  display_name: string
}

export type Role = 'owner' | 'admin' | 'operator' | 'viewer'

export interface Organization {
  id: string
  slug: string
  name: string
  logto_org_id?: string
  plan: string
  max_devices: number
  role?: Role
  created_at: string
}

export interface Member {
  org_id: string
  user_id: string
  email: string
  display_name: string
  role: Role
  created_at: string
}

export interface EnrollmentToken {
  id: string
  org_id: string
  name: string
  max_uses: number
  used_count: number
  expires_at?: string
  created_by: string
  created_at: string
  revoked_at?: string
}

export interface Device {
  id: string
  org_id: string
  name: string
  hostname: string
  os: string
  arch: string
  platform_name: string
  cpu_count: number
  used_cpu_pct: number
  local_ip: string
  total_mem: number
  used_mem_pct: number
  total_disk: number
  used_disk_pct: number
  agent_version: string
  av_engine: string
  av_status: string
  freeze_mode: string
  remote_addr: string
  remote_fingerprint: string
  online: boolean
  last_seen_at: string
  created_at: string
}

export type TaskKind = 'health_check' | 'av_scan' | 'clean_junk' | 'freeze_mode' | 'remote_info'
export type TaskStatus = 'pending' | 'running' | 'succeeded' | 'failed' | 'cancelled'

export interface Task {
  id: string
  org_id: string
  device_id: string
  device_name?: string
  kind: TaskKind
  payload: Record<string, unknown>
  status: TaskStatus
  result?: Record<string, unknown>
  error?: string
  created_by: string
  created_at: string
  started_at?: string
  finished_at?: string
}

export interface AuditLog {
  id: string
  org_id: string
  actor_id: string
  actor_name: string
  action: string
  target_type: string
  target_id: string
  detail: Record<string, unknown>
  created_at: string
}

export interface RuleRelease {
  id: string
  channel: string
  version: string
  sha256: string
  size_bytes: number
  download_url: string
  notes: string
  published_at: string
}

export interface OrgOverview {
  total_devices: number
  online_devices: number
  pending_tasks: number
  running_tasks: number
  failed_tasks: number
  avg_cpu_pct: number
  avg_mem_pct: number
  avg_disk_pct: number
  by_os: Record<string, number>
  by_av_status: Record<string, number>
  latest_rule?: RuleRelease
  recent_audit: AuditLog[]
}

export interface PatrolDeviceState {
  device_id: string
  online: boolean
  allow_patrol: boolean
  allow_control: boolean
  viewers: number
}

export interface PatrolOnlineResp {
  device_ids: string[]
  states: PatrolDeviceState[]
}

