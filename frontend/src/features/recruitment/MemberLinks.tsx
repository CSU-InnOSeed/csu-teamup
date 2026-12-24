import { Link, useNavigate } from 'react-router'
import { student } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import type { Recruitment } from '../../shared/model'
import { Failure } from '../../shared/ui/Feedback'
import { startConversation } from '../chat/conversations'

// Accepted requests can outlive membership and the original captain.
export function MemberLinks({ id }: { id: string }) {
  const team = useResource<Recruitment>('/recruitments/' + id, student, 30000)
  const action = useAction()
  const navigate = useNavigate()
  const current = team.data
  const cap = current?.capabilities
  if (
    team.error ||
    !current ||
    current.contact_mode !== 'IN_APP' ||
    current.activity_status !== 'ACTIVE' ||
    !cap ||
    cap.can_manage ||
    (!cap.can_leave && cap.reason !== 'already_member')
  )
    return null
  const next = current.sessions?.[0]?.id
  return (
    <>
      <button
        className="button primary"
        disabled={action.busy}
        onClick={() =>
          void action.run(async () => {
            const thread = await startConversation(id)
            if (!thread.can_send) throw new Error('暂时无法私聊，可查看队伍日程和通知。')
            navigate('/messages/' + thread.id)
          })
        }
      >
        联系队长
      </button>
      <Link className="button" to={next ? '/me/calendar?focus=' + next : '/recruitments/' + id}>
        {next ? '查看下次安排' : '查看队伍'}
      </Link>
      <Failure error={action.error} />
    </>
  )
}
