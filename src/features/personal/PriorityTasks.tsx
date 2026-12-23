import { Link } from 'react-router'
import { Section } from '../../shared/ui/Layout'
import { deadlineLabel, noticeName, noticeTarget, useInbox } from './inbox'

export function PriorityTasks() {
  const tasks = useInbox('/notifications?filter=pending&limit=1')
  const first = tasks.data?.[0]
  const responses = useInbox(
    first && first.type !== 'OCCURRENCE_RESPONSE' && (first.group_total || 0) > 1
      ? '/notifications?filter=responses&limit=1'
      : null,
  )
  const next = responses.data?.[0]
  if (tasks.error)
    return (
      <p className="banner">
        待办状态可能已变，
        <button className="link-button" onClick={tasks.reload}>
          重试
        </button>
      </p>
    )
  if (!first || tasks.remaining(first) <= 0) return null
  const remaining = (first.pending_total || 1) - (first.group_size || 1)
  return (
    <Section>
      <div className="spread">
        <h2>{first.pending_total} 件待处理</h2>
        <Link className="link-button accent" to="/messages?filter=pending">
          全部待处理
        </Link>
      </div>
      <Link className="stack" to={noticeTarget(first).path}>
        <strong>{noticeName(first)}</strong>
        {first.place_summary && <span>{first.place_summary}</span>}
        <span className="notice-deadline">{deadlineLabel(first, tasks.remaining(first))}</span>
        {remaining > 0 && <small>另有 {remaining} 件待处理</small>}
      </Link>
      {!responses.error && next && responses.remaining(next) > 0 && (
        <Link className="banner stack" to={noticeTarget(next).path}>
          <strong>近期需回应的场次</strong>
          <span>{next.place_summary || deadlineLabel(next, responses.remaining(next))}</span>
        </Link>
      )}
    </Section>
  )
}
