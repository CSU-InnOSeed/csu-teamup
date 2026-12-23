import { errorMessage } from './errorMessages'
import { prepareImage } from './prepareImage'

type Tokens = {
  access_token: string
  return_to?: string
  must_change_password?: boolean
}

export class ApiError extends Error {
  preview?: unknown
  status: number
  code: string
  retryAfter: number
  requestId?: string

  constructor(status: number, code: string, retryAfter = 0, requestId?: string, path = '', admin = false) {
    super(errorMessage(status, code, path.split('?')[0], admin, retryAfter))
    this.status = status
    this.code = code
    this.retryAfter = retryAfter
    this.requestId = requestId
  }
}

type Options = {
  method?: string
  body?: unknown
  signal?: AbortSignal
  key?: string
  anonymous?: boolean
  cache?: RequestCache
  keepalive?: boolean
}
export const apiOrigin = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '')

function createApi(namespace: string, storageKey: string) {
  // Remove credentials left by earlier releases without reading them.
  for (const storage of ['localStorage', 'sessionStorage'] as const) {
    try {
      window[storage].removeItem(storageKey)
    } catch {
      // Storage may be disabled.
    }
  }

  const pendingImages = new Map<string, Promise<Blob>>()
  let tokens: Tokens | null = null
  let refreshing: Promise<Tokens | null> | undefined
  const listeners = new Set<() => void>()
  const channel = typeof BroadcastChannel === 'function' ? new BroadcastChannel(storageKey) : null

  function update(value: Tokens | null) {
    pendingImages.clear()
    tokens = value
    listeners.forEach((listener) => listener())
  }

  function set(value: Tokens | null) {
    update(value)
    if (!value) channel?.postMessage('logout')
  }

  channel?.addEventListener('message', ({ data }) => {
    if (data === 'logout') update(null)
    const adminPage = /^\/admin(?:\/|$)/i.test(window.location.pathname)
    if (data === 'login' && adminPage === namespace.startsWith('/admin/')) window.location.reload()
  })

  async function readSession(response: Response): Promise<Tokens> {
    const { access_token, must_change_password, return_to } = await response.json()
    if (!access_token) throw new Error('登录响应缺少访问令牌')
    return { access_token, must_change_password, return_to }
  }

  async function send(path: string, options: Options, token?: string) {
    const headers = new Headers()
    const sessionRequest = path.startsWith('/auth/') ||
      ['/me/email-change', '/me/phone-change', '/me/deletion-request'].includes(path)
    if (sessionRequest) headers.set('X-Session-Mode', 'cookie')
    if (token) headers.set('Authorization', 'Bearer ' + token)
    if (options.key) headers.set('Idempotency-Key', options.key)
    const multipart = options.body instanceof FormData
    if (options.body !== undefined && !multipart) headers.set('Content-Type', 'application/json')
    try {
      return await fetch(apiOrigin + namespace + path, {
        method: options.method || 'GET',
        headers,
        cache: options.cache ?? 'no-store',
        credentials: sessionRequest ? 'include' : 'omit',
        signal: options.signal,
        keepalive: options.keepalive,
        body: multipart ? (options.body as FormData) : JSON.stringify(options.body),
      })
    } catch (error) {
      if (options.signal?.aborted) throw error
      const hint = navigator.onLine === false
        ? '设备当前处于离线状态，请连接网络后重试。'
        : options.method && options.method !== 'GET'
          ? '连接中断，无法确认本次操作是否成功。请先查看最新状态，避免重复提交。'
          : '暂时无法连接服务器，请检查网络连接后重试。'
      throw new Error(hint, { cause: error })
    }
  }

  async function fail(response: Response, path: string): Promise<never> {
    const result = await response.json().catch(() => ({}))
    const error = new ApiError(
      response.status,
      typeof result?.code === 'string' ? result.code : '',
      Number(response.headers.get('Retry-After')) || 0,
      typeof result?.request_id === 'string' ? result.request_id : response.headers.get('X-Request-ID') || undefined,
      path,
      namespace.startsWith('/admin/'),
    )
    error.preview = result?.preview
    throw error
  }

  function refresh(previous: Tokens | null) {
    if (tokens !== previous) return Promise.resolve(tokens)
    if (!refreshing) {
      const renew = async () => {
        if (tokens !== previous) return tokens
        const result = await send('/auth/refresh', { method: 'POST', body: {} })
        if (result.status === 401 || result.status === 403) {
          if (previous && tokens === previous) set(null)
          return null
        }
        if (!result.ok) return fail(result, '/auth/refresh')
        const renewed = await readSession(result)
        if (tokens === previous) update(renewed)
        return tokens
      }
      // The server rotates the cookie on every refresh, including across tabs.
      const task = navigator.locks ? navigator.locks.request(storageKey, renew) : renew()
      refreshing = task.finally(() => {
        refreshing = undefined
      })
    }
    return refreshing
  }

  async function response(path: string, options: Options = {}) {
    const previous = options.anonymous ? null : tokens
    let result = await send(path, options, previous?.access_token)
    if (previous && result.status === 401) {
      const renewed = await refresh(previous)
      options.signal?.throwIfAborted()
      if (renewed) result = await send(path, options, renewed.access_token)
    }
    if (!result.ok) return fail(result, path)
    return result
  }

  return {
    set,
    get: () => tokens,
    async restore() {
      if (!tokens) await refresh(null)
      return null
    },
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
    async getJson<T>(path: string, options?: Options): Promise<T> {
      const result = await response(path, options)
      return result.status === 204 ? (undefined as T) : result.json()
    },
    blob(path: string) {
      // Only coalesce concurrent reads. The server controls storage and revalidation.
      const pending = pendingImages.get(path)
      if (pending) return pending
      const request = response(path, { cache: 'default' })
        .then((result) => result.blob())
        .finally(() => {
          if (pendingImages.get(path) === request) pendingImages.delete(path)
        })
      pendingImages.set(path, request)
      return request
    },
    async login(path: string, body: unknown) {
      const next = await readSession(await response(path, { method: 'POST', body, anonymous: true }))
      set(next)
      channel?.postMessage('login')
      return next
    },
    async logoutOthers() {
      const next = await readSession(await response('/auth/logout-others', { method: 'POST' }))
      set(next)
      channel?.postMessage('login')
    },
  }
}

export const student = createApi('/api/v1', 'teamup.student')
export const admin = createApi('/admin/api/v1', 'teamup.admin')
export type Api = typeof student

export function query(path: string, params: Record<string, string | number | undefined>) {
  const search = new URLSearchParams()
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== '') search.set(key, String(value))
  })
  return search.size ? path + '?' + search : path
}

export function newKey() {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 0x0f) | 0x40
  bytes[8] = (bytes[8] & 0x3f) | 0x80
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('')
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-')
}

export function event(type: string, reference_id = '0', channel?: string, elapsed_seconds?: number) {
  void student
    .getJson('/events/batch', {
      method: 'POST',
      // A link can leave this document before the observation reaches the server.
      // Keep only this small event alive, never uploads or business commands.
      keepalive: true,
      body: { events: [{ id: newKey(), type, reference_id, channel, elapsed_seconds }] },
    })
    .catch(() => {})
}

export async function upload(file: File, purpose: string, signal?: AbortSignal) {
  const prepared = await prepareImage(file, purpose, signal)
  signal?.throwIfAborted()
  const body = new FormData()
  body.append('file', prepared)
  const { id } = await student.getJson<{ id: string }>(query('/assets', { purpose }), { method: 'POST', body, signal })
  return { id, prepared }
}
