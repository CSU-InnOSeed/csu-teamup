import type { Slot } from '../../shared/model'
export type Team = {
  id: string
  title: string
  location: string
  location_type: string
  time_note?: string
  time_type: string
  owner: boolean
  version: number
  activity_status: string
}
export const responses = { GOING: '已确认', PENDING: '未确认', LEAVE: '已请假' }
export type ResponseKind = keyof typeof responses
export type Occurrence = Slot & {
  meeting_note?: string
  previous_location?: string
  reconfirm?: boolean
  id: string
  team: Team
  version: number
  status: string
  response: ResponseKind
  editable: boolean
}
export type Feed = { today: string; items: Occurrence[]; undated: Team[] }
export type Detail = Occurrence & {
  roster?: { user_id: string; nickname: string; response: ResponseKind; reconfirm?: boolean }[]
  external_count: number
}
export const place = (team: Team) =>
  team.location_type === 'ONLINE' && team.location !== '线上' ? '线上 · ' + team.location : team.location
