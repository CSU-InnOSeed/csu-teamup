import { useState, type ReactNode } from 'react'
import { student } from '../../shared/api'
import { useResource } from '../../shared/hooks'
import { dateLabel, slotLabel, type Slot } from '../../shared/model'
import { Failure } from '../../shared/ui/Feedback'

type Conflict = Slot & { title: string; other_start: string; other_end: string }

export function Conflicts({
  team,
  children,
}: {
  team: string
  children?: (canProceed: boolean, confirmed: boolean) => ReactNode
}) {
  const matches = useResource<Conflict[]>(
    '/recruitments/' + team + '/conflicts',
    student,
    children ? 15000 : 0,
  )
  const [accepted, setAccepted] = useState('')
  const rows = matches.data || []
  const key = JSON.stringify(rows)
  const approved = rows.length > 0 && key === accepted
  const count = new Set(rows.map((m) => m.start_at)).size
  if (!children && !count) return null
  return (
    <>
      {children && <Failure error={matches.error} retry={matches.reload} />}
      {matches.loading && <small>正在检查我的日程…</small>}
      {count > 0 && (
        <div className="banner stack">
          <strong>
            有 {count} 场时间冲突 · 首次 {dateLabel(rows[0].start_at, true)}
          </strong>
          <p>已有「{rows[0].title}」等安排。以下日程仅你可见。</p>
          <details>
            <summary>查看冲突详情</summary>
            {rows.map((item, index) => (
              <p key={index}>
                本次 {slotLabel(item, true)}
                <br />
                {item.title} · {slotLabel({ start_at: item.other_start, end_at: item.other_end }, true)}
              </p>
            ))}
          </details>
          {children && (
            <label className="inline">
              <input
                type="checkbox"
                name="confirm_conflict"
                checked={approved}
                onChange={(e) => setAccepted(e.target.checked ? key : '')}
              />
              已了解冲突，仍要继续
            </label>
          )}
        </div>
      )}
      {children?.(!!matches.data && !matches.error && (!count || approved), approved)}
    </>
  )
}
