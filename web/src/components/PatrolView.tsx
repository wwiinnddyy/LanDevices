import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  ArrowLeft,
  Eye,
  Maximize2,
  Monitor,
  MousePointerClick,
  RefreshCw,
} from 'lucide-react'
import { api, buildPatrolWSURL } from '../api'
import type { Device, PatrolDeviceState, PatrolOnlineResp } from '../types'

interface Props {
  orgId: string
  devices: Device[]
  canControl: boolean
  onRefreshDevices: () => void
}

const CODE_TO_HID: Record<string, number> = {
  Enter: 0x28,
  Escape: 0x29,
  Backspace: 0x2a,
  Tab: 0x2b,
  Space: 0x2c,
  Minus: 0x2d,
  Equal: 0x2e,
  BracketLeft: 0x2f,
  BracketRight: 0x30,
  Backslash: 0x31,
  Semicolon: 0x33,
  Quote: 0x34,
  Backquote: 0x35,
  Comma: 0x36,
  Period: 0x37,
  Slash: 0x38,
  CapsLock: 0x39,
  Insert: 0x49,
  Home: 0x4a,
  PageUp: 0x4b,
  Delete: 0x4c,
  End: 0x4d,
  PageDown: 0x4e,
  ArrowRight: 0x4f,
  ArrowLeft: 0x50,
  ArrowDown: 0x51,
  ArrowUp: 0x52,
  ControlLeft: 0xe0,
  ShiftLeft: 0xe1,
  AltLeft: 0xe2,
  MetaLeft: 0xe3,
  ControlRight: 0xe4,
  ShiftRight: 0xe5,
  AltRight: 0xe6,
  MetaRight: 0xe7,
}

function keyCodeToHID(code: string): number {
  if (CODE_TO_HID[code]) return CODE_TO_HID[code]
  if (/^Key[A-Z]$/.test(code)) {
    return 0x04 + (code.charCodeAt(3) - 65)
  }
  if (/^Digit[1-9]$/.test(code)) {
    return 0x1e + (code.charCodeAt(5) - 49)
  }
  if (code === 'Digit0') return 0x27
  if (/^F([1-9]|1[0-2])$/.test(code)) {
    return 0x3a + (Number(code.slice(1)) - 1)
  }
  return 0
}

export function PatrolView({ orgId, devices, canControl, onRefreshDevices }: Props) {
  const [states, setStates] = useState<PatrolDeviceState[]>([])
  const [focusedId, setFocusedId] = useState<string | null>(null)
  const [onlyLive, setOnlyLive] = useState(false)

  const refreshOnline = useCallback(async () => {
    if (!orgId) return
    try {
      const res = await api<PatrolOnlineResp>(`/api/v1/orgs/${orgId}/patrol/online`)
      setStates(res.states ?? [])
    } catch {
      // Keep last known view silently
    }
  }, [orgId])

  useEffect(() => {
    void refreshOnline()
    const id = window.setInterval(() => {
      void refreshOnline()
    }, 5000)
    return () => window.clearInterval(id)
  }, [refreshOnline])

  const stateMap = useMemo(() => {
    const m = new Map<string, PatrolDeviceState>()
    for (const s of states) m.set(s.device_id, s)
    return m
  }, [states])

  const sortedDevices = useMemo(() => {
    const list = devices.filter((d) => !onlyLive || stateMap.has(d.id))
    return [...list].sort((a, b) => {
      const sa = stateMap.get(a.id)
      const sb = stateMap.get(b.id)
      const aLive = sa && sa.allow_patrol ? 1 : 0
      const bLive = sb && sb.allow_patrol ? 1 : 0
      if (aLive !== bLive) return bLive - aLive
      return Number(b.online) - Number(a.online)
    })
  }, [devices, stateMap, onlyLive])

  const liveCount = useMemo(
    () => states.filter((s) => s.online && s.allow_patrol).length,
    [states],
  )

  const focusedDevice = useMemo(
    () => (focusedId ? devices.find((d) => d.id === focusedId) ?? null : null),
    [devices, focusedId],
  )

  if (focusedDevice) {
    return (
      <FocusedPatrolPane
        orgId={orgId}
        device={focusedDevice}
        initialState={stateMap.get(focusedDevice.id)}
        canControl={canControl}
        onBack={() => setFocusedId(null)}
      />
    )
  }

  return (
    <div className="space-y-4">
      <div className="ld-card flex flex-wrap items-center justify-between gap-3 p-4">
        <div>
          <h2 className="text-sm font-semibold">远控巡视墙</h2>
          <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
            实时在线巡视 {liveCount} 台 · 共 {devices.length} 台已登记设备
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={() => setOnlyLive((v) => !v)}
            className={`rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
              onlyLive
                ? 'border-sky-500/40 bg-sky-500/12 text-sky-700 dark:text-sky-300'
                : 'border-slate-200 text-slate-600 hover:bg-slate-500/10 dark:border-white/10 dark:text-slate-300'
            }`}
          >
            仅看可巡视
          </button>
          <button
            onClick={() => {
              onRefreshDevices()
              void refreshOnline()
            }}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-500/10 dark:border-white/10 dark:text-slate-300"
          >
            <RefreshCw className="h-3.5 w-3.5" /> 刷新
          </button>
        </div>
      </div>

      {sortedDevices.length === 0 ? (
        <div className="ld-card flex flex-col items-center justify-center px-6 py-16 text-center">
          <div className="mb-4 flex h-12 w-12 items-center justify-center rounded-2xl bg-sky-500/12 text-sky-600 dark:text-sky-400">
            <Monitor className="h-6 w-6" />
          </div>
          <h3 className="text-sm font-semibold">暂无可巡视设备</h3>
          <p className="mt-2 max-w-md text-xs leading-relaxed text-slate-500 dark:text-slate-400">
            在客户端「设置 → 集控服务」中填写服务地址与接入令牌，并开启「允许远程巡视」后，设备画面将自动出现在此处。
          </p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {sortedDevices.map((dev) => (
            <PatrolTile
              key={dev.id}
              orgId={orgId}
              device={dev}
              state={stateMap.get(dev.id)}
              canControl={canControl}
              onOpen={() => setFocusedId(dev.id)}
            />
          ))}
        </div>
      )}
    </div>
  )
}

