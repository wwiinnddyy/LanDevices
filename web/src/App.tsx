import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Activity,
  Check,
  Copy,
  KeyRound,
  Laptop,
  ListChecks,
  LogOut,
  Monitor,
  Moon,
  Plus,
  RefreshCw,
  Search,
  Send,
  ShieldCheck,
  Sun,
  Trash2,
  Users,
  X,
} from 'lucide-react'
import {
  api,
  clearAuth,
  getDevUser,
  getStoredToken,
  handlePKCECallback,
  setDevUser,
  startPKCELogin,
} from './api'
import { Backdrop } from './components/Backdrop'
import { BrandMark } from './components/BrandMark'
import { PatrolView } from './components/PatrolView'
import type {
  AuditLog,
  Device,
  EnrollmentToken,
  Member,
  Meta,
  OrgOverview,
  Organization,
  Principal,
  Role,
  RuleRelease,
  Task,
  TaskKind,
} from './types'

type NavKey = 'overview' | 'devices' | 'patrol' | 'tasks' | 'members' | 'rules'

const TASK_LABELS: Record<TaskKind, string> = {
  health_check: '安全体检',
  av_scan: '病毒查杀',
  clean_junk: '垃圾清理',
  freeze_mode: '冰点还原设置',
  remote_info: '远控状态采集',
}

const TASK_STATUS_LABELS: Record<string, string> = {
  pending: '等待中',
  running: '执行中',
  succeeded: '已完成',
  failed: '失败',
  cancelled: '已取消',
}

const AUDIT_LABELS: Record<string, string> = {
  'org.create': '创建了组织',
  'member.upsert': '添加了成员',
  'member.role': '调整了成员权限',
  'member.remove': '移除了成员',
  'token.create': '生成了接入令牌',
  'token.revoke': '吊销了接入令牌',
  'device.enroll': '设备已接入',
  'device.remove': '移除了设备',
  'task.dispatch': '下发了远程指令',
  'task.cancel': '取消了远程指令',
  'task.succeeded': '完成了远程指令',
  'task.failed': '远程指令执行失败',
  'rule.publish': '发布了新规则库',
}

const ROLE_LABELS: Record<Role, string> = {
  owner: '拥有者',
  admin: '管理员',
  operator: '运维员',
  viewer: '只读',
}

const STATUS_BADGE: Record<string, string> = {
  pending: 'bg-amber-500/15 text-amber-600 dark:text-amber-300',
  running: 'bg-sky-500/15 text-sky-600 dark:text-sky-300',
  succeeded: 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-300',
  failed: 'bg-rose-500/15 text-rose-600 dark:text-rose-300',
  cancelled: 'bg-slate-500/15 text-slate-500 dark:text-slate-400',
}

