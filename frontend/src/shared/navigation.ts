export function loginPath(path: string) {
  return '/login?return_to=' + encodeURIComponent(path)
}

export function safePath(path: string | null, fallback = '/') {
  if (!path || !path.startsWith('/') || path.startsWith('//') || path.includes(String.fromCharCode(92)))
    return fallback
  if (Array.from(path).some((character) => character.charCodeAt(0) < 32)) return fallback
  return path
}
