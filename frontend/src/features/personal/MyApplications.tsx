import { MemberLinks } from '../recruitment/MemberLinks'
import { Conflicts } from '../calendar/Conflicts'
import { ApplicationReview } from '../recruitment/AdmissionTerms'
import { RoleSummary } from '../recruitment/RoleChoices'
import { RespondRole } from '../recruitment/RoleOffers'
import { applicationReason } from '../../shared/errorMessages'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { query } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import { startConversation } from '../chat/conversations'
import { useApplicationFilters } from '../recruitment/useApplicationFilters'
import { WaitButton } from '../waitlist/WaitButton'
import { statusNames, type Application } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Header, Section } from '../../shared/ui/Layout'
import { Pager } from '../../shared/ui/Pager'
import { ReasonModal } from '../../shared/ui/ReasonModal'
import { When } from '../../shared/ui/When'

export function MyApplications({ reload }: { reload: () => void }) {
  const { focus, filter, offset, update, setOffset } = useApplicationFilters()
  const navigate = useNavigate()
  const action = useAction()
  const data = useResource<Application[]>(
    query('/me/applications', focus ? { focus } : { status: filter, limit: 20, offset }),
    undefined,
    60000,
  )
  const [selected, setSelected] = useState<Application>()
  const command = useCommand()
  return (
    <>
      <Header
        title="我的申请"
        back="/me"
        right={
          <Link to="/me/applications?tab=waitlist" className="link-button accent">
            候补
          </Link>
        }
      />
      <main className="page stack">
        {focus ? (
          <button className="link-button accent" onClick={() => update({})}>
            返回申请列表
          </button>
        ) : (
          <Field label="申请状态">
            <select
              value={filter}
              onChange={(e) => {
                update({ filter: e.target.value })
              }}
            >
              {[
                ['', '全部'],
                ['PENDING', '待处理'],
                ['RECONFIRM', '等我确认'],
                ['ROLE_OFFER', '等我回应调剂'],
                ['ACCEPTED', '已通过'],
                ['REJECTED', '未通过'],
                ['WITHDRAWN', '已撤回'],
                ['INVALIDATED', '已失效'],
              ].map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          </Field>
        )}
        <Failure error={action.error} />
        <Failure error={data.error} retry={data.reload} />
        {data.loading && <Skeleton />}
        {data.data && !data.data.length && <Empty title="暂无申请记录" />}
        {data.data?.map((item) => (
          <Section key={item.id} className={focus ? 'stack highlight' : 'stack'}>
            <div className="spread">
              <h2>{item.team?.title || '招募暂不可见'}</h2>
              <span className="badge">
                {item.status === 'RECONFIRM' ? '等我确认' : statusNames[item.status] || item.status}
              </span>
            </div>
            {item.team && (
              <>
                <p>
                  {item.team.location_type === 'ONLINE' ? '线上' : item.team.school_name} ·{' '}
                  {item.team.confirmed_count}/{item.team.capacity} 人 ·{' '}
                  {statusNames[item.team.status] || item.team.status}
                </p>
                <small>
                  招募截止 <When date={item.team.deadline} />
                </small>
                <div className="spread">
                  <small>
                    申请于 <When date={item.created_at} />
                  </small>
                  {item.intended_role && <strong>意向角色 · {item.intended_role}</strong>}
                </div>
                {item.message && <p className="article">{item.message}</p>}
                <RoleSummary team={item.team} />
                {item.role_offer && (
                  <RespondRole
                    source={data}
                    key={item.role_offer.id}
                    team={item.team}
                    offer={item.role_offer}
                    reload={() => {
                      data.reload()
                      reload()
                    }}
                  />
                )}
                {item.team.role_availability && ['PENDING', 'ROLE_OFFER'].includes(item.status) && (
                  <div>
                    <button
                      type="button"
                      disabled={action.busy}
                      className="link-button accent"
                      onClick={() =>
                        void action.run(async () => {
                          await command('/applications/' + item.id + '/flexibility', {
                            flexible: !item.flexible,
                          })
                          data.reload()
                          reload()
                        })
                      }
                    >
                      {item.flexible ? '撤回调剂意愿' : '愿意收到调剂提议'}
                    </button>
                    {item.role_offer?.status === 'PENDING' && <small> · 撤回意愿将同时结束当前提议</small>}
                  </div>
                )}
                {item.status === 'RECONFIRM' && item.terms && (
                  <ApplicationReview
                    key={item.terms.review_token}
                    terms={item.terms}
                    team={item.team}
                    roleID={item.role_id}
                    paused={item.team.status === 'PAUSED'}
                    busy={action.busy || !!data.error}
                    confirm={(conflict, roleID) =>
                      void action.run(async () => {
                        try {
                          await command('/applications/' + item.id + '/reconfirm', {
                            terms_version: item.terms?.version,
                            role_id: roleID,
                            review_token: item.terms?.review_token,
                            confirm_terms: true,
                            confirm_conflict: conflict,
                          })
                        } finally {
                          data.reload()
                          reload()
                        }
                      })
                    }
                  />
                )}
                {item.status === 'ACCEPTED' && !item.current_member && <small>已离队</small>}
                {item.status === 'ACCEPTED' && item.current_member && (
                  <Conflicts team={item.recruitment_id} />
                )}
              </>
            )}
            {item.reason && <p>{applicationReason(item.status, item.reason)}</p>}
            {item.team && (
              <div className="inline wrap">
                <Link
                  className="button"
                  to={'/recruitments/' + item.recruitment_id + (item.current_member ? '?show=contacts' : '')}
                >
                  {item.current_member ? '前往队伍' : item.can_reapply ? '重新申请' : '查看招募'}
                </Link>
                {item.status === 'ACCEPTED' && item.current_member && item.team.contact_mode === 'IN_APP' && (
                  <MemberLinks id={item.recruitment_id} />
                )}
                {['RECONFIRM', 'ROLE_OFFER'].includes(item.status) && (
                  <button className="button danger" disabled={action.busy} onClick={() => setSelected(item)}>
                    撤回申请
                  </button>
                )}
                {item.status === 'PENDING' && (
                  <>
                    {item.can_wait && (
                      <WaitButton
                        team={item.team}
                        convert={item.id}
                        role={item.intended_role}
                        reload={reload}
                      />
                    )}
                    {item.wait_request === 'ASKED' && item.can_wait && (
                      <>
                        <span className="muted">队长询问是否愿意候补</span>
                        <button
                          className="button"
                          disabled={action.busy}
                          onClick={() =>
                            void action.run(async () => {
                              await command('/applications/' + item.id + '/decline-waitlist')
                              data.reload()
                              reload()
                            })
                          }
                        >
                          保留原申请
                        </button>
                      </>
                    )}
                    {item.can_chat && (
                      <button
                        className="button"
                        disabled={action.busy}
                        onClick={() =>
                          void action.run(async () => {
                            const thread = await startConversation(item.recruitment_id)
                            navigate('/messages/' + thread.id)
                          })
                        }
                      >
                        联系队长
                      </button>
                    )}
                    {item.can_nudge && (
                      <button
                        className="button"
                        disabled={action.busy}
                        onClick={() =>
                          void action.run(async () => {
                            try {
                              await command('/applications/' + item.id + '/nudge')
                            } finally {
                              data.reload()
                            }
                          })
                        }
                      >
                        提醒队长
                      </button>
                    )}
                    {item.nudged_at && <small>已提醒</small>}
                    <button className="button danger" onClick={() => setSelected(item)}>
                      撤回申请
                    </button>
                  </>
                )}
              </div>
            )}
          </Section>
        ))}
        {!focus && <Pager offset={offset} count={data.data?.length || 0} setOffset={setOffset} />}
        {selected && (
          <ReasonModal
            title="撤回加入申请"
            caption="确认撤回"
            close={() => setSelected(undefined)}
            submit={async (reason) => {
              await command('/applications/' + selected.id + '/withdraw', { reason })
              setSelected(undefined)
              data.reload()
              reload()
            }}
          />
        )}
      </main>
    </>
  )
}
