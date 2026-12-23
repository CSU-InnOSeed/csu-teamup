import { MemberLinks } from '../recruitment/MemberLinks'
import { useDeadlines } from '../../shared/useDeadlines'
import { useState } from 'react'
import { AdmissionChanges, AdmissionConflicts, InvitationTerms } from '../recruitment/AdmissionTerms'
import { WaitButton } from '../waitlist/WaitButton'
import { RoleSummary } from '../recruitment/RoleChoices'
import { isFull } from '../recruitment/roles'
import { Link, useSearchParams } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction, useResource, useCommand } from '../../shared/hooks'
import { dateLabel, type TeamSummary, type AdmissionReview } from '../../shared/model'
import { Failure, Empty, Skeleton } from '../../shared/ui/Feedback'
import { Header, Section } from '../../shared/ui/Layout'
import { Modal } from '../../shared/ui/Modal'
import { Pager } from '../../shared/ui/Pager'
import { Segments } from '../../shared/ui/Segments'

type Invitation = {
  unread_ids?: string[]
  role_id?: string
  id: string
  owner_id: string
  user_id: string
  team?: TeamSummary
  terms?: AdmissionReview
  can_wait?: boolean
  can_contact?: boolean
  next?: { id: string }
  role: string
  message: string
  status: string
  peer?: string
  expires_at: string
  server_time: string
}
const labels: Record<string, string> = {
  PENDING: '待确认',
  WITHDRAWN: '已撤回',
  DECLINED: '已拒绝',
  ACCEPTED: '已加入',
  INVALIDATED: '邀请已失效',
  FULL: '名额已满',
}
export default function Invitations({ reload }: { reload: () => void }) {
  const [params, setParams] = useSearchParams()
  const sent = params.get('sent') === '1'
  return (
    <>
      <Header
        title="组队邀请"
        back="/messages"
        right={
          <Link className="link-button" to="/?category=COMPETITION&seeking=true">
            竞赛求组队
          </Link>
        }
      />
      <main className="page stack">
        <Segments
          label="邀请类型"
          value={sent ? '1' : '0'}
          options={[
            ['0', '收到的邀请'],
            ['1', '发出的邀请'],
          ]}
          onChange={(v) => setParams({ sent: v })}
        />
        <InvitationList key={String(sent)} sent={sent} reload={reload} />
      </main>
    </>
  )
}