export default function App() {
  const [dark, setDark] = useState(() =>
    window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false,
  )
  const [meta, setMeta] = useState<Meta | null>(null)
  const [user, setUser] = useState<Principal | null>(null)
  const [orgs, setOrgs] = useState<Organization[]>([])
  const [orgId, setOrgId] = useState('')
  const [nav, setNav] = useState<NavKey>('overview')
  const [loading, setLoading] = useState(true)
  const [toast, setToast] = useState<string>('')
  const [copiedKey, setCopiedKey] = useState('')

  // Data state
  const [overview, setOverview] = useState<OrgOverview | null>(null)
  const [devices, setDevices] = useState<Device[]>([])
  const [tasks, setTasks] = useState<Task[]>([])
  const [members, setMembers] = useState<Member[]>([])
  const [tokens, setTokens] = useState<EnrollmentToken[]>([])
  const [audits, setAudits] = useState<AuditLog[]>([])
  const [latestRule, setLatestRule] = useState<RuleRelease | null>(null)

  // Filters & selection
  const [query, setQuery] = useState('')
  const [osFilter, setOsFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [selectedDevIds, setSelectedDevIds] = useState<string[]>([])
  const [detailDev, setDetailDev] = useState<Device | null>(null)

  // Forms / modals
  const [devEmail, setDevEmail] = useState('admin@lincube.top')
  const [devName, setDevName] = useState('管理员')
  const [newOrgOpen, setNewOrgOpen] = useState(false)
  const [newOrgName, setNewOrgName] = useState('')
  const [newOrgSlug, setNewOrgSlug] = useState('')
  const [tokenModal, setTokenModal] = useState(false)
  const [tokenName, setTokenName] = useState('')
  const [tokenMaxUses, setTokenMaxUses] = useState('0')
  const [createdToken, setCreatedToken] = useState('')
  const [memberModal, setMemberModal] = useState(false)
  const [memUserId, setMemUserId] = useState('')
  const [memEmail, setMemEmail] = useState('')
  const [memName, setMemName] = useState('')
  const [memRole, setMemRole] = useState<Role>('operator')
  const [taskKind, setTaskKind] = useState<TaskKind>('av_scan')
  const [ruleVersion, setRuleVersion] = useState('')
  const [ruleSha, setRuleSha] = useState('')
  const [ruleUrl, setRuleUrl] = useState('')
  const [ruleNotes, setRuleNotes] = useState('')

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark)
  }, [dark])

  const notify = useCallback((msg: string) => {
    setToast(msg)
    window.setTimeout(() => setToast((cur) => (cur === msg ? '' : cur)), 3200)
  }, [])

  const copyText = useCallback(
    (key: string, val: string) => {
      navigator.clipboard?.writeText(val)
      setCopiedKey(key)
      notify('已复制到剪贴板')
      window.setTimeout(() => setCopiedKey((c) => (c === key ? '' : c)), 1600)
    },
    [notify],
  )

  const currentOrg = useMemo(() => orgs.find((o) => o.id === orgId) ?? null, [orgs, orgId])
  const canManage = currentOrg?.role === 'owner' || currentOrg?.role === 'admin'
  const canOperate = canManage || currentOrg?.role === 'operator'

  const loadSession = useCallback(async (m: Meta) => {
    if (!getStoredToken() && !getDevUser()) {
      setUser(null)
      setLoading(false)
      return
    }
    try {
      const me = await api<{ user: Principal; orgs: Organization[] }>('/api/v1/me')
      setUser(me.user)
      setOrgs(me.orgs)
      setOrgId((prev) => (prev && me.orgs.some((o) => o.id === prev) ? prev : me.orgs[0]?.id ?? ''))
    } catch {
      clearAuth()
      setUser(null)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    ;(async () => {
      try {
        const m = await api<Meta>('/api/v1/meta')
        setMeta(m)
        await handlePKCECallback(m)
        await loadSession(m)
      } catch (e) {
        notify((e as Error).message)
        setLoading(false)
      }
    })()
  }, [loadSession, notify])

  const refreshOrgData = useCallback(async () => {
    if (!orgId || !user) return
    try {
      const qs = new URLSearchParams()
      if (query.trim()) qs.set('q', query.trim())
      if (osFilter) qs.set('os', osFilter)
      if (statusFilter) qs.set('status', statusFilter)
      const [ov, devs, tks, mems, toks, aud, rule] = await Promise.all([
        api<OrgOverview>(`/api/v1/orgs/${orgId}/overview`),
        api<Device[]>(`/api/v1/orgs/${orgId}/devices?${qs.toString()}`),
        api<Task[]>(`/api/v1/orgs/${orgId}/tasks?limit=100`),
        api<Member[]>(`/api/v1/orgs/${orgId}/members`),
        canManage ? api<EnrollmentToken[]>(`/api/v1/orgs/${orgId}/tokens`) : Promise.resolve([]),
        canOperate ? api<AuditLog[]>(`/api/v1/orgs/${orgId}/audit?limit=80`) : Promise.resolve([]),
        api<{ release: RuleRelease | null }>('/api/v1/rules/latest'),
      ])
      setOverview(ov)
      setDevices(devs)
      setTasks(tks)
      setMembers(mems)
      setTokens(toks)
      setAudits(aud)
      setLatestRule(rule.release)
    } catch (e) {
      notify((e as Error).message)
    }
  }, [orgId, user, query, osFilter, statusFilter, canManage, canOperate, notify])

  useEffect(() => {
    void refreshOrgData()
  }, [refreshOrgData])

  const handleDevLogin = async (e: React.FormEvent) => {
    e.preventDefault()
    const id = `dev_${devEmail.replace(/[^a-z0-9]/gi, '_').toLowerCase()}`
    setDevUser(`${id}:${devEmail}:${devName}`)
    if (meta) await loadSession(meta)
  }

  const handleLogout = () => {
    clearAuth()
    setUser(null)
    setOrgs([])
    setOrgId('')
  }

  const handleCreateOrg = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const org = await api<Organization>('/api/v1/orgs', {
        method: 'POST',
        body: JSON.stringify({ name: newOrgName, slug: newOrgSlug }),
      })
      setOrgs((prev) => [...prev, org])
      setOrgId(org.id)
      setNewOrgOpen(false)
      setNewOrgName('')
      setNewOrgSlug('')
      notify(`已创建组织：${org.name}`)
    } catch (err) {
      notify((err as Error).message)
    }
  }

  const handleCreateToken = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!orgId) return
    try {
      const res = await api<{ token: EnrollmentToken; plaintext_token: string }>(
        `/api/v1/orgs/${orgId}/tokens`,
        {
          method: 'POST',
          body: JSON.stringify({ name: tokenName, max_uses: Number(tokenMaxUses) || 0 }),
        },
      )
      setCreatedToken(res.plaintext_token)
      setTokenName('')
      await refreshOrgData()
    } catch (err) {
      notify((err as Error).message)
    }
  }

  const handleDispatch = async (kind: TaskKind, ids: string[]) => {
    if (!orgId || ids.length === 0) {
      notify('请先勾选至少一台设备')
      return
    }
    try {
      await api(`/api/v1/orgs/${orgId}/tasks`, {
        method: 'POST',
        body: JSON.stringify({ device_ids: ids, kind, payload: {} }),
      })
      notify(`已向 ${ids.length} 台设备下发「${TASK_LABELS[kind]}」`)
      setSelectedDevIds([])
      await refreshOrgData()
    } catch (err) {
      notify((err as Error).message)
    }
  }

  const handleUpsertMember = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!orgId) return
    try {
      await api(`/api/v1/orgs/${orgId}/members`, {
        method: 'POST',
        body: JSON.stringify({
          user_id: memUserId,
          email: memEmail,
          display_name: memName,
          role: memRole,
        }),
      })
      setMemberModal(false)
      setMemUserId('')
      setMemEmail('')
      setMemName('')
      notify('成员已更新')
      await refreshOrgData()
    } catch (err) {
      notify((err as Error).message)
    }
  }

  const handlePublishRule = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!orgId) return
    try {
      await api(`/api/v1/orgs/${orgId}/rules`, {
        method: 'POST',
        body: JSON.stringify({
          channel: 'stable',
          version: ruleVersion,
          sha256: ruleSha,
          download_url: ruleUrl,
          notes: ruleNotes,
        }),
      })
      setRuleVersion('')
      setRuleSha('')
      setRuleUrl('')
      setRuleNotes('')
      notify('已发布规则库版本')
      await refreshOrgData()
    } catch (err) {
      notify((err as Error).message)
    }
  }

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <Backdrop />
        <p className="text-sm text-slate-500 dark:text-slate-400">正在加载阑山设备集控…</p>
      </div>
    )
  }

  if (!user) {
    return (
      <div className="flex min-h-screen items-center justify-center p-6">
        <Backdrop />
        <div className="ld-card w-full max-w-md p-8 shadow-xl shadow-slate-900/5 dark:shadow-black/40">
          <div className="mb-6 flex items-center gap-3">
            <BrandMark size={34} />
            <div>
              <h1 className="text-lg font-semibold tracking-tight">阑山设备集控</h1>
              <p className="text-xs text-slate-500 dark:text-slate-400">多租户终端管理与协同控制台</p>
            </div>
          </div>

          {meta?.auth_app_id ? (
            <button
              onClick={() => startPKCELogin(meta).catch((e) => notify((e as Error).message))}
              className="w-full rounded-xl bg-sky-600 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-sky-700 dark:bg-sky-400 dark:text-sky-950 dark:hover:bg-sky-300"
            >
              使用灵方账号登录
            </button>
          ) : (
            <div className="mb-4 rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-xs leading-relaxed text-amber-700 dark:text-amber-300">
              灵方账号登录尚未启用，请联系管理员完成接入配置。
            </div>
          )}

          {meta?.dev_auth_mode && (
            <form onSubmit={handleDevLogin} className="mt-5 space-y-3 border-t border-slate-200/80 pt-5 dark:border-white/10">
              <p className="text-xs font-medium text-slate-500 dark:text-slate-400">本地体验登录</p>
              <input
                value={devEmail}
                onChange={(e) => setDevEmail(e.target.value)}
                placeholder="邮箱"
                className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm outline-none focus:border-sky-500 dark:border-white/10 dark:bg-slate-900/60"
              />
              <input
                value={devName}
                onChange={(e) => setDevName(e.target.value)}
                placeholder="显示名称"
                className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm outline-none focus:border-sky-500 dark:border-white/10 dark:bg-slate-900/60"
              />
              <button
                type="submit"
                className="w-full rounded-xl border border-sky-500/40 bg-sky-500/10 px-4 py-2 text-sm font-medium text-sky-700 transition hover:bg-sky-500/20 dark:text-sky-300"
              >
                进入控制台
              </button>
            </form>
          )}
        </div>
        {toast && <Toast msg={toast} />}
      </div>
    )
  }

  return (
    <div className="min-h-screen">
      <Backdrop />

      {/* Top floating bar */}
      <header className="sticky top-0 z-20 px-5 pt-3">
        <div className="ld-pill mx-auto flex max-w-7xl items-center justify-between gap-4 rounded-2xl px-4 py-2.5 shadow-sm">
          <div className="flex items-center gap-3">
            <BrandMark size={26} />
            <span className="text-sm font-semibold">阑山设备集控</span>
            <select
              value={orgId}
              onChange={(e) => setOrgId(e.target.value)}
              className="rounded-lg border border-slate-200 bg-white/80 px-2.5 py-1 text-xs font-medium outline-none focus:border-sky-500 dark:border-white/10 dark:bg-slate-900/70"
            >
              {orgs.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.name} ({ROLE_LABELS[o.role ?? 'viewer']})
                </option>
              ))}
            </select>
            <button
              onClick={() => setNewOrgOpen(true)}
              className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs text-sky-600 hover:bg-sky-500/10 dark:text-sky-400"
            >
              <Plus className="h-3.5 w-3.5" /> 新建组织
            </button>
          </div>

          <div className="flex items-center gap-2">
            <button
              onClick={refreshOrgData}
              className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-500/10 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white"
              title="刷新数据"
            >
              <RefreshCw className="h-4 w-4" />
            </button>
            <button
              onClick={() => setDark((d) => !d)}
              className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-500/10 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white"
              title="切换主题"
            >
              {dark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </button>
            <span className="hidden text-xs text-slate-500 sm:inline dark:text-slate-400">
              {user.display_name}
            </span>
            <button
              onClick={handleLogout}
              className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs text-slate-500 hover:bg-rose-500/10 hover:text-rose-600 dark:text-slate-400 dark:hover:text-rose-400"
            >
              <LogOut className="h-3.5 w-3.5" /> 退出
            </button>
          </div>
        </div>
      </header>

      <div className="mx-auto grid max-w-7xl grid-cols-1 gap-5 px-5 py-5 md:grid-cols-[210px_1fr]">
        {/* Left Navigation */}
        <aside className="ld-card h-fit p-2.5">
          <nav className="flex flex-row gap-1 overflow-x-auto md:flex-col">
            {(
              [
                ['overview', '总览', Activity],
                ['devices', '设备资产', Laptop],
                ['patrol', '远控巡视', Monitor],
                ['tasks', '指令队列', ListChecks],
                ['members', '组织与权限', Users],
                ['rules', '规则与审计', ShieldCheck],
              ] as const
            ).map(([id, label, Icon]) => {
              const active = nav === id
              return (
                <button
                  key={id}
                  onClick={() => setNav(id)}
                  className={`flex items-center gap-2.5 rounded-xl px-3 py-2 text-sm transition whitespace-nowrap ${
                    active
                      ? 'bg-sky-500/15 font-medium text-sky-700 dark:text-sky-300'
                      : 'text-slate-600 hover:bg-slate-500/10 dark:text-slate-300'
                  }`}
                >
                  <Icon className="h-4 w-4 shrink-0" />
                  {label}
                </button>
              )
            })}
          </nav>
        </aside>

        {/* Main Workspace */}
        <main className="min-w-0 space-y-5">
          {!currentOrg ? (
            <div className="ld-card p-10 text-center">
              <h2 className="text-lg font-semibold">欢迎使用阑山设备集控</h2>
              <p className="mt-2 text-sm text-slate-500 dark:text-slate-400">
                当前尚未加入任何组织，创建一个组织即可生成接入令牌并纳管终端设备。
              </p>
              <button
                onClick={() => setNewOrgOpen(true)}
                className="mt-5 inline-flex items-center gap-1.5 rounded-xl bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-700 dark:bg-sky-400 dark:text-sky-950"
              >
                <Plus className="h-4 w-4" /> 创建首个组织
              </button>
            </div>
          ) : nav === 'overview' ? (
            <div className="space-y-5">
              <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
                <Kpi label="纳管设备" value={String(overview?.total_devices ?? 0)} sub={`配额上限 ${currentOrg.max_devices}`} />
                <Kpi label="在线设备" value={String(overview?.online_devices ?? 0)} sub="90 秒内有心跳上报" accent />
                <Kpi label="待处理 / 执行中" value={`${overview?.pending_tasks ?? 0} / ${overview?.running_tasks ?? 0}`} sub={`失败 ${overview?.failed_tasks ?? 0} 项`} />
                <Kpi label="平均内存 / 磁盘" value={`${(overview?.avg_mem_pct ?? 0).toFixed(0)}% / ${(overview?.avg_disk_pct ?? 0).toFixed(0)}%`} sub={latestRule ? `最新规则 ${latestRule.version}` : '暂未发布规则库'} />
              </div>

              <div className="ld-card p-5">
                <div className="mb-3 flex items-center justify-between">
                  <h3 className="text-sm font-semibold">最近审计动态</h3>
                  <button onClick={() => setNav('rules')} className="text-xs text-sky-600 hover:underline dark:text-sky-400">
                    查看全部
                  </button>
                </div>
                {(overview?.recent_audit?.length ?? 0) === 0 ? (
                  <p className="text-sm text-slate-500 dark:text-slate-400">暂无操作记录</p>
                ) : (
                  <div className="divide-y divide-slate-200/70 dark:divide-white/8">
                    {overview!.recent_audit.map((a) => (
                      <div key={a.id} className="flex items-center justify-between py-2.5 text-sm">
                        <div>
                          <span className="font-medium">{a.actor_name || a.actor_id}</span>
                          <span className="mx-2 text-slate-400">·</span>
                          <span className="text-slate-600 dark:text-slate-300">{AUDIT_LABELS[a.action] ?? a.action}</span>
                        </div>
                        <span className="text-xs text-slate-400">{new Date(a.created_at).toLocaleString()}</span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          ) : nav === 'devices' ? (
            <div className="space-y-4">
              <div className="ld-card flex flex-wrap items-center gap-3 p-4">
                <div className="relative flex-1 min-w-[200px]">
                  <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-slate-400" />
                  <input
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="搜索设备名、主机名或 IP…"
                    className="w-full rounded-xl border border-slate-200 bg-white/80 py-1.5 pl-9 pr-3 text-sm outline-none focus:border-sky-500 dark:border-white/10 dark:bg-slate-900/60"
                  />
                </div>
                <select
                  value={osFilter}
                  onChange={(e) => setOsFilter(e.target.value)}
                  className="rounded-xl border border-slate-200 bg-white/80 px-3 py-1.5 text-sm outline-none dark:border-white/10 dark:bg-slate-900/60"
                >
                  <option value="">全部系统</option>
                  <option value="windows">Windows</option>
                  <option value="linux">Linux</option>
                  <option value="darwin">macOS</option>
                </select>
                <select
                  value={statusFilter}
                  onChange={(e) => setStatusFilter(e.target.value)}
                  className="rounded-xl border border-slate-200 bg-white/80 px-3 py-1.5 text-sm outline-none dark:border-white/10 dark:bg-slate-900/60"
                >
                  <option value="">全部状态</option>
                  <option value="online">在线</option>
                  <option value="offline">离线</option>
                </select>
                {canOperate && selectedDevIds.length > 0 && (
                  <div className="flex items-center gap-2">
                    <select
                      value={taskKind}
                      onChange={(e) => setTaskKind(e.target.value as TaskKind)}
                      className="rounded-xl border border-sky-500/40 bg-sky-500/10 px-2.5 py-1.5 text-xs font-medium text-sky-700 dark:text-sky-300"
                    >
                      {Object.entries(TASK_LABELS).map(([k, v]) => (
                        <option key={k} value={k}>{v}</option>
                      ))}
                    </select>
                    <button
                      onClick={() => handleDispatch(taskKind, selectedDevIds)}
                      className="inline-flex items-center gap-1 rounded-xl bg-sky-600 px-3 py-1.5 text-xs font-medium text-white dark:bg-sky-400 dark:text-sky-950"
                    >
                      <Send className="h-3.5 w-3.5" /> 下发 ({selectedDevIds.length})
                    </button>
                  </div>
                )}
              </div>

              <div className="ld-card overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead className="border-b border-slate-200/80 text-xs text-slate-500 dark:border-white/10 dark:text-slate-400">
                    <tr>
                      <th className="p-3.5 w-10"></th>
                      <th className="p-3.5">设备</th>
                      <th className="p-3.5">状态</th>
                      <th className="p-3.5">平台 / IP</th>
                      <th className="p-3.5">内存 / 磁盘</th>
                      <th className="p-3.5">远控直连地址</th>
                      <th className="p-3.5 text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200/60 dark:divide-white/8">
                    {devices.length === 0 ? (
                      <tr>
                        <td colSpan={7} className="p-8 text-center text-slate-500 dark:text-slate-400">
                          暂无设备。可在「组织与权限」中创建接入令牌后让客户端注册。
                        </td>
                      </tr>
                    ) : (
                      devices.map((d) => {
                        const checked = selectedDevIds.includes(d.id)
                        return (
                          <tr key={d.id} className="hover:bg-sky-500/5">
                            <td className="p-3.5">
                              <input
                                type="checkbox"
                                checked={checked}
                                onChange={() =>
                                  setSelectedDevIds((prev) =>
                                    checked ? prev.filter((id) => id !== d.id) : [...prev, d.id],
                                  )
                                }
                              />
                            </td>
                            <td className="p-3.5">
                              <button onClick={() => setDetailDev(d)} className="font-medium text-sky-700 hover:underline dark:text-sky-300">
                                {d.name}
                              </button>
                              <div className="text-xs text-slate-400">{d.hostname}</div>
                            </td>
                            <td className="p-3.5">
                              <span className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium ${d.online ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-300' : 'bg-slate-500/15 text-slate-500 dark:text-slate-400'}`}>
                                <span className={`h-1.5 w-1.5 rounded-full ${d.online ? 'bg-emerald-500' : 'bg-slate-400'}`} />
                                {d.online ? '在线' : '离线'}
                              </span>
                            </td>
                            <td className="p-3.5 text-xs text-slate-600 dark:text-slate-300">
                              <div>{d.os}/{d.arch}</div>
                              <div className="text-slate-400">{d.local_ip || '-'}</div>
                            </td>
                            <td className="p-3.5 text-xs">
                              {d.used_mem_pct.toFixed(0)}% / {d.used_disk_pct.toFixed(0)}%
                            </td>
                            <td className="p-3.5 text-xs font-mono text-slate-600 dark:text-slate-300">
                              {d.remote_addr || '未开启'}
                            </td>
                            <td className="p-3.5 text-right">
                              {canManage && (
                                <button
                                  onClick={async () => {
                                    await api(`/api/v1/orgs/${orgId}/devices/${d.id}`, { method: 'DELETE' })
                                    notify('已移除设备')
                                    await refreshOrgData()
                                  }}
                                  className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-500/10 hover:text-rose-600"
                                >
                                  <Trash2 className="h-4 w-4" />
                                </button>
                              )}
                            </td>
                          </tr>
                        )
                      })
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          ) : nav === 'patrol' ? (
            <PatrolView
              orgId={orgId}
              devices={devices}
              canControl={canOperate}
              onRefreshDevices={() => void refreshOrgData()}
            />
          ) : nav === 'tasks' ? (
            <div className="ld-card overflow-x-auto">
              <div className="flex items-center justify-between border-b border-slate-200/80 p-4 dark:border-white/10">
                <h3 className="text-sm font-semibold">远程指令队列</h3>
                <span className="text-xs text-slate-500 dark:text-slate-400">共 {tasks.length} 条记录</span>
              </div>
              <table className="w-full text-left text-sm">
                <thead className="border-b border-slate-200/80 text-xs text-slate-500 dark:border-white/10 dark:text-slate-400">
                  <tr>
                    <th className="p-3.5">设备</th>
                    <th className="p-3.5">指令类型</th>
                    <th className="p-3.5">状态</th>
                    <th className="p-3.5">创建时间</th>
                    <th className="p-3.5 text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200/60 dark:divide-white/8">
                  {tasks.length === 0 ? (
                    <tr><td colSpan={5} className="p-8 text-center text-slate-500">暂无下发指令</td></tr>
                  ) : (
                    tasks.map((t) => (
                      <tr key={t.id}>
                        <td className="p-3.5 font-medium">{t.device_name || t.device_id}</td>
                        <td className="p-3.5">{TASK_LABELS[t.kind] ?? t.kind}</td>
                        <td className="p-3.5">
                          <span className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${STATUS_BADGE[t.status] ?? ''}`}>
                            {TASK_STATUS_LABELS[t.status] ?? t.status}
                          </span>
                        </td>
                        <td className="p-3.5 text-xs text-slate-400">{new Date(t.created_at).toLocaleString()}</td>
                        <td className="p-3.5 text-right">
                          {canOperate && (t.status === 'pending' || t.status === 'running') && (
                            <button
                              onClick={async () => {
                                await api(`/api/v1/orgs/${orgId}/tasks/${t.id}/cancel`, { method: 'POST' })
                                notify('已取消指令')
                                await refreshOrgData()
                              }}
                              className="text-xs text-rose-600 hover:underline dark:text-rose-400"
                            >
                              取消
                            </button>
                          )}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          ) : nav === 'members' ? (
            <div className="space-y-5">
              <div className="ld-card p-5">
                <div className="mb-3 flex items-center justify-between">
                  <h3 className="text-sm font-semibold">组织成员</h3>
                  {canManage && (
                    <button onClick={() => setMemberModal(true)} className="inline-flex items-center gap-1 rounded-xl bg-sky-600 px-3 py-1.5 text-xs font-medium text-white dark:bg-sky-400 dark:text-sky-950">
                      <Plus className="h-3.5 w-3.5" /> 添加成员
                    </button>
                  )}
                </div>
                <table className="w-full text-left text-sm">
                  <thead className="border-b border-slate-200/80 text-xs text-slate-500 dark:border-white/10">
                    <tr><th className="py-2">成员</th><th className="py-2">角色</th><th className="py-2 text-right">操作</th></tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200/60 dark:divide-white/8">
                    {members.map((m) => (
                      <tr key={m.user_id}>
                        <td className="py-3">
                          <div className="font-medium">{m.display_name || m.user_id}</div>
                          <div className="text-xs text-slate-400">{m.email || m.user_id}</div>
                        </td>
                        <td className="py-3">
                          <span className="rounded-full bg-sky-500/12 px-2.5 py-0.5 text-xs font-medium text-sky-700 dark:text-sky-300">
                            {ROLE_LABELS[m.role]}
                          </span>
                        </td>
                        <td className="py-3 text-right">
                          {canManage && m.user_id !== user.user_id && (
                            <button
                              onClick={async () => {
                                await api(`/api/v1/orgs/${orgId}/members/${m.user_id}`, { method: 'DELETE' })
                                notify('已移除成员')
                                await refreshOrgData()
                              }}
                              className="text-xs text-rose-600 hover:underline dark:text-rose-400"
                            >
                              移除
                            </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {canManage && (
                <div className="ld-card p-5">
                  <div className="mb-3 flex items-center justify-between">
                    <h3 className="flex items-center gap-2 text-sm font-semibold">
                      <KeyRound className="h-4 w-4 text-sky-500" /> 设备接入令牌
                    </h3>
                    <button onClick={() => { setCreatedToken(''); setTokenModal(true) }} className="inline-flex items-center gap-1 rounded-xl border border-sky-500/40 bg-sky-500/10 px-3 py-1.5 text-xs font-medium text-sky-700 dark:text-sky-300">
                      <Plus className="h-3.5 w-3.5" /> 生成令牌
                    </button>
                  </div>
                  {tokens.length === 0 ? (
                    <p className="text-sm text-slate-500 dark:text-slate-400">暂无接入令牌</p>
                  ) : (
                    <div className="divide-y divide-slate-200/60 dark:divide-white/8">
                      {tokens.map((t) => (
                        <div key={t.id} className="flex items-center justify-between py-2.5 text-sm">
                          <div>
                            <div className="font-medium">{t.name}</div>
                            <div className="text-xs text-slate-400">已使用 {t.used_count} / {t.max_uses === 0 ? '不限' : t.max_uses}</div>
                          </div>
                          {t.revoked_at ? (
                            <span className="text-xs text-slate-400">已吊销</span>
                          ) : (
                            <button
                              onClick={async () => {
                                await api(`/api/v1/orgs/${orgId}/tokens/${t.id}`, { method: 'DELETE' })
                                notify('令牌已吊销')
                                await refreshOrgData()
                              }}
                              className="text-xs text-rose-600 hover:underline dark:text-rose-400"
                            >
                              吊销
                            </button>
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </div>
          ) : (
            <div className="space-y-5">
              <div className="ld-card p-5">
                <h3 className="text-sm font-semibold">病毒特征库分发</h3>
                {latestRule ? (
                  <div className="mt-3 rounded-xl bg-slate-500/5 p-3.5 text-xs space-y-1">
                    <div className="font-medium text-sm">{latestRule.version} ({latestRule.channel})</div>
                    <div className="font-mono text-slate-500 break-all">校验值: {latestRule.sha256}</div>
                    <div className="text-slate-500">{latestRule.download_url}</div>
                  </div>
                ) : (
                  <p className="mt-2 text-sm text-slate-500 dark:text-slate-400">尚未发布线上规则库版本，客户端默认使用基础规则。</p>
                )}
                {canManage && (
                  <form onSubmit={handlePublishRule} className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <input value={ruleVersion} onChange={(e) => setRuleVersion(e.target.value)} placeholder="版本号（如 2026.12.26）" className="rounded-xl border border-slate-200 bg-white/80 px-3 py-1.5 text-sm dark:border-white/10 dark:bg-slate-900/60" />
                    <input value={ruleSha} onChange={(e) => setRuleSha(e.target.value)} placeholder="文件校验值" className="rounded-xl border border-slate-200 bg-white/80 px-3 py-1.5 text-sm dark:border-white/10 dark:bg-slate-900/60" />
                    <input value={ruleUrl} onChange={(e) => setRuleUrl(e.target.value)} placeholder="HTTPS 下载地址" className="sm:col-span-2 rounded-xl border border-slate-200 bg-white/80 px-3 py-1.5 text-sm dark:border-white/10 dark:bg-slate-900/60" />
                    <input value={ruleNotes} onChange={(e) => setRuleNotes(e.target.value)} placeholder="更新说明（可选）" className="sm:col-span-2 rounded-xl border border-slate-200 bg-white/80 px-3 py-1.5 text-sm dark:border-white/10 dark:bg-slate-900/60" />
                    <button type="submit" className="w-fit rounded-xl bg-sky-600 px-4 py-1.5 text-xs font-medium text-white dark:bg-sky-400 dark:text-sky-950">发布元数据</button>
                  </form>
                )}
              </div>

              <div className="ld-card p-5">
                <h3 className="mb-3 text-sm font-semibold">审计日志</h3>
                {audits.length === 0 ? (
                  <p className="text-sm text-slate-500 dark:text-slate-400">暂无审计日志</p>
                ) : (
                  <div className="divide-y divide-slate-200/60 dark:divide-white/8">
                    {audits.map((a) => (
                      <div key={a.id} className="flex items-center justify-between py-2.5 text-sm">
                        <div>
                          <span className="font-medium">{a.actor_name || a.actor_id}</span>
                          <span className="mx-2 text-slate-400">·</span>
                          <span>{AUDIT_LABELS[a.action] ?? a.action}</span>
                        </div>
                        <span className="text-xs text-slate-400">{new Date(a.created_at).toLocaleString()}</span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          )}
        </main>
      </div>

      {/* Device Detail Drawer */}
      {detailDev && (
        <div className="fixed inset-0 z-30 flex justify-end bg-slate-950/35 backdrop-blur-xs" onClick={() => setDetailDev(null)}>
          <div className="ld-card h-full w-full max-w-md rounded-none p-6 shadow-2xl overflow-y-auto" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <h3 className="text-base font-semibold">{detailDev.name}</h3>
              <button onClick={() => setDetailDev(null)} className="rounded-lg p-1 hover:bg-slate-500/10"><X className="h-4 w-4" /></button>
            </div>
            <div className="mt-4 space-y-3 text-sm">
              <Row label="主机名" value={detailDev.hostname || '-'} />
              <Row label="平台" value={detailDev.platform_name || `${detailDev.os}/${detailDev.arch}`} />
              <Row label="局域网 IP" value={detailDev.local_ip || '-'} />
              <Row label="杀毒引擎" value={`${detailDev.av_engine || '-'} (${detailDev.av_status})`} />
              <Row label="冰点模式" value={detailDev.freeze_mode || '-'} />
              <div className="rounded-xl border border-sky-500/30 bg-sky-500/8 p-3 space-y-2">
                <div className="text-xs font-medium text-sky-700 dark:text-sky-300">远程协助直连</div>
                <div className="flex items-center justify-between gap-2 font-mono text-xs">
                  <span className="truncate">{detailDev.remote_addr || '未开启'}</span>
                  {detailDev.remote_addr && (
                    <button onClick={() => copyText('addr', detailDev.remote_addr)} className="p-1 hover:text-sky-500">
                      {copiedKey === 'addr' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                    </button>
                  )}
                </div>
                {detailDev.remote_fingerprint && (
                  <div className="flex items-center justify-between gap-2 font-mono text-[11px] text-slate-500">
                    <span className="truncate">{detailDev.remote_fingerprint}</span>
                    <button onClick={() => copyText('fp', detailDev.remote_fingerprint)} className="p-1 hover:text-sky-500">
                      {copiedKey === 'fp' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                    </button>
                  </div>
                )}
              </div>
              {canOperate && (
                <div className="grid grid-cols-2 gap-2 pt-2">
                  {(['health_check', 'av_scan', 'clean_junk', 'remote_info'] as TaskKind[]).map((k) => (
                    <button
                      key={k}
                      onClick={() => handleDispatch(k, [detailDev.id])}
                      className="rounded-xl border border-slate-200 px-3 py-2 text-xs font-medium hover:border-sky-500 hover:text-sky-600 dark:border-white/10 dark:hover:text-sky-300"
                    >
                      {TASK_LABELS[k]}
                    </button>
                  ))}
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* New Org Modal */}
      {newOrgOpen && (
        <Modal title="新建组织" onClose={() => setNewOrgOpen(false)}>
          <form onSubmit={handleCreateOrg} className="space-y-3">
            <input required value={newOrgName} onChange={(e) => setNewOrgName(e.target.value)} placeholder="组织名称（如：示例学校）" className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm dark:border-white/10 dark:bg-slate-900/60" />
            <input required value={newOrgSlug} onChange={(e) => setNewOrgSlug(e.target.value)} placeholder="组织标识（如：demo-school）" className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm dark:border-white/10 dark:bg-slate-900/60" />
            <button type="submit" className="w-full rounded-xl bg-sky-600 py-2 text-sm font-medium text-white dark:bg-sky-400 dark:text-sky-950">创建组织</button>
          </form>
        </Modal>
      )}

      {/* Create Token Modal */}
      {tokenModal && (
        <Modal title="生成设备接入令牌" onClose={() => setTokenModal(false)}>
          {createdToken ? (
            <div className="space-y-3">
              <p className="text-xs text-amber-600 dark:text-amber-300">此令牌仅显示一次，请立即复制保存：</p>
              <div className="flex items-center gap-2 rounded-xl bg-slate-500/10 p-3 font-mono text-xs break-all">
                <span className="flex-1">{createdToken}</span>
                <button onClick={() => copyText('tok', createdToken)}><Copy className="h-4 w-4" /></button>
              </div>
            </div>
          ) : (
            <form onSubmit={handleCreateToken} className="space-y-3">
              <input required value={tokenName} onChange={(e) => setTokenName(e.target.value)} placeholder="备注名（如：机房 A301）" className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm dark:border-white/10 dark:bg-slate-900/60" />
              <input value={tokenMaxUses} onChange={(e) => setTokenMaxUses(e.target.value)} placeholder="最大使用次数（0 为不限）" className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm dark:border-white/10 dark:bg-slate-900/60" />
              <button type="submit" className="w-full rounded-xl bg-sky-600 py-2 text-sm font-medium text-white dark:bg-sky-400 dark:text-sky-950">立即生成</button>
            </form>
          )}
        </Modal>
      )}

      {/* Add Member Modal */}
      {memberModal && (
        <Modal title="添加 / 更新组织成员" onClose={() => setMemberModal(false)}>
          <form onSubmit={handleUpsertMember} className="space-y-3">
            <input required value={memUserId} onChange={(e) => setMemUserId(e.target.value)} placeholder="账号 ID" className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm dark:border-white/10 dark:bg-slate-900/60" />
            <input value={memEmail} onChange={(e) => setMemEmail(e.target.value)} placeholder="邮箱" className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm dark:border-white/10 dark:bg-slate-900/60" />
            <input value={memName} onChange={(e) => setMemName(e.target.value)} placeholder="显示名称" className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm dark:border-white/10 dark:bg-slate-900/60" />
            <select value={memRole} onChange={(e) => setMemRole(e.target.value as Role)} className="w-full rounded-xl border border-slate-200 bg-white/80 px-3 py-2 text-sm dark:border-white/10 dark:bg-slate-900/60">
              <option value="admin">管理员</option>
              <option value="operator">运维员</option>
              <option value="viewer">只读</option>
            </select>
            <button type="submit" className="w-full rounded-xl bg-sky-600 py-2 text-sm font-medium text-white dark:bg-sky-400 dark:text-sky-950">保存成员</button>
          </form>
        </Modal>
      )}

      {toast && <Toast msg={toast} />}
    </div>
  )
}

function Kpi({ label, value, sub, accent }: { label: string; value: string; sub: string; accent?: boolean }) {
  return (
    <div className="ld-card p-5">
      <div className="text-xs text-slate-500 dark:text-slate-400">{label}</div>
      <div className={`mt-1.5 text-2xl font-semibold tracking-tight ${accent ? 'text-sky-600 dark:text-sky-400' : ''}`}>
        {value}
      </div>
      <div className="mt-1 text-xs text-slate-400">{sub}</div>
    </div>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-4 border-b border-slate-200/60 pb-2 dark:border-white/8">
      <span className="text-xs text-slate-500 dark:text-slate-400">{label}</span>
      <span className="text-xs font-medium">{value}</span>
    </div>
  )
}

function Modal({ title, onClose, children }: { title: string; onClose: () => void; children: React.ReactNode }) {
  return (
    <div className="fixed inset-0 z-40 flex items-center justify-center bg-slate-950/35 p-4 backdrop-blur-xs" onClick={onClose}>
      <div className="ld-card w-full max-w-sm p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
        <div className="mb-4 flex items-center justify-between">
          <h3 className="text-sm font-semibold">{title}</h3>
          <button onClick={onClose} className="rounded-lg p-1 hover:bg-slate-500/10"><X className="h-4 w-4" /></button>
        </div>
        {children}
      </div>
    </div>
  )
}

function Toast({ msg }: { msg: string }) {
  return (
    <div className="ld-pill fixed bottom-6 left-1/2 z-50 -translate-x-1/2 rounded-full px-4 py-2 text-xs font-medium shadow-lg">
      {msg}
    </div>
  )
}
