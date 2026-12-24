import type { NavigateFunction } from 'react-router'

export function navigateBack(navigate: NavigateFunction, fallback: string) {
  // React Router 的 idx 从本站入口计数，history.length 还包含站外记录和前进记录。
  const index = window.history.state?.idx
  if (Number.isInteger(index) && index > 0) void navigate(-1)
  else void navigate(fallback, { replace: true })
}

export function loginPath(path: string) {
  return '/login?return_to=' + encodeURIComponent(path)
}

export function safePath(path: string | null, fallback = '/') {
  if (!path || !path.startsWith('/') || path.startsWith('//') || path.includes(String.fromCharCode(92)))
    return fallback
  if (Array.from(path).some((character) => character.charCodeAt(0) < 32)) return fallback
  return path
}
