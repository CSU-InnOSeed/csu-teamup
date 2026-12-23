import { query } from '../../shared/api'

export type Filters = {
  fee_type?: string
  start_after?: string
  evening?: boolean
  hide_conflicts?: boolean
  sort?: string
  school_id?: string
  campus_id?: string
  city_id?: string
  category: string
  seeking?: boolean
  q: string
  time: string
  location_type: string
  join_mode: string
  include_full: boolean
}
export type Sub = Filters & {
  match_version?: number
  id: string
  paused: boolean
  version: number
  needs_update: boolean
  name: string
  existing?: boolean
}

export function readFilters(path: string): Filters {
  const p = new URLSearchParams(path.split('?')[1])
  return {
    school_id: p.get('school_id') || undefined,
    campus_id: p.get('campus_id') || undefined,
    city_id: p.get('city_id') || undefined,
    seeking: p.get('seeking') === 'true',
    category: p.get('category') || '',
    q: p.get('q') || '',
    start_after: p.get('start_after') || undefined,
    evening: p.get('evening') === 'true',
    hide_conflicts: p.get('hide_conflicts') === 'true',
    sort: p.get('sort') || '',
    fee_type: p.get('fee_type') || '',
    time: p.get('time') || '',
    join_mode: p.get('join_mode') || '',
    location_type: p.get('location_type') || '',
    include_full: p.get('include_full') === 'true',
  }
}
export function discoverPath(f: Filters) {
  return query('/', {
    scope: f.school_id ? 'school' : f.city_id ? 'city' : 'all',
    school_id: f.school_id,
    campus_id: f.campus_id,
    city_id: f.city_id,
    category: f.category,
    seeking: f.seeking ? 'true' : undefined,
    q: f.q,
    start_after: f.start_after || undefined,
    evening: f.evening ? 'true' : undefined,
    hide_conflicts: f.hide_conflicts ? 'true' : undefined,
    sort: f.sort,
    fee_type: f.fee_type,
    time: f.time,
    join_mode: f.join_mode,
    location_type: f.location_type,
    include_full: f.include_full ? 'true' : undefined,
  })
}
export function payload(f: Filters) {
  const { school_id, campus_id, city_id, category, q, time, location_type, join_mode, include_full } = f
  return {
    school_id,
    campus_id,
    city_id,
    category,
    seeking: !!f.seeking,
    q: q.trim(),
    fee_type: f.fee_type || '',
    start_after: f.start_after || undefined,
    evening: !!f.evening,
    time,
    location_type,
    join_mode,
    include_full,
  }
}

export const timeOptions: Record<string, string> = {
  today: '今天',
  tomorrow: '明天',
  week: '未来一周',
  weekend: '周末',
  recurring: '周期或待协商',
  undated: '时间待定',
}
export const isDate = (s: string) => /^\d{4}-\d{2}-\d{2}$/.test(s)
export const validStart = (day: string, clock: string, evening: boolean) =>
  !clock || (!evening && isDate(day) && Number.isFinite(Date.parse(day)) &&
    new Date(day).toISOString().slice(0, 10) === day && /^(?:[01]\d|2[0-3]):[0-5]\d$/.test(clock))
export const shanghaiDay = () => new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10)