export function InvitationList({ sent, reload }: { sent: boolean; reload: () => void }) {
  const [params, setParams] = useSearchParams()
  function changePage(offset: number) {
    const next = new URLSearchParams(params)
    next.delete('focus')
    if (offset) next.set('offset', String(offset))
    else next.delete('offset')
    setParams(next)
  }
  const focus = params.get('focus') || ''
  const offset = Number(params.get('offset')) || 0
  const list = useResource<Invitation[]>(
    query('/me/invitations', { sent: sent ? 1 : undefined, focus, offset }),
    student,
    15000,
  )
  const action = useAction()
  const command = useCommand()
  const [blocking, setBlocking] = useState('')
  const [review, setReview] = useState<{ id: string; token: string }>()
  const remaining = useDeadlines(
    list.data?.filter((item) => item.status === 'PENDING'),
    list,
  )
  function decide(id: string, operation: string, terms?: AdmissionReview) {
    void action.run(async () => {
      try {
        await command(
          '/invitations/' + id + '/' + operation,
          terms
            ? {
                terms_version: terms.version,
                review_token: terms.review_token,
                confirm_terms: terms.needs_confirmation,
                confirm_fee: terms.fee_confirmation,
                confirm_conflict: !!terms.conflicts?.length,
              }
            : {},
        )
        setReview(undefined)
        reload()
      } finally {
        list.reload()
      }
    })
  }
  return (
    <>
      {focus && (
        <button className="link-button" onClick={() => changePage(0)}>
          查看全部邀请
        </button>
      )}
      <Failure error={list.error} retry={list.reload} />
      {list.error && <p role="alert">暂时无法核对，重试</p>}
      {!blocking && <Failure error={action.error} retry={list.reload} />}
      {list.loading && <Skeleton />}
      {list.data?.length === 0 && (
        <Empty
          title="暂无组队邀请"
          text={sent ? '从「竞赛 → 求组队」发出邀请。' : '发布个人求组队帖，让竞赛队长找到你。'}
          action={
            <Link
              className="button"
              to={sent ? '/?category=COMPETITION&seeking=true' : '/publish?category=COMPETITION&seeking=true'}
            >
              {sent ? '竞赛求组队' : '发布求组队'}
            </Link>
          }
        />
      )}
      {list.data?.map((item) => {
        const team = item.team
        const expired = item.status === 'PENDING' && remaining(item) <= 0
        const pending = item.status === 'PENDING' && !expired
        const paused = team?.status === 'PAUSED'
        const full = team?.status === 'FULL'
        const roleUnavailable =
          team && ((!!item.role_id && !team.role_availability) || isFull(team, item.role_id))
        const currentRole = team?.role_availability?.find((r) => r.id === item.role_id)
        const canAct = team && pending
        const terms = item.terms
        const checking = review?.id === item.id
        const unavailable = !!list.error || !terms || !terms.review_token
        return (
          <Section className={'stack ' + (sent ? 'invite-sent' : 'invite-received')} key={item.id}>
            <div className="spread invitation-state">
              <strong>{sent ? '发出的邀请' : '收到的邀请'}</strong>
              {item.unread_ids?.length ? (
                <button
                  type="button"
                  className="link-button"
                  disabled={action.busy}
                  onClick={() =>
                    void action.run(async () => {
                      try {
                        await Promise.all(
                          item.unread_ids!.map((id) =>
                            student.getJson('/notifications/' + id + '/read', { method: 'POST' }),
                          ),
                        )
                      } finally {
                        list.reload()
                        reload()
                      }
                    })
                  }
                >
                  <i className="unread-dot" /> 标为已读
                </button>
              ) : (
                <small>已读</small>
              )}
            </div>
            <div className="spread">
              <h2>{team?.title || '组队邀请'}</h2>
              <span className="badge">{expired ? '已截止' : labels[item.status]}</span>
            </div>
            {item.peer && (
              <p>
                {sent ? '受邀人' : '邀请人'} · {item.peer} · {item.role}
              </p>
            )}
            {item.message && <p>{item.message}</p>}
            {team && <RoleSummary team={team} skills />}
            {currentRole && currentRole.name !== item.role && (
              <strong>当前邀请岗位 · {currentRole.name}</strong>
            )}
            {roleUnavailable && pending && (
              <p className="banner">邀请岗位已齐或已调整。可结束邀请后打开招募，按当前条件改报。</p>
            )}
            {canAct && (
              <>
                {terms && (
                  <>
                    {terms.previous && (
                      <details>
                        <summary>条件已更新</summary>
                        <AdmissionChanges terms={terms} />
                      </details>
                    )}
                    <InvitationTerms team={team} terms={terms} />
                    {!sent && !checking && <AdmissionConflicts terms={terms} />}
                  </>
                )}
                <small>邀请有效至 {dateLabel(item.expires_at, true)}（北京时间）</small>
                {paused && <p className="banner">招募已暂停，恢复招募后可在原有效期内处理。</p>}
                {full && <p className="banner">名额已满，确认时将再次检查是否有空位。</p>}
                {!sent && unavailable && (
                  <button className="button" onClick={list.reload}>
                    暂时无法核对，重试
                  </button>
                )}
              </>
            )}
            {!sent && item.status === 'FULL' && <p className="banner">名额已满，未加入</p>}
            {!sent && item.status === 'ACCEPTED' && team && !item.next && <p>安排待定</p>}
            <div className="inline wrap">
              {canAct && !sent && (
                <>
                  <button
                    className="button primary"
                    disabled={action.busy || paused || unavailable || roleUnavailable}
                    onClick={() => {
                      if (!terms?.review_token) return
                      action.clear()
                      if (terms.needs_confirmation) setReview({ id: item.id, token: terms.review_token })
                      else decide(item.id, 'accept', terms)
                    }}
                  >
                    {terms?.needs_confirmation ? '查看并确认加入' : '接受并加入'}
                  </button>
                  {checking && terms && (
                    <ReviewModal
                      key={terms.review_token}
                      item={item}
                      terms={terms}
                      team={team}
                      changed={review?.token !== terms.review_token}
                      busy={action.busy}
                      disabled={unavailable || paused || !!roleUnavailable}
                      close={() => {
                        setReview(undefined)
                        action.clear()
                      }}
                      error={action.error}
                      retry={list.reload}
                      submit={() => decide(item.id, 'accept', terms)}
                    />
                  )}
                  <button
                    className="button"
                    disabled={action.busy}
                    onClick={() => decide(item.id, 'decline')}
                  >
                    {roleUnavailable ? '结束邀请' : '拒绝'}
                  </button>
                </>
              )}
              {canAct && sent && (
                <button className="button" disabled={action.busy} onClick={() => decide(item.id, 'withdraw')}>
                  撤回邀请
                </button>
              )}
              {team && item.can_wait && !sent && (
                <WaitButton label="申请候补" team={team} role={item.role} reload={reload} />
              )}
              {!sent && item.status === 'ACCEPTED' && team?.contact_mode === 'IN_APP' && (
                <MemberLinks id={team.id} />
              )}
              {item.next && team?.contact_mode !== 'IN_APP' && (
                <Link className="button" to={'/me/calendar?focus=' + item.next.id}>
                  下次安排
                </Link>
              )}
              {item.can_contact && team && team.contact_mode !== 'IN_APP' && (
                <Link className="button" to={'/recruitments/' + team.id + '?show=contacts'}>
                  联系队伍
                </Link>
              )}
              {team && (
                <Link className="link-button accent" to={'/recruitments/' + team.id}>
                  {item.status === 'ACCEPTED' ? '进入队伍' : '查看招募'}
                </Link>
              )}
              {canAct && !sent && (
                <button
                  className="link-button"
                  onClick={() => {
                    action.clear()
                    setBlocking(item.owner_id)
                  }}
                >
                  拉黑邀请人
                </button>
              )}
            </div>
          </Section>
        )
      })}
      <Pager offset={offset} count={list.data?.length || 0} setOffset={changePage} />
      {blocking && (
        <Modal title="拉黑邀请人" onClose={() => setBlocking('')}>
          <div className="stack">
            <p>拉黑后双方未决邀请将失效，名片将对对方隐藏。</p>
            <Failure error={action.error} />
            <button
              className="button danger"
              disabled={action.busy}
              onClick={() =>
                void action.run(async () => {
                  await student.getJson('/me/blocked-users/' + blocking, { method: 'PUT' })
                  setBlocking('')
                  list.reload()
                  reload()
                })
              }
            >
              确认拉黑
            </button>
          </div>
        </Modal>
      )}
    </>
  )
}

