import type { RecruitInput } from '../../shared/model'

export const blank: RecruitInput = {
  seeking: false,
  linked_card: false,
  role_plan: [],
  category: '',
  title: '',
  description: '',
  requirements: '',
  time_type: 'FIXED',
  weekday: 0,
  repeat_until: '',
  start_at: null,
  end_at: null,
  deadline: undefined,
  time_note: '',
  location_type: 'OFFLINE',
  location: '',
  capacity: 2,
  external_count: 0,
  visibility: 'SCHOOL',
  join_mode: 'APPLICATION',
  fee_type: 'FREE',
  fee_note: '',
  asset_ids: [],
  tags: [],
  extra: {},
  contact_mode: 'IN_APP',
  contacts: [],
}
export const seekingDefaults: Partial<RecruitInput> = {
  seeking: true,
  category: 'COMPETITION',
  time_type: 'FLEXIBLE',
  location_type: 'ONLINE',
  location: '协商确定',
  contact_mode: 'IN_APP',
  contacts: [],
}
export const timeTypes = {
  FIXED: '指定时间',
  WEEKLY: '每周重复',
  RECURRING: '周期活动',
  FLEXIBLE: '时间协商',
}
export const locations = { OFFLINE: '线下', ONLINE: '线上' }
export const joinModes = { APPLICATION: '申请审核', DIRECT: '直接加入' }
export const length = (value: string) => [...value.trim()].length
// datetime-local 的值始终按「北京时间」展示和录入；后端返回的 RFC3339
// 可能带 Z，也可能带 +08:00（服务器本地时区），因此按 Asia/Shanghai
// 格式化，而不是固定加 8 小时后按 UTC 截取。
const inputDateTime = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Asia/Shanghai',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})
export function toApiDate(value: string) {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2}(\.\d{1,3})?)?$/.test(value)) return null
  const date = new Date(value + '+08:00')
  if (!Number.isFinite(date.getTime())) return null
  const iso = date.toISOString()
  return toInputDate(iso) === value.slice(0, 16) ? iso : null
}
export const weekdayOf = (date: string) => new Date(date + 'T00:00:00Z').getUTCDay() || 7
export function weeklySchedule(form: RecruitInput) {
  const day = toInputDate(form.start_at).slice(0, 10)
  const finish = toInputDate(form.end_at)
  const until = form.repeat_until || ''
  const slots: { start_at: string; end_at: string }[] = []
  if (!day || !form.start_at) return { slots, error: '请填写首次日期和开始时刻' }
  if (weekdayOf(day) !== form.weekday) return { slots, error: '首次日期与所选星期不一致' }
  if (!form.end_at || !finish.startsWith(day) || Date.parse(form.end_at) <= Date.parse(form.start_at))
    return { slots, error: '结束时刻须在当天且晚于开始时刻' }
  if (!until || until < day) return { slots, error: '请选择重复截止日期，不能早于首次日期' }
  const week = 7 * 86400000
  const count = Math.floor((Date.parse(until) - Date.parse(day)) / week) + 1
  if (!Number.isFinite(count) || count > 26) return { slots, error: '每周一次，最多可安排 26 场' }
  for (let i = 0; i < count; i++)
    slots.push({
      start_at: new Date(Date.parse(form.start_at) + week * i).toISOString(),
      end_at: new Date(Date.parse(form.end_at) + week * i).toISOString(),
    })
  return { slots, error: '' }
}
export function toInputDate(value?: string | null) {
  if (!value || value.startsWith('0001-')) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  const parts = Object.fromEntries(inputDateTime.formatToParts(date).map((part) => [part.type, part.value]))
  return `${parts.year.padStart(4, '0')}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}`
}
export const list = (value: string) =>
  value
    .split(/[、，,]/u)
    .map((entry) => entry.trim())
    .filter(Boolean)