function PatrolTile({
  orgId,
  device,
  state,
  canControl,
  onOpen,
}: {
  orgId: string
  device: Device
  state?: PatrolDeviceState
  canControl: boolean
  onOpen: () => void
}) {
  const [imgUrl, setImgUrl] = useState('')
  const [connected, setConnected] = useState(false)
  const urlRef = useRef('')

  const active = Boolean(state?.online && state?.allow_patrol)

  useEffect(() => {
    if (!active) {
      setConnected(false)
      if (urlRef.current) {
        URL.revokeObjectURL(urlRef.current)
        urlRef.current = ''
        setImgUrl('')
      }
      return
    }
    const ws = new WebSocket(buildPatrolWSURL(orgId, device.id, 'wall'))
    ws.binaryType = 'blob'
    ws.onopen = () => setConnected(true)
    ws.onmessage = (ev) => {
      if (ev.data instanceof Blob) {
        const nextUrl = URL.createObjectURL(ev.data)
        if (urlRef.current) URL.revokeObjectURL(urlRef.current)
        urlRef.current = nextUrl
        setImgUrl(nextUrl)
      }
    }
    ws.onclose = () => setConnected(false)
    return () => {
      ws.close()
      if (urlRef.current) {
        URL.revokeObjectURL(urlRef.current)
        urlRef.current = ''
      }
    }
  }, [active, orgId, device.id])

  const controllable = Boolean(canControl && state?.allow_control)

  return (
    <button
      onClick={onOpen}
      disabled={!active}
      className={`ld-card group overflow-hidden text-left transition ${
        active
          ? 'cursor-pointer hover:border-sky-500/50 hover:shadow-md'
          : 'cursor-default opacity-75'
      }`}
    >
      <div className="relative aspect-video w-full bg-slate-900/90">
        {imgUrl ? (
          <img src={imgUrl} alt={device.name} className="h-full w-full object-cover" />
        ) : (
          <div className="flex h-full w-full flex-col items-center justify-center gap-2 text-slate-400">
            <Monitor className="h-7 w-7 opacity-60" />
            <span className="text-xs">
              {!state?.online
                ? '巡视通道未连接'
                : !state.allow_patrol
                  ? '设备已关闭远程巡视'
                  : connected
                    ? '等待画面中…'
                    : '正在连接画面…'}
            </span>
          </div>
        )}
        {active && (
          <span className="absolute left-2.5 top-2.5 inline-flex items-center gap-1.5 rounded-full bg-slate-950/65 px-2.5 py-0.5 text-[11px] font-medium text-white backdrop-blur-xs">
            <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
            巡视中
          </span>
        )}
        {active && (
          <span className="absolute right-2.5 top-2.5 inline-flex items-center gap-1 rounded-full bg-slate-950/65 px-2 py-0.5 text-[11px] text-slate-200 backdrop-blur-xs">
            {controllable ? (
              <>
                <MousePointerClick className="h-3 w-3 text-sky-300" /> 可操控
              </>
            ) : (
              <>
                <Eye className="h-3 w-3" /> 仅观看
              </>
            )}
          </span>
        )}
      </div>

      <div className="flex items-center justify-between gap-2 px-3.5 py-2.5">
        <div className="min-w-0">
          <div className="truncate text-sm font-medium">{device.name}</div>
          <div className="truncate text-[11px] text-slate-500 dark:text-slate-400">
            {device.local_ip || device.hostname}
          </div>
        </div>
        <div className="shrink-0 text-right text-[11px] text-slate-500 dark:text-slate-400">
          <div>CPU {(device.used_cpu_pct ?? 0).toFixed(0)}%</div>
          <div>内存 {(device.used_mem_pct ?? 0).toFixed(0)}%</div>
        </div>
      </div>
    </button>
  )
}

