import { applicationReason } from '../../shared/errorMessages'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { newKey, query, student } from '../../shared/api'
import { useApplicationFilters } from './useApplicationFilters'
import { isFull, offeredRoles } from './roles'
import { RoleSummary } from './RoleChoices'
import { CaptainOffer } from './RoleOffers'
import { Modal } from '../../shared/ui/Modal'
import { ProfileDetails } from '../../shared/ui/ProfileDetails'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import { statusNames, type Application, type Recruitment } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Header, Section } from '../../shared/ui/Layout'
import { Avatar } from '../../shared/ui/Media'
import { Pager } from '../../shared/ui/Pager'
import { ReasonModal } from '../../shared/ui/ReasonModal'
import { When } from '../../shared/ui/When'

export function ReviewApplications({ reload }: { reload: () => void }) {
  const { id } = useParams()
  const navigate = useNavigate()
  const { focus, filter, role, roleID, flexible, sort, held, offset, setOffset, update } =
    useApplicationFilters()
  const [welcome, setWelcome] = useState<{ id: string; key: string }>()
  const greet = useAction()
  async function conversation(id: string) {
    return student.getJson<{ id: string }>('/applications/' + id + '/conversation', { method: 'POST' })
  }
  const [choice, setChoice] = useState<Application>()
  const [info, setInfo] = useState('')
  const base = '/recruitments/' + id
  const team = useResource<Recruitment>(base)
  const applications = useResource<Application[]>(
    query(
      base + '/applications',
      focus
        ? { focus }
        : {
            status: filter,
            role,
            role_id: roleID,
            flexible: flexible ? '1' : '',
            sort,
            held: held ? '1' : '',
            limit: 20,
            offset,
          },
    ),
  )
  const action = useAction()
  const command = useCommand()
  const focusExists = applications.data?.some((item) => item.id === focus)
  useEffect(() => {
    if (focusExists) document.getElementById('application-' + focus)?.scrollIntoView({ block: 'nearest' })
  }, [focus, focusExists])
  function complete(outcome: Application) {
    setInfo(
      (statusNames[outcome.status] || outcome.status) +
        (outcome.reason ? ' · ' + applicationReason(outcome.status, outcome.reason) : ''),
    )
    if (outcome.status === 'ACCEPTED') {
      greet.clear()
      setWelcome({ id: outcome.id, key: newKey() })
    }
    applications.reload()
    team.reload()
    reload()
  }
  return (
    <>
      <Header
        title="加入申请"
        back={base}
        right={
          <Link className="link-button accent" to={base + '/waitlist'}>
            管理候补
          </Link>
        }
      />
      <main className="page stack">
        {team.data && (
          <p className="banner">
            {team.data.title} · 剩余 {team.data.remaining_count} 个名额
            {team.data.reserved_count > 0 && ' · ' + team.data.reserved_count + ' 席待确认'}
          </p>
        )}
        {team.data && <RoleSummary team={team.data} />}
        {focus ? (
          <button className="link-button accent" onClick={() => update({})}>
            查看全部申请
          </button>
        ) : (
          <Section className="stack">
            <div className="spread">
              <Field label="申请状态">
                <select
                  value={filter}
                  onChange={(e) => {
                    update({ filter: e.target.value })
                  }}
                >
                  <option value="">全部</option>
                  <option value="PENDING">待处理</option>
                  <option value="RECONFIRM">等学生确认</option>
                  {team.data?.role_availability && <option value="ROLE_OFFER">等本人回应调剂</option>}
                  <option value="ACCEPTED">已接受</option>
                  <option value="REJECTED">已拒绝</option>
                  <option value="INVALIDATED">已失效</option>
                  <option value="WITHDRAWN">已撤回</option>
                </select>
              </Field>
              <Field label="申请时间">
                <select value={sort} onChange={(e) => update({ sort: e.target.value })}>
                  <option value="oldest">最早优先</option>
                  <option value="newest">最新优先</option>
                </select>
              </Field>
            </div>
            {team.data?.role_availability ? (
              <>
                <Field label="意向角色">
                  <select value={roleID} onChange={(e) => update({ role_id: e.target.value, role: '' })}>
                    <option value="">全部岗位</option>
                    {offeredRoles(team.data).map((r) => (
                      <option key={r.id} value={r.id}>
                        {r.name}
                      </option>
                    ))}
                  </select>
                </Field>
                <label className="inline">
                  <input
                    type="checkbox"
                    checked={flexible}
                    onChange={(e) => update({ flexible: e.target.checked ? '1' : '' })}
                  />
                  只看愿意调剂
                </label>
              </>
            ) : (
              <Field label="意向角色">
                <input
                  value={role}
                  maxLength={30}
                  placeholder="按角色筛选"
                  onChange={(e) => update({ role: e.target.value })}
                />
              </Field>
            )}
            <label className="inline">
              <input
                type="checkbox"
                checked={held}
                onChange={(e) => update({ held: e.target.checked ? '1' : '' })}
              />
              只看暂时保留
            </label>
          </Section>
        )}
        <Failure error={team.error} retry={team.reload} />
        <Failure error={applications.error} retry={applications.reload} />
        <Failure
          error={action.error}
          retry={() => {
            applications.reload()
            team.reload()
          }}
        />
        {info && (
          <p className="banner" role="status">
            申请处理结果 · {info}
          </p>
        )}
        {applications.loading && <Skeleton />}
        {applications.data && !applications.data.length && <Empty title="暂无符合条件的申请" />}
        {applications.data?.map((item) => (
          <Section
            key={item.id}
            id={'application-' + item.id}
            className={focus === item.id ? 'highlight' : ''}
          >
            <div className="spread">
              <div className="inline">
                {item.applicant && <Avatar person={item.applicant} context={id} />}
                <h2>{item.applicant?.nickname || '申请人'}</h2>
              </div>
              <span className="badge">{statusNames[item.status] || item.status}</span>
            </div>
            <p className="muted">
              {item.applicant?.verified ? '校园身份已审核' : '校园身份当前不可用'} ·{' '}
              <When date={item.created_at} />
            </p>
            {item.intended_role && <strong>意向角色 · {item.intended_role}</strong>}
            {item.applicant && <ProfileDetails person={item.applicant} />}
            <p className="article">{item.message || '未填写申请留言'}</p>
            {item.applicant && (
              <Link className="link-button accent" to={query('/users/' + item.applicant.id, { context: id })}>
                查看同学资料
              </Link>
            )}
            {item.reason && <small>{applicationReason(item.status, item.reason)}</small>}
            {team.data && (
              <CaptainOffer
                source={applications}
                team={team.data}
                application={item}
                reload={() => {
                  team.reload()
                  applications.reload()
                  reload()
                }}
              />
            )}
            {item.status === 'PENDING' && team.data && isFull(team.data, item.role_id) && (
              <p className="banner">{item.intended_role}已齐，请先调整计划或询问调剂。</p>
            )}
            {item.status === 'PENDING' && team.data?.capabilities.can_decide_applications && (
              <div className="inline wrap">
                {item.can_wait &&
                  (!item.wait_request ? (
                    <button
                      className="button"
                      disabled={action.busy}
                      onClick={() =>
                        void action.run(async () => {
                          await command('/applications/' + item.id + '/ask-waitlist')
                          applications.reload()
                        })
                      }
                    >
                      询问是否候补
                    </button>
                  ) : (
                    <small>{item.wait_request === 'ASKED' ? '已询问候补' : '申请人选择保留原申请'}</small>
                  ))}
                {item.can_chat ? (
                  <button
                    className="button"
                    disabled={action.busy}
                    onClick={() =>
                      void action.run(async () => {
                        const thread = await conversation(item.id)
                        navigate('/messages/' + thread.id)
                      })
                    }
                  >
                    私聊申请人
                  </button>
                ) : (
                  <small>暂时无法私聊</small>
                )}
                <button
                  className="button"
                  disabled={action.busy}
                  onClick={() =>
                    void action.run(async () => {
                      await command('/applications/' + item.id + (item.held ? '/release' : '/hold'))
                      applications.reload()
                    })
                  }
                >
                  {item.held ? '取消保留' : '暂时保留'}
                </button>
                <button
                  className="button primary"
                  disabled={action.busy || team.data.status !== 'OPEN' || isFull(team.data, item.role_id)}
                  onClick={() => {
                    if (window.confirm('同意后将占用一个队伍名额，确认通过申请？'))
                      void action.run(async () => {
                        try {
                          complete(
                            await command<Application>('/applications/' + item.id + '/accept', {
                              version: item.terms_version,
                            }),
                          )
                        } finally {
                          applications.reload()
                          team.reload()
                        }
                      })
                  }}
                >
                  同意
                </button>
                <button className="button" disabled={action.busy} onClick={() => setChoice(item)}>
                  拒绝
                </button>
              </div>
            )}
          </Section>
        ))}
        {!focus && <Pager offset={offset} count={applications.data?.length || 0} setOffset={setOffset} />}
        {welcome && (
          <Modal title="已同意申请" onClose={() => setWelcome(undefined)}>
            <form
              className="form-grid"
              onSubmit={(e) => {
                e.preventDefault()
                const body = String(new FormData(e.currentTarget).get('body') || '').trim()
                void greet.run(async () => {
                  if (!body) throw new Error('请填写欢迎语，或选择暂不发送。')
                  const thread = await conversation(welcome.id)
                  await student.getJson('/conversations/' + thread.id + '/messages', {
                    method: 'POST',
                    body: { body, client_id: welcome.key },
                  })
                  setWelcome(undefined)
                  setInfo('已通过，欢迎语已发送')
                })
              }}
            >
              <p>成员已入队。可以再发一条私聊，发送失败不影响入队。</p>
              <Field label="欢迎语">
                <textarea
                  rows={3}
                  maxLength={2000}
                  name="body"
                  defaultValue="欢迎加入队伍！有问题可以在这里联系我。"
                />
              </Field>
              <Failure error={greet.error} />
              <div className="inline wrap">
                <button type="button" className="button" onClick={() => setWelcome(undefined)}>
                  暂不发送
                </button>
                <button className="button primary" disabled={greet.busy}>
                  发送欢迎语
                </button>
              </div>
            </form>
          </Modal>
        )}
        {choice && (
          <ReasonModal
            title="拒绝加入申请"
            maxLength={100}
            caption="确认拒绝"
            close={() => setChoice(undefined)}
            submit={async (reason) => {
              complete(
                await command<Application>('/applications/' + choice.id + '/reject', {
                  reason,
                  version: choice.terms_version,
                }),
              )
              setChoice(undefined)
            }}
          />
        )}
      </main>
    </>
  )
}
