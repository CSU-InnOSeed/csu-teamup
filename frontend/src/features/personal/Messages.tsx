import { useState } from 'react'
import { InvitationList } from '../cards/Invitations'
import './messages.css'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { event, query, student } from '../../shared/api'
import { type Resume } from '../recruitment/Resume'
import { useAction, useResource, useSession } from '../../shared/hooks'
import { type Recruitment } from '../../shared/model'
import { loginPath } from '../../shared/navigation'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Icon } from '../../shared/ui/Icon'
import { Section } from '../../shared/ui/Layout'
import { Pager } from '../../shared/ui/Pager'
import { Segments } from '../../shared/ui/Segments'
import { When } from '../../shared/ui/When'
import { ChatConversations } from '../chat/ChatConversations'

import { sentInvitation, noticeName, noticeTarget, deadlineLabel, useInbox } from './inbox'

export function Messages({
  unread,
  pending,
  chatUnread,
  reload,
}: {
  unread?: number
  pending?: number
  chatUnread?: number
  reload: () => void
}) {
  const [readVersion, setReadVersion] = useState(0)
  const session = useSession()
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'chat' ? 'chat' : 'notifications'
  const filter = ['unread', 'pending', 'received', 'sent'].includes(params.get('filter') || '')
    ? params.get('filter')!
    : 'all'
  const invitations = filter === 'received' || filter === 'sent'
  const requestedOffset = Number(params.get('offset'))
  const offset = Number.isSafeInteger(requestedOffset) ? Math.max(0, requestedOffset) : 0
  const notices = useInbox(
    session && tab === 'notifications' && !invitations
      ? query('/notifications', { filter, offset, limit: 20 })
      : null,
  )
  const summary = filter === 'pending' ? notices.data?.[0] : undefined
  const count = summary?.pending_total ?? (filter === 'pending' && notices.data && !offset ? 0 : pending)
  const resumes = useResource<Resume[]>(
    notices.data?.some((n) => n.type === 'VERIFICATION_APPROVED') ? '/me/resumes' : null,
  )
  const navigate = useNavigate()
  const action = useAction()
  return (
    <main className="page tab-page stack messages-page" aria-label="消息">
      {!session ? (
        <Empty
          title="登录后查看消息"
          text="申请进度、队伍通知和私聊都在这里。"
          icon="message"
          action={
            <Link className="button primary" to={loginPath('/messages')}>
              登录 / 注册
            </Link>
          }
        />
      ) : (
        <>
          <Segments
            label="消息类型"
            className="message-tabs"
            value={tab}
            options={[
              ['notifications', '通知' + (unread ? ' ' + unread : '')],
              ['chat', '私聊' + (chatUnread ? ' ' + chatUnread : '')],
            ]}
            onChange={(value) => setParams(value === 'chat' ? { tab: 'chat' } : {}, { replace: true })}
          />
          {tab === 'chat' ? (
            <ChatConversations />
          ) : (
            <>
              <div className="message-toolbar">
                <Segments
                  label="消息筛选"
                  className="message-filters"
                  value={filter}
                  options={[
                    ['all', '全部'],
                    ['unread', '未读' + (unread ? ' ' + unread : '')],
                    ['pending', '待处理' + (count ? ' ' + count : '')],
                    ['received', '收到的邀请'],
                    ['sent', '发出的邀请'],
                  ]}
                  onChange={(value) => setParams({ filter: value }, { replace: true })}
                />
                <button
                  className="mark-all-read"
                  aria-label="全部已读"
                  title="全部已读"
                  disabled={action.busy || unread === 0}
                  onClick={() =>
                    void action.run(async () => {
                      await student.getJson('/notifications/read-all', { method: 'POST' })
                      notices.reload()
                      setReadVersion((n) => n + 1)
                      reload()
                    })
                  }
                >
                  <svg
                    aria-hidden="true"
                    viewBox="0 0 24 24"
                    width="21"
                    height="21"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  >
                    <path d="m2 12 5 5L17 6M11 15l2 2L23 6" />
                  </svg>
                  <span>全部已读</span>
                </button>
              </div>
              {invitations ? (
                <>
                  <Failure error={action.error} />
                  <InvitationList key={filter + readVersion} sent={filter === 'sent'} reload={reload} />
                </>
              ) : (
                <>
                  {filter === 'pending' && (
                    <div className="spread">
                      <small>
                        {summary && (
                          <>
                            {summary.pending_total} 件待处理，分为 {summary.group_total} 组 ·
                            按北京时间截止顺序
                          </>
                        )}
                      </small>
                      <button
                        className="link-button"
                        onClick={() => {
                          notices.reload()
                          reload()
                        }}
                      >
                        刷新
                      </button>
                    </div>
                  )}
                  {notices.error && filter === 'pending' ? (
                    <p className="banner" role="alert">
                      状态可能已变，
                      <button className="link-button" onClick={notices.reload}>
                        重试
                      </button>
                    </p>
                  ) : (
                    <Failure error={notices.error} retry={notices.reload} />
                  )}
                  <Failure error={action.error} />
                  {notices.loading && <Skeleton />}
                  {notices.data && !notices.data.length && (
                    <Empty
                      title={
                        filter === 'pending'
                          ? '暂无待处理事项'
                          : filter === 'unread'
                            ? '没有未读消息'
                            : '暂无消息'
                      }
                      action={
                        <Link className="button" to="/">
                          去发现看看
                        </Link>
                      }
                    />
                  )}
                  {notices.data?.map((item) => {
                    const kind = item.type.toUpperCase()
                    const target = noticeTarget(item, resumes.data)
                    const expired = notices.remaining(item) <= 0
                    return (
                      <Section
                        key={kind + ':' + item.id}
                        className={
                          kind.startsWith('INVITATION_')
                            ? sentInvitation(kind)
                              ? 'invite-sent'
                              : 'invite-received'
                            : ''
                        }
                      >
                        <div className="spread notice-title">
                          <div className="inline">
                            <span
                              className={
                                'avatar ' + (kind.startsWith('VERIFICATION') ? 'verification-icon' : '')
                              }
                            >
                              <Icon
                                name={
                                  kind.startsWith('VERIFICATION')
                                    ? 'shield'
                                    : kind.includes('ACCEPTED')
                                      ? 'check'
                                      : kind.startsWith('APPLICATION')
                                        ? 'user'
                                        : 'bell'
                                }
                                size={18}
                              />
                            </span>
                            <div>
                              <h2>{noticeName(item)}</h2>
                              {item.terms_summary && <p className="article">{item.terms_summary}</p>}
                              {item.place_summary && <p>{item.place_summary}</p>}
                              <small>
                                <When date={item.created_at} />
                              </small>
                            </div>
                          </div>
                          {!expired && item.action_pending && <span className="badge orange">待处理</span>}
                        </div>
                        {item.server_time && (
                          <p className="notice-deadline">{deadlineLabel(item, notices.remaining(item))}</p>
                        )}
                        {kind === 'WAITLIST_OFFER' && item.server_time && !expired && (
                          <small>请在留位到期前确认或放弃</small>
                        )}
                        {!kind.startsWith('INVITATION_') &&
                          item.recruitment_id &&
                          item.recruitment_id !== '0' && <NoticeTeam id={item.recruitment_id} />}
                        <div className="spread notice-body">
                          <small>
                            {!item.action_only && !item.read_at && (
                              <>
                                <i className="unread-dot" /> 未读
                              </>
                            )}
                          </small>
                          <button
                            className="button"
                            disabled={action.busy || expired || (filter === 'pending' && !!notices.error)}
                            onClick={() =>
                              void action.run(async () => {
                                if (!item.action_only && !item.read_at)
                                  await student.getJson('/notifications/' + item.id + '/read', {
                                    method: 'POST',
                                  })
                                reload()
                                notices.reload()
                                event('notification_opened', item.id)
                                navigate(target.path)
                              })
                            }
                          >
                            {target.caption}
                          </button>
                        </div>
                      </Section>
                    )
                  })}
                  <Pager
                    offset={offset}
                    count={notices.data?.length || 0}
                    hasNext={summary?.group_total ? offset + 20 < summary.group_total : undefined}
                    setOffset={(value) => setParams({ filter, offset: String(value) }, { replace: true })}
                  />
                </>
              )}
            </>
          )}
        </>
      )}
    </main>
  )
}

function NoticeTeam({ id }: { id: string }) {
  const team = useResource<Recruitment>('/recruitments/' + id)
  return team.data && !team.error ? <p className="notice-team muted">{team.data.title}</p> : null
}