function FocusedPatrolPane({
  orgId,
  device,
  initialState,
  canControl,
  onBack,
}: {
  orgId: string
  device: Device
  initialState?: PatrolDeviceState
  canControl: boolean
  onBack: () => void
}) {
  const [imgUrl, setImgUrl] = useState('')
  const [statusText, setStatusText] = useState('正在连接画面…')
  const [remoteOnline, setRemoteOnline] = useState(Boolean(initialState?.online))
  const [remoteAllowsControl, setRemoteAllowsControl] = useState(
    Boolean(initialState?.allow_control ?? true),
  )
  const [controlOn, setControlOn] = useState(canControl)
  const [fps, setFps] = useState(0)

  const wsRef = useRef<WebSocket | null>(null)
  const urlRef = useRef('')
  const imgRef = useRef<HTMLImageElement | null>(null)
  const boxRef = useRef<HTMLDivElement | null>(null)
  const lastMoveRef = useRef(0)
  const frameCountRef = useRef(0)

  useEffect(() => {
    const timer = window.setInterval(() => {
      setFps(frameCountRef.current)
      frameCountRef.current = 0
    }, 1000)
    return () => window.clearInterval(timer)
  }, [])

  useEffect(() => {
    const ws = new WebSocket(buildPatrolWSURL(orgId, device.id, 'focus'))
    ws.binaryType = 'blob'
    wsRef.current = ws

    ws.onopen = () => setStatusText('已连接，等待画面')
    ws.onmessage = (ev) => {
      if (ev.data instanceof Blob) {
        const nextUrl = URL.createObjectURL(ev.data)
        if (urlRef.current) URL.revokeObjectURL(urlRef.current)
        urlRef.current = nextUrl
        setImgUrl(nextUrl)
        setRemoteOnline(true)
        setStatusText('实时画面')
        frameCountRef.current += 1
        return
      }
      if (typeof ev.data === 'string') {
        try {
          const msg = JSON.parse(ev.data)
          if (msg.type === 'status') {
            setRemoteOnline(Boolean(msg.online))
            setRemoteAllowsControl(Boolean(msg.allow_control))
            if (!msg.online) {
              setStatusText(msg.message || '设备已断开')
            } else if (!msg.allow_patrol) {
              setStatusText('设备端已关闭远程巡视')
            }
          }
        } catch {
          // ignore malformed status payload
        }
      }
    }
    ws.onclose = () => {
      setRemoteOnline(false)
      setStatusText('连接已断开')
    }
    return () => {
      ws.close()
      wsRef.current = null
      if (urlRef.current) {
        URL.revokeObjectURL(urlRef.current)
        urlRef.current = ''
      }
    }
  }, [orgId, device.id])

  const effectiveControl = canControl && controlOn && remoteAllowsControl && remoteOnline

  const sendInput = useCallback(
    (event: Record<string, unknown>) => {
      if (!effectiveControl) return
      const ws = wsRef.current
      if (!ws || ws.readyState !== WebSocket.OPEN) return
      ws.send(JSON.stringify({ type: 'input', event }))
    },
    [effectiveControl],
  )

  const normCoords = (e: React.MouseEvent<HTMLImageElement>) => {
    const el = imgRef.current
    if (!el) return null
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return null
    const x = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width))
    const y = Math.max(0, Math.min(1, (e.clientY - rect.top) / rect.height))
    return { x, y }
  }

  return (
    <div className="space-y-3">
      <div className="ld-card flex flex-wrap items-center justify-between gap-3 px-4 py-2.5">
        <div className="flex items-center gap-3">
          <button
            onClick={onBack}
            className="inline-flex items-center gap-1 rounded-xl border border-slate-200 px-2.5 py-1.5 text-xs font-medium hover:bg-slate-500/10 dark:border-white/10"
          >
            <ArrowLeft className="h-3.5 w-3.5" /> 返回巡视墙
          </button>
          <div>
            <div className="flex items-center gap-2 text-sm font-semibold">
              <span>{device.name}</span>
              <span
                className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium ${
                  remoteOnline
                    ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-300'
                    : 'bg-slate-500/15 text-slate-500 dark:text-slate-400'
                }`}
              >
                {statusText}
              </span>
            </div>
            <div className="text-[11px] text-slate-500 dark:text-slate-400">
              {device.local_ip || device.hostname} · {fps} FPS
            </div>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {canControl && remoteAllowsControl ? (
            <button
              onClick={() => setControlOn((v) => !v)}
              className={`inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 text-xs font-medium transition ${
                controlOn
                  ? 'bg-sky-600 text-white dark:bg-sky-400 dark:text-sky-950'
                  : 'border border-slate-200 text-slate-600 hover:bg-slate-500/10 dark:border-white/10 dark:text-slate-300'
              }`}
            >
              {controlOn ? (
                <>
                  <MousePointerClick className="h-3.5 w-3.5" /> 操控中
                </>
              ) : (
                <>
                  <Eye className="h-3.5 w-3.5" /> 仅观看
                </>
              )}
            </button>
          ) : (
            <span className="inline-flex items-center gap-1 rounded-xl bg-slate-500/10 px-3 py-1.5 text-xs text-slate-500 dark:text-slate-400">
              <Eye className="h-3.5 w-3.5" />
              {!canControl ? '当前账号仅可观看' : '对方已禁止远程操控'}
            </span>
          )}
          <button
            onClick={() => {
              if (boxRef.current?.requestFullscreen) {
                void boxRef.current.requestFullscreen()
              }
            }}
            className="inline-flex items-center gap-1 rounded-xl border border-slate-200 px-2.5 py-1.5 text-xs font-medium hover:bg-slate-500/10 dark:border-white/10"
            title="全屏查看"
          >
            <Maximize2 className="h-3.5 w-3.5" /> 全屏
          </button>
        </div>
      </div>

      <div
        ref={boxRef}
        tabIndex={0}
        onKeyDown={(e) => {
          if (!effectiveControl) return
          const code = keyCodeToHID(e.code)
          if (!code) return
          e.preventDefault()
          sendInput({ k: 'key_down', c: code })
        }}
        onKeyUp={(e) => {
          if (!effectiveControl) return
          const code = keyCodeToHID(e.code)
          if (!code) return
          e.preventDefault()
          sendInput({ k: 'key_up', c: code })
        }}
        className="ld-card flex min-h-[420px] items-center justify-center overflow-hidden bg-slate-950 p-1 outline-none focus:ring-2 focus:ring-sky-500/40"
      >
        {imgUrl ? (
          <img
            ref={imgRef}
            src={imgUrl}
            alt={device.name}
            draggable={false}
            onContextMenu={(e) => e.preventDefault()}
            onMouseMove={(e) => {
              const now = performance.now()
              if (now - lastMoveRef.current < 36) return
              lastMoveRef.current = now
              const pt = normCoords(e)
              if (pt) sendInput({ k: 'move', x: pt.x, y: pt.y })
            }}
            onMouseDown={(e) => {
              boxRef.current?.focus()
              const pt = normCoords(e)
              if (pt) sendInput({ k: 'down', x: pt.x, y: pt.y, b: e.button })
            }}
            onMouseUp={(e) => {
              const pt = normCoords(e)
              if (pt) sendInput({ k: 'up', x: pt.x, y: pt.y, b: e.button })
            }}
            onWheel={(e) => {
              if (!effectiveControl) return
              sendInput({ k: 'wheel', dx: -e.deltaX, dy: -e.deltaY })
            }}
            className={`max-h-[72vh] w-auto select-none object-contain ${
              effectiveControl ? 'cursor-crosshair' : 'cursor-default'
            }`}
          />
        ) : (
          <div className="flex flex-col items-center gap-2 py-20 text-slate-400">
            <Monitor className="h-9 w-9 opacity-60" />
            <span className="text-xs">{statusText}</span>
          </div>
        )}
      </div>
    </div>
  )
}
