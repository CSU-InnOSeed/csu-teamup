import { feeNames } from '../../shared/model'
import { isDate, timeOptions } from '../following/filters'

export const filterKeys = [
  'time',
  'start_after',
  'location_type',
  'join_mode',
  'include_full',
  'evening',
  'fee_type',
  'hide_conflicts',
  'sort',
] as const

export type FilterKey = (typeof filterKeys)[number]
export type Selection = Record<FilterKey, string>
export function readSelection(params: URLSearchParams): Selection {
  return Object.fromEntries(filterKeys.map((key) => [key, params.get(key) || ''])) as Selection
}
export const resetSelection = readSelection(new URLSearchParams())
export const sorts = { '': '智能排序', start: '最近开始' }
export const times = { '': '不限时间', ...timeOptions, date: '指定日期' }
export const groups = [
  ['活动时间', 'time', times],
  ['活动地点', 'location_type', { '': '不限', ONLINE: '线上', OFFLINE: '线下' }],
  ['活动费用', 'fee_type', { '': '不限', ...feeNames }],
  ['加入方式', 'join_mode', { '': '不限', APPLICATION: '申请审核', DIRECT: '直接加入' }],
  ['排序', 'sort', sorts],
] as const
export function selectTime(time: string): Record<string, string> {
  return { time, ...(!isDate(time) && { start_after: '' }), ...(time === 'undated' && { evening: '' }) }
}
