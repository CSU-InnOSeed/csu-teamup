import { useState } from 'react'
import { Link, useLocation, useNavigate, useParams } from 'react-router'
import { student } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import { dateLabel, type Recruitment, type TeamSummary, type AdmissionReview } from '../../shared/model'
import { InvitationTerms } from '../recruitment/AdmissionTerms'
import { RoleChoice, RoleSummary } from '../recruitment/RoleChoices'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Header, Section } from '../../shared/ui/Layout'
import { Modal } from '../../shared/ui/Modal'
import { CardPreview, type PublicCard } from './CardPreview'

type Choice = {
  team: TeamSummary
  terms?: AdmissionReview
  expires_at: string
  application_id?: string
  wait_id?: string
}
export default function CardDetail() {
  const { id } = useParams()
  const here = useLocation()
  const navigate = useNavigate()
  const source = new URLSearchParams(here.search).get('source_id')
  const post = useResource<Recruitment>(
    source ? '/recruitments/' + encodeURIComponent(source) : null,
    student,
    20000,
  )
  const seeker = post.data?.seeking && post.data.owner.id === id ? post.data : undefined
  const card = useResource<PublicCard>(
    !source || seeker?.linked_card ? '/team-cards/' + id : null,
    student,
    20000,
  )
  const person = source ? seeker?.owner : card.data
  const options = useResource<Choice[]>(
    person
      ? '/team-cards/' + id + '/options' + (source ? '?source_id=' + encodeURIComponent(source) : '')
      : null,
    student,
    20000,
  )
  const [role, setRole] = useState('')
  const [note, setNote] = useState('')
  const [team, setTeam] = useState('')
  const [modal, setModal] = useState('')
  const available = options.data?.filter((c) => !c.application_id && !c.wait_id)
  const selected = available?.find((c) => c.team.id === team) || (!team ? available?.[0] : undefined)
  const position = selected?.team.role_availability?.find((r) => r.id === role && r.remaining > 0)
  const action = useAction()
  const command = useCommand()
  return (
    <>
      <Header
        title={source ? '邀请加入' : '组队名片'}
        back={here.state?.from || '/?category=COMPETITION&seeking=true'}
        right={
          <Link to="/me/invitations?sent=1" className="link-button">
            发出的邀请
          </Link>
        }
      />
      <main className="page stack">
        {source ? (
          <Failure error={post.error} retry={post.reload} />
        ) : (
          <Failure error={card.error} retry={card.reload} />
        )}
        {(source ? post.loading : card.loading) && <Skeleton />}
        {person && (
          <>
            {seeker && (
              <Section title={seeker.title}>
                <p>
                  {person.nickname} · {seeker.extra.role}
                </p>
              </Section>
            )}
            {card.data && (
              <Section>
                <CardPreview card={card.data} />
              </Section>
            )}
            <Section title="邀请加入队伍" className="stack">
              <Failure error={options.error} retry={options.reload} />
              {options.loading && <Skeleton />}
              {options.data
                ?.filter((c) => c.wait_id)
                .map((c) => (
                  <Link
                    key={c.team.id}
                    className="link-button"
                    to={'/recruitments/' + c.team.id + '/waitlist'}
                  >
                    {c.team.title} · 已在候补，查看队列
                  </Link>
                ))}
              {options.data
                ?.filter((c) => c.application_id)
                .map((c) => (
                  <Link
                    key={c.team.id}
                    className="link-button"
                    to={'/recruitments/' + c.team.id + '/applications?focus=' + c.application_id}
                  >
                    {c.team.title} · 处理原申请
                  </Link>
                ))}
              {available?.length === 0 && (
                <>
                  <p className="muted">暂无可邀请的队伍。请确认招募范围、剩余名额和已发邀请。</p>
                  <Link className="button" to={source ? '/publish?category=COMPETITION' : '/publish'}>
                    发起招募
                  </Link>
                </>
              )}
              {!!available?.length && (
                <>
                  <Field label="选择我的招募">
                    <select
                      value={selected?.team.id || ''}
                      onChange={(e) => {
                        setTeam(e.target.value)
                        setRole('')
                      }}
                    >
                      {!selected && <option value="">请重新选择</option>}
                      {available.map((c) => (
                        <option key={c.team.id} value={c.team.id}>
                          {c.team.title} · 余 {c.team.remaining_count} 席
                        </option>
                      ))}
                    </select>
                  </Field>
                  {selected?.team.role_availability ? (
                    <>
                      <RoleSummary team={selected.team} />
                      <RoleChoice
                        team={selected.team}
                        label="邀请角色"
                        selected={role}
                        update={setRole}
                        availableOnly
                      />
                    </>
                  ) : (
                    <Field label="邀请角色" required>
                      <input value={role} maxLength={30} onChange={(e) => setRole(e.target.value)} />
                    </Field>
                  )}
                  <Field label="邀请留言">
                    <textarea value={note} maxLength={200} onChange={(e) => setNote(e.target.value)} />
                  </Field>
                  <button
                    className="button primary"
                    disabled={!selected || !role.trim() || (!!selected.team.role_availability && !position)}
                    onClick={() => {
                      action.clear()
                      setModal('invite')
                    }}
                  >
                    预览邀请
                  </button>
                </>
              )}
            </Section>
            <button
              className="link-button danger"
              onClick={() => {
                action.clear()
                setModal('block')
              }}
            >
              拉黑此人
            </button>
            {modal === 'block' && (
              <Modal title="拉黑此人" onClose={() => setModal('')}>
                <div className="stack">
                  <p>双方将无法查看彼此名片或再发邀请，未决邀请同时失效。</p>
                  <Failure error={action.error} />
                  <button
                    className="button danger"
                    disabled={action.busy}
                    onClick={() =>
                      void action.run(async () => {
                        await student.getJson('/me/blocked-users/' + id, { method: 'PUT' })
                        navigate('/?category=COMPETITION&seeking=true', { replace: true })
                      })
                    }
                  >
                    确认拉黑
                  </button>
                </div>
              </Modal>
            )}
            {modal === 'invite' && selected && (
              <Modal title="确认组队邀请" closeDisabled={action.busy} onClose={() => setModal('')}>
                <div className="stack">
                  <h3>{selected.team.title}</h3>
                  <p>
                    邀请 {person.nickname} 担任 {position?.name || role}
                  </p>
                  <RoleSummary team={selected.team} skills />
                  {note && <p>{note}</p>}
                  {selected.terms && <InvitationTerms terms={selected.terms} team={selected.team} />}
                  <p className="banner">
                    普通邀请不保留名额，接受时仍有名额才会入队。
                    <br />
                    邀请有效至 {dateLabel(selected.expires_at, true)}（北京时间）
                  </p>
                  <Failure error={action.error} />
                  <button
                    className="button primary"
                    disabled={
                      action.busy || !selected.terms || (!!selected.team.role_availability && !position)
                    }
                    onClick={() =>
                      void action.run(async () => {
                        const result = await command<{ id: string }>(
                          '/recruitments/' + selected.team.id + '/invitations',
                          {
                            user_id: id,
                            source_id: source || undefined,
                            role: position?.name || role,
                            role_id: position?.id,
                            message: note,
                            version: selected.team.version,
                          },
                        )
                        navigate('/me/invitations?sent=1&focus=' + result.id)
                      })
                    }
                  >
                    确认发出
                  </button>
                </div>
              </Modal>
            )}
          </>
        )}
      </main>
    </>
  )
}