function ReviewModal({
  terms,
  team,
  item,
  changed,
  close,
  submit,
  error,
  retry,
  busy,
  disabled,
}: {
  terms: AdmissionReview
  team: TeamSummary
  item: Invitation
  changed: boolean
  close: () => void
  submit: () => void
  error?: Error
  retry: () => void
  busy: boolean
  disabled: boolean
}) {
  const [agreed, setAgreed] = useState(false)
  const tentative = !terms.sessions.length || terms.unknown_place
  return (
    <Modal title="确认入队安排" closeDisabled={busy} onClose={close}>
      <div className="stack">
        <h3>
          {team.title} · {team.role_availability?.find((r) => r.id === item.role_id)?.name || item.role}
        </h3>
        <RoleSummary team={team} skills />
        {changed && (
          <p className="banner" role="status">
            条件或日程已更新，请重新阅读并确认。
          </p>
        )}
        <InvitationTerms terms={terms} team={team} />
        <small>邀请有效至 {dateLabel(item.expires_at, true)}（北京时间）</small>
        <AdmissionChanges terms={terms} />
        <AdmissionConflicts terms={terms} />
        {(terms.fee_confirmation || !!terms.conflicts?.length) && (
          <label className="inline">
            <input type="checkbox" checked={agreed} onChange={(e) => setAgreed(e.target.checked)} />
            {terms.fee_confirmation ? '我已了解费用和安排' : '已了解冲突，仍要继续'}
          </label>
        )}
        {disabled && (
          <button className="button" onClick={retry}>
            {team.status === 'PAUSED' ? '招募暂停，恢复后再试' : '暂时无法核对，重试'}
          </button>
        )}
        {!changed && <Failure error={error} retry={retry} />}
        <div className="inline wrap">
          <button className="button" onClick={close} disabled={busy}>
            返回
          </button>
          <button
            className="button primary"
            disabled={busy || disabled || ((terms.fee_confirmation || !!terms.conflicts?.length) && !agreed)}
            onClick={submit}
          >
            {tentative && !terms.fee_confirmation && !terms.previous ? '接受待定安排并加入' : '确认并加入'}
          </button>
        </div>
      </div>
    </Modal>
  )
}
