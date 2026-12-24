import { Link, useNavigate } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { dateLabel, type Me, type TeamSummary } from '../../shared/model'
import { loginPath } from '../../shared/navigation'
import { Failure } from '../../shared/ui/Feedback'
import { Section } from '../../shared/ui/Layout'

export type Resume = { recruitment_id: string; team?: TeamSummary; expires_at: string }

export function ContinueAfterVerification({ id, me }: { id: string; me: Me }) {
  const go = useNavigate()
  const action = useAction()
  const pending = me.verification.status === 'PENDING'
  return (
    <>
      <button
        className="button primary"
        disabled={action.busy}
        onClick={() =>
          void action.run(async () => {
            await student.getJson('/me/resumes/' + id, { method: 'PUT' })
            go(query('/me/verification', { return_to: '/recruitments/' + id }))
          })
        }
      >
        {pending ? '审核中 · 保存并查看进度' : '认证后继续'}
      </button>
      <small>为这个账号保留入口 14 天，通过后仍需自行确认报名。</small>
      <Failure error={action.error} />
      {action.error && (
        <Link to="/me/verification" className="link-button">
          管理待继续招募
        </Link>
      )}
    </>
  )
}

export function UnavailableTeam({ id, me, guest }: { id: string; me?: Me; guest: boolean }) {
  return (
    <Section title="暂时无法查看招募" className="stack">
      {guest ? (
        <>
          <p>请先登录，登录后再检查当前账号的查看权限。</p>
          <Link to={loginPath('/recruitments/' + id)} className="button primary">
            登录后继续
          </Link>
        </>
      ) : me && !me.verification.verified ? (
        <ContinueAfterVerification id={id} me={me} />
      ) : (
        <p>请查看其他可参与的招募。</p>
      )}
      <Link to="/" className="button">
        去发现
      </Link>
    </Section>
  )
}

export function ResumeList({ verified, follow }: { verified: boolean; follow: boolean }) {
  const list = useResource<Resume[]>('/me/resumes')
  const action = useAction()
  if (!list.error && !list.data?.length) return null
  return (
    <Section title={'待继续招募 · ' + (list.data?.length ?? 0)} className="stack">
      <Failure error={list.error} retry={list.reload} />
      <Failure error={action.error} />
      <p>
        {verified && follow
          ? '认证已通过，请选择要继续的招募。'
          : '本账号最多保留 10 项，成功报名或到期后移除。'}
      </p>
      {list.data?.map((item, index) => (
        <div key={item.recruitment_id} className="stack">
          <strong>{item.team?.title || '组队邀请 ' + (index + 1)}</strong>
          <small>保留至 {dateLabel(item.expires_at, true)}</small>
          <div className="inline wrap">
            <Link className="button" to={'/recruitments/' + item.recruitment_id}>
              继续查看招募
            </Link>
            <button
              className="link-button danger"
              disabled={action.busy}
              onClick={() =>
                void action.run(async () => {
                  await student.getJson('/me/resumes/' + item.recruitment_id, { method: 'DELETE' })
                  list.reload()
                })
              }
            >
              移除
            </button>
          </div>
        </div>
      ))}
    </Section>
  )
}
