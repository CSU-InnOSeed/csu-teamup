import { useState } from 'react'
import { rolePlanNames } from './roles'
import { RoleChoice } from './RoleChoices'
import {
  dateLabel,
  feeNames,
  slotLabel,
  type Arrangement,
  type AdmissionReview,
  type TeamSummary,
} from '../../shared/model'

function place(item: { location: string; location_type: string }) {
  const type = item.location_type === 'ONLINE' ? '线上' : '线下'
  return type + ' · ' + (item.location && item.location !== type ? item.location : '地点待定')
}

function fee(item: Arrangement) {
  return [feeNames[item.fee_type] || '费用待定', item.fee_note].filter(Boolean).join(' · ')
}

function schedule(item: Arrangement) {
  if (item.sessions.length) return item.sessions.map((slot) => slotLabel(slot, true)).join('、')
  return '时间待定' + (item.time_note ? ' · ' + item.time_note : '')
}

function changes(before: Arrangement, after: Arrangement) {
  const rows = [
    ['岗位分工', rolePlanNames(before.role_plan), rolePlanNames(after.role_plan)],
    ['费用', fee(before), fee(after)],
    ['参与要求', before.requirements || '未填写额外要求', after.requirements || '未填写额外要求'],
  ]
  if (before.sessions.length || after.sessions.length) {
    for (const old of before.sessions) {
      const next = after.sessions.find((o) => o.id === old.id)
      const oldTime = slotLabel(old, true)
      if (!next) rows.push(['场次', oldTime + ' · ' + place(old), '不在最新安排中'])
      else {
        rows.push(['时间', oldTime, slotLabel(next, true)])
        rows.push([dateLabel(old.start_at) + ' 地点', place(old), place(next)])
      }
    }
    for (const slot of after.sessions) {
      if (!before.sessions.some((o) => o.id === slot.id))
        rows.push(['新增场次', '无', slotLabel(slot, true) + ' · ' + place(slot)])
    }
  }
  if (!before.sessions.length || !after.sessions.length) {
    rows.push(['活动安排', schedule(before), schedule(after)])
    rows.push(['地点', place(before), place(after)])
  }
  return rows.filter(([, a, b]) => a !== b)
}

export function AdmissionChanges({ terms }: { terms: AdmissionReview }) {
  const rows = terms.previous && changes(terms.previous, terms)
  if (!rows) return null
  return (
    <div className="banner stack">
      {rows.length ? (
        rows.map(([field, before, after], i) => (
          <div key={i}>
            <strong>{field}</strong>
            <p className="article">原先 {before}</p>
            <p className="article">现在 {after}</p>
          </div>
        ))
      ) : (
        <p>最近调整了{terms.latest_change}，当前条件已恢复，请再次确认。</p>
      )}
    </div>
  )
}

export function AdmissionConflicts({ terms }: { terms: AdmissionReview }) {
  const rows = terms.conflicts
  if (!rows?.length) return null
  return (
    <div className="banner stack">
      <strong>
        有 {rows.length} 场时间冲突 · 首次 {dateLabel(rows[0].start_at, true)}
      </strong>
      <p>已有「{rows[0].title}」等安排。以下日程仅你可见。</p>
      <details>
        <summary>查看冲突详情</summary>
        {rows.map((row, i) => (
          <p key={i}>
            本次 {slotLabel(row, true)}
            <br />
            {row.title} · {slotLabel({ start_at: row.other_start, end_at: row.other_end }, true)}
          </p>
        ))}
      </details>
    </div>
  )
}

export function ApplicationReview({
  terms,
  busy,
  paused,
  confirm,
  team,
  roleID,
}: {
  terms: AdmissionReview
  busy: boolean
  paused: boolean
  team: TeamSummary
  roleID?: string
  confirm: (conflict: boolean, roleID?: string) => void
}) {
  const [accepted, setAccepted] = useState(false)
  const [selected, setSelected] = useState(
    team.role_availability?.some((r) => r.id === roleID) ? roleID || '' : '',
  )
  return (
    <>
      <strong>
        {terms.previous && fee(terms.previous) !== fee(terms) ? '费用' : terms.latest_change || '招募条件'}
        有变化，等你确认
      </strong>
      <AdmissionChanges terms={terms} />
      <AdmissionConflicts terms={terms} />
      {team.role_availability && (
        <RoleChoice team={team} label="确认意向角色" selected={selected} update={setSelected} />
      )}
      {!!terms.conflicts?.length && (
        <label className="inline">
          <input type="checkbox" checked={accepted} onChange={(e) => setAccepted(e.target.checked)} />
          已了解冲突，仍要继续
        </label>
      )}
      {paused && <p>招募已暂停，恢复后可继续申请。</p>}
      <button
        className="button primary"
        disabled={
          busy ||
          paused ||
          !terms.review_token ||
          (!!terms.conflicts?.length && !accepted) ||
          (!!team.role_availability && !selected)
        }
        onClick={() => confirm(accepted, selected || undefined)}
      >
        确认并继续申请
      </button>
    </>
  )
}

export function InvitationTerms({
  terms,
  team,
  offer = false,
}: {
  terms: AdmissionReview
  team: TeamSummary
  offer?: boolean
}) {
  const next = terms.sessions[0]
  return (
    <div className="stack">
      <p className="article">
        <strong>活动安排 </strong>
        {next ? slotLabel(next, true) : schedule(terms)}
        {terms.time_type === 'WEEKLY' && (
          <>
            {' '}
            · 余 {terms.sessions.length} 场 / 共 {terms.total} 场
          </>
        )}
      </p>
      <p className="article">
        <strong>地点 </strong>
        {place(next || terms)}
      </p>
      {terms.time_type === 'WEEKLY' && (
        <details>
          <summary>查看每场安排</summary>
          {terms.sessions.map((slot) => (
            <p className="article" key={slot.id}>
              {slotLabel(slot, true)} · {place(slot)}
            </p>
          ))}
        </details>
      )}
      {terms.unknown_place && <small>地点待定，请和队长确认。</small>}
      <p className="article">
        <strong>费用 </strong>
        {fee(terms)}
      </p>
      <p className="article">
        <strong>参与要求 </strong>
        {terms.requirements || '未填写额外要求'}
      </p>
      <p>
        当前可加入 {team.remaining_count} 人 · {offer ? '本次提议不留位' : '普通邀请不留位'}
      </p>
    </div>
  )
}
