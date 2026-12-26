import type { Meta } from './types'

const TOKEN_KEY = 'ld_access_token'
const DEV_USER_KEY = 'ld_dev_user'
const PKCE_VERIFIER_KEY = 'ld_pkce_verifier'
const PKCE_STATE_KEY = 'ld_pkce_state'

export function getStoredToken(): string {
  return sessionStorage.getItem(TOKEN_KEY) ?? ''
}

export function setStoredToken(tok: string) {
  if (tok) sessionStorage.setItem(TOKEN_KEY, tok)
  else sessionStorage.removeItem(TOKEN_KEY)
}

export function getDevUser(): string {
  return sessionStorage.getItem(DEV_USER_KEY) ?? ''
}

export function setDevUser(val: string) {
  if (val) sessionStorage.setItem(DEV_USER_KEY, val)
  else sessionStorage.removeItem(DEV_USER_KEY)
}

export function clearAuth() {
  sessionStorage.removeItem(TOKEN_KEY)
  sessionStorage.removeItem(DEV_USER_KEY)
}

export function buildPatrolWSURL(orgId: string, deviceId: string, mode: 'wall' | 'focus'): string {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const params = new URLSearchParams({ mode })
  const tok = getStoredToken()
  const devUser = getDevUser()
  if (tok) {
    params.set('access_token', tok)
  } else if (devUser) {
    params.set('dev_user', devUser)
  }
  return `${proto}//${window.location.host}/api/v1/orgs/${encodeURIComponent(orgId)}/devices/${encodeURIComponent(deviceId)}/patrol/ws?${params.toString()}`
}

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  if (init?.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  const tok = getStoredToken()
  const devUser = getDevUser()
  if (tok) {
    headers.set('Authorization', `Bearer ${tok}`)
  } else if (devUser) {
    headers.set('X-Dev-User', encodeURIComponent(devUser))
  }
  const res = await fetch(path, { ...init, headers })
  const text = await res.text()
  const data = text ? JSON.parse(text) : null
  if (!res.ok) {
    throw new Error(data?.error || `请求失败 (${res.status})`)
  }
  return data as T
}

function randomBase64URL(bytesLen: number): string {
  const bytes = new Uint8Array(bytesLen)
  crypto.getRandomValues(bytes)
  return btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

async function sha256Base64URL(input: string): Promise<string> {
  const buf = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(input))
  return btoa(String.fromCharCode(...new Uint8Array(buf))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

export async function startPKCELogin(meta: Meta) {
  if (!meta.auth_endpoint || !meta.auth_app_id) {
    throw new Error('认证服务尚未配置')
  }
  const verifier = randomBase64URL(32)
  const challenge = await sha256Base64URL(verifier)
  const state = randomBase64URL(16)
  sessionStorage.setItem(PKCE_VERIFIER_KEY, verifier)
  sessionStorage.setItem(PKCE_STATE_KEY, state)

  const params = new URLSearchParams({
    client_id: meta.auth_app_id,
    redirect_uri: `${window.location.origin}/callback`,
    response_type: 'code',
    scope: 'openid profile email offline_access',
    state,
    code_challenge: challenge,
    code_challenge_method: 'S256',
  })
  if (meta.auth_audience) {
    params.set('resource', meta.auth_audience)
  }
  window.location.href = `${meta.auth_endpoint}/oidc/auth?${params.toString()}`
}

export async function handlePKCECallback(meta: Meta): Promise<boolean> {
  if (window.location.pathname !== '/callback') return false
  const params = new URLSearchParams(window.location.search)
  const code = params.get('code')
  const state = params.get('state')
  const expectedState = sessionStorage.getItem(PKCE_STATE_KEY)
  const verifier = sessionStorage.getItem(PKCE_VERIFIER_KEY)
  sessionStorage.removeItem(PKCE_STATE_KEY)
  sessionStorage.removeItem(PKCE_VERIFIER_KEY)
  window.history.replaceState({}, '', '/')

  if (!code || !verifier || !state || state !== expectedState || !meta.auth_endpoint || !meta.auth_app_id) {
    return false
  }
  const body = new URLSearchParams({
    grant_type: 'authorization_code',
    client_id: meta.auth_app_id,
    code,
    redirect_uri: `${window.location.origin}/callback`,
    code_verifier: verifier,
  })
  const res = await fetch(`${meta.auth_endpoint}/oidc/token`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body,
  })
  if (!res.ok) return false
  const tok = await res.json()
  if (tok.access_token) {
    setStoredToken(tok.access_token)
    return true
  }
  return false
}
