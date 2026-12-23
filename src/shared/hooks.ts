import { useCallback, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'
import { ApiError, admin, newKey, student, type Api } from './api'
import { type Entry, type Me } from './model'

export function usePageTransition<T extends HTMLElement>(pathname: string) {
  const page = useRef<T>(null)
  const previousPath = useRef(pathname)

  useLayoutEffect(() => {
    if (previousPath.current === pathname) return
    previousPath.current = pathname

    const preference = window.matchMedia('(prefers-reduced-motion: reduce)')
    if (preference.matches) return

    const root = page.current
    // 固定在视口上的操作栏不能跟着位移，否则过渡期间会跳到页面底部；
    // 只让常规内容轻微上移，整页连同固定栏一起淡入。
    const content = Array.from(root?.children ?? []).filter(
      (child): child is HTMLElement =>
        child instanceof HTMLElement && !child.matches('.bottom-actions, .recruitment-page'),
    )
    const timing: KeyframeAnimationOptions = {
      duration: 220,
      easing: 'cubic-bezier(0.22, 0.61, 0.36, 1)',
    }
    const animations = [
      root?.animate([{ opacity: 0.7 }, { opacity: 1 }], timing),
      ...content.map((child) =>
        child.animate([{ transform: 'translateY(5px)' }, { transform: 'translateY(0)' }], timing),
      ),
    ].filter((animation): animation is Animation => Boolean(animation))

    if (!animations.length) return
    const stop = () => animations.forEach((animation) => animation.cancel())
    preference.addEventListener('change', stop)
    return () => {
      stop()
      preference.removeEventListener('change', stop)
    }
  }, [pathname])

  return page
}

export function useSession(api: Api = student) {
  return useSyncExternalStore(api.subscribe, api.get)
}

type Loader<T> = (api: Api, path: string, signal: AbortSignal) => Promise<T>

async function readEntries(api: Api, path: string, signal: AbortSignal) {
  const entries: Entry[] = []
  const limit = 50
  for (let offset = 0; ; offset += limit) {
    const params = new URLSearchParams({ limit: String(limit), offset: String(offset) })
    const page = await api.getJson<Entry[]>(path + (path.includes('?') ? '&' : '?') + params, { signal })
    entries.push(...page)
    if (page.length < limit) return entries
  }
}

export function useEntries(path: string | null, api = student) {
  return useResource(path, api, 0, readEntries)
}

export function useResource<T>(path: string | null, api: Api = student, poll = 0, loader?: Loader<T>) {
  const active = Boolean(useSession(api))
  const [epoch, setEpoch] = useState(0)
  const [state, setState] = useState<{
    key: string
    data?: T
    error?: Error
    requestedAt?: number
    receivedAt?: number
  }>()
  const key = path ? active + ':' + path : ''
  const reload = useCallback(() => setEpoch((value) => value + 1), [])
  useEffect(() => {
    if (!path) return
    let controller: AbortController | undefined
    const run = () => {
      controller?.abort()
      const request = new AbortController()
      controller = request
      const requestedAt = performance.now()
      const result = loader
        ? loader(api, path, request.signal)
        : api.getJson<T>(path, { signal: request.signal })
      void result
        .then((data) => {
          if (!request.signal.aborted) setState({ key, data, requestedAt, receivedAt: performance.now() })
        })
        .catch((error: Error) => {
          if (request.signal.aborted) return
          const denied = error instanceof ApiError && [401, 403, 404].includes(error.status)
          setState((previous) => ({
            key,
            data: !denied && previous?.key === key ? previous.data : undefined,
            requestedAt: previous?.requestedAt,
            receivedAt: previous?.receivedAt,
            error,
          }))
        })
    }
    const visible = () => {
      if (!document.hidden) run()
    }
    run()
    const timer = poll ? window.setInterval(visible, poll) : undefined
    if (poll) document.addEventListener('visibilitychange', visible)
    if (poll) window.addEventListener('focus', visible)
    return () => {
      controller?.abort()
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', visible)
      window.removeEventListener('focus', visible)
    }
  }, [api, path, key, epoch, poll, loader])

  const current = key && state?.key === key ? state : undefined
  return {
    data: current?.data,
    error: current?.error,
    requestedAt: current?.requestedAt,
    receivedAt: current?.receivedAt,
    loading: Boolean(path && !current),
    reload,
  }
}

export function useAction() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Error>()
  const lock = useRef(false)
  async function run(operation: () => Promise<void>) {
    if (lock.current) return
    lock.current = true
    setBusy(true)
    setError(undefined)
    try {
      await operation()
    } catch (failure) {
      setError(failure instanceof Error ? failure : new Error('请稍后重试'))
    } finally {
      lock.current = false
      setBusy(false)
    }
  }
  const clear = () => setError(undefined)
  return { run, busy, error, clear }
}

export function useCommand(api: Api = student) {
  const previous = useRef<{ signature: string; key: string } | null>(null)
  return async function command<T>(path: string, body: unknown = {}, method = 'POST') {
    const signature = JSON.stringify([path, method, body])
    if (previous.current?.signature !== signature) previous.current = { signature, key: newKey() }
    const key = previous.current.key
    const result = await api.getJson<T>(path, { method, body, key })
    if (previous.current?.key === key) previous.current = null
    return result
  }
}

export const useAdminSession = () => useSession(admin)

export function useCampusLabel(me?: Me) {
  const { school, campus } = useCampusNames(me?.verification.identity)
  return [school, campus].filter(Boolean).join(' · ')
}

export function useCampusNames(identity?: Me['verification']['identity']) {
  const schools = useEntries(identity ? '/schools' : null)
  const campuses = useResource<Entry[]>(identity ? '/schools/' + identity.school_id + '/campuses' : null)
  return {
    loading: schools.loading || campuses.loading,
    school: schools.data?.find((item) => item.id === identity?.school_id)?.name,
    campus: campuses.data?.find((item) => item.id === identity?.campus_id)?.name,
  }
}
