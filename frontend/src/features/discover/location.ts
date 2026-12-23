import { useEffect, useState } from 'react'
import { query, student } from '../../shared/api'
import { type Entry } from '../../shared/model'

type Point = [longitude: number, latitude: number]
type CityBoundary = {
  name: string
  bounds: [west: number, south: number, east: number, north: number]
  polygons: Point[][][]
}

export function useLocatedCity(enabled: boolean) {
  const [city, setCity] = useState<Entry | null>()
  const [attempt, setAttempt] = useState(0)
  function retry() {
    setCity(undefined)
    setAttempt((value) => value + 1)
  }
  useEffect(() => {
    if (!enabled) return
    let active = true
    let permission: PermissionStatus | undefined
    function refresh() {
      if (permission && permission.state !== 'granted') {
        setCity(null)
        return
      }
      void locateCity().then((result) => {
        if (active && permission?.state !== 'denied') setCity(result ?? null)
      })
    }
    refresh()
    void navigator.permissions?.query({ name: 'geolocation' })
      .then((status) => {
        if (!active) return
        permission = status
        if (status.state === 'denied') setCity(null)
        status.addEventListener('change', refresh)
      })
      .catch(() => {}) // 无法监听权限变化时仍使用浏览器定位结果。
    return () => {
      active = false
      permission?.removeEventListener('change', refresh)
    }
  }, [enabled, attempt])
  return { city, retry }
}

let cityLookup: Promise<Entry | undefined> | undefined

function locateCity() {
  // 只合并并发请求，避免用户更改授权后仍使用上次的结果。
  cityLookup ??= resolveCity().catch(() => undefined).finally(() => {
    cityLookup = undefined
  })
  return cityLookup
}

async function resolveCity() {
  if (!window.isSecureContext || !navigator.geolocation) return
  const position = await new Promise<GeolocationPosition | undefined>((resolve) => {
    // 浏览器的定位超时不包含等待用户处理授权提示的时间。
    const timer = window.setTimeout(resolve, 8000)
    const done = (value?: GeolocationPosition) => {
      window.clearTimeout(timer)
      resolve(value)
    }
    navigator.geolocation.getCurrentPosition(done, () => done(), {
      enableHighAccuracy: false,
      timeout: 8000,
      maximumAge: 300000,
    })
  })
  if (!position) return
  const { longitude, latitude } = position.coords
  // Vite 的 SPA 回退会为缺少的边界文件返回 HTML。
  const response = await fetch(import.meta.env.BASE_URL + 'city-boundaries.json', {
    signal: AbortSignal.timeout(5000),
  })
  if (!response.ok || response.headers.get('content-type')?.includes('text/html')) return
  const cities: CityBoundary[] = await response.json()
  if (!Array.isArray(cities) || !cities.length) return
  const boundary = cities.find(({ bounds: [west, south, east, north], polygons }) =>
    longitude >= west && longitude <= east && latitude >= south && latitude <= north &&
    polygons.some(([outer, ...holes]) =>
      insideRing(longitude, latitude, outer) && !holes.some((hole) => insideRing(longitude, latitude, hole)),
    ),
  )
  if (!boundary) return

  const name = cityName(boundary.name)
  const limit = 50
  const signal = AbortSignal.timeout(5000)
  for (let offset = 0; ; offset += limit) {
    const entries = await student.getJson<Entry[]>(query('/cities', { limit, offset }), {
      anonymous: true,
      signal,
    })
    const match = entries.find((entry) => cityName(entry.name) === name)
    if (match || entries.length < limit) return match
  }
}

function cityName(name: string) {
  return name.trim().replace(/市$/, '')
}

function insideRing(longitude: number, latitude: number, ring: Point[]) {
  if (ring.length < 3) return false
  let inside = false
  let [previousX, previousY] = ring[ring.length - 1]
  for (const [x, y] of ring) {
    if ((y > latitude) !== (previousY > latitude) &&
      longitude < x + (previousX - x) * (latitude - y) / (previousY - y)) {
      inside = !inside
    }
    previousX = x
    previousY = y
  }
  return inside
}
