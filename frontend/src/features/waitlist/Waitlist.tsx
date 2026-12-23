import { MemberLinks } from '../recruitment/MemberLinks'
import { Conflicts } from '../calendar/Conflicts'
import { useState } from 'react'
import { useDeadlines } from '../../shared/useDeadlines'
import { Link, useParams, useSearchParams } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import {
  dateLabel,
  timeLabel,
  slotLabel,
  feeNames,
  type TeamSummary,
  type Recruitment,
} from '../../shared/model'
import { Failure, Empty, Skeleton } from '../../shared/ui/Feedback'
import { Header, Section } from '../../shared/ui/Layout'
import { Modal } from '../../shared/ui/Modal'
import { Pager } from '../../shared/ui/Pager'
import { RoleChoice, RoleSummary } from '../recruitment/RoleChoices'

type Entry = {
  proposed_id?: string
  role_id?: string
  id: string
  version: number
  team?: TeamSummary
  status: string
  role: string
  skills?: string[]
  action_id?: string
  server_time: string
  expires_at?: string
  created_at: string
  position?: number
  name?: string
  can_offer: boolean
}
const labels: Record<string, string> = {
  WAITING: '候补中',
  OFFERED: '等待本人确认',
  RECONFIRM: '待重新确认',
  ACCEPTED: '已加入',
  DECLINED: '已放弃',
  WITHDRAWN: '已退出',
  EXPIRED: '已超时',
  INVALIDATED: '已失效',
}
const actions: Record<string, string> = {
  accept: '确认补位',
  offer: '发出补位邀约',
  reconfirm: '重新确认意向',
  withdraw: '退出候补',
}

function deadline(entry: Entry) {
  const until = entry.team?.deadline
  const offer = entry.status === 'OFFERED' ? entry.expires_at : undefined
  return {
    server_time: entry.server_time,
    due_at: !offer || (until && Date.parse(until) < Date.parse(offer)) ? until : offer,
  }
}

function Countdown({ entry, remaining }: { entry: Entry; remaining: number }) {
  const left = Math.max(0, Math.ceil(remaining / 1000))
  return (
    <p className="banner">
      北京时间 {dateLabel(entry.expires_at, true)} 截止 ·{' '}
      {left ? '剩余 ' + Math.floor(left / 60) + ' 分 ' + (left % 60) + ' 秒' : '确认时间已到'}
    </p>
  )
}

export default function Waitlist({ reload }: { reload: () => void }) {
  const { id } = useParams()
  const [params, setParams] = useSearchParams()
  const base = '/recruitments/' + id
  const offset = Number(params.get('offset')) || 0
  const focus = params.get('focus') || ''
  const token = params.get('action') || ''
  const list = useResource<Entry[]>(
    query(id ? base + '/waitlist' : '/me/waitlist', { offset, focus, action: token }),
    student,
    15000,
  )
  const team = useResource<Recruitment>(id ? base : null, student, 15000)
  const [selected, setSelected] = useState<{ entry: Entry; operation: string }>()
  const timeLeft = useDeadlines(
    list.data?.filter((w) => ['OFFERED', 'WAITING', 'RECONFIRM'].includes(w.status)).map(deadline),
    list,
  )
  const current = list.data?.find((row) => row.id === selected?.entry.id)
  const changed =
    !!selected &&
    (!current ||
      !!list.error ||
      current.version !== selected.entry.version ||
      current.action_id !== selected.entry.action_id ||
      current.status !== selected.entry.status ||
      timeLeft(deadline(current)) <= 0 ||
      (selected.operation !== 'withdraw' && current.team?.status === 'PAUSED') ||
      (selected.operation === 'offer' && !current.can_offer))
  const [roleID, setRoleID] = useState('')
  const [message, setMessage] = useState('')
  const act = useAction()
  const command = useCommand()
  function refresh() {
    list.reload()
    team.reload()
    reload()
  }
  function choose(entry: Entry, operation: string) {
    act.clear()
    setMessage('')
    setSelected({ entry, operation })
    setRoleID(operation === 'accept' ? entry.proposed_id || entry.role_id || '' : '')
  }
  function clear() {
    setParams(id ? {} : { tab: 'waitlist' }, { replace: true })
  }
  const decide = (confirm = false) =>
    void act.run(async () => {
      if (!selected || changed) return
      const { entry: w, operation } = selected
      const result = await command<Entry>('/waitlist/' + w.id + '/' + operation, {
        action_id: w.action_id,
        role_id: roleID || undefined,
        confirm_conflict: confirm,
        version: w.version,
      })
      setMessage(
        operation === 'offer' && result.status === 'OFFERED'
          ? '邀约已发出，已为对方保留一席'
          : labels[result.status],
      )
      setSelected(undefined)
      if (token && operation === 'reconfirm') clear()
      refresh()
    })
  return (
    <>
      <Header
        title={id ? '管理候补' : '我的候补'}
        back={id ? base : '/me/applications'}
        right={
          id ? (
            <Link className="link-button" to={base}>
              返回招募
            </Link>
          ) : (
            <Link className="link-button" to="/me/applications">
              我的申请
            </Link>
          )
        }
      />
      <main className="page stack">
        {team.data && (
          <p className="banner">
            {team.data.title} · {team.data.remaining_count} 个空位 · {team.data.reserved_count} 席待确认
          </p>
        )}
        {id && (
          <p className="muted">
            {team.data?.join_mode === 'DIRECT'
              ? '系统会按登记顺序为候补保留席位。'
              : '发出补位邀约后保留一席，学生需在 30 分钟内且招募截止前确认。'}
          </p>
        )}
        {(focus || token) && (
          <button className="link-button accent" onClick={clear}>
            查看全部候补
          </button>
        )}
        {message && (
          <p className="banner" role="status">
            {message}
          </p>
        )}
        <Failure error={list.error || team.error} retry={refresh} />
        {list.loading && <Skeleton />}
        {list.data?.length === 0 && (
          <Empty
            title={token ? '这次邀约已失效' : '暂无候补记录'}
            text={id ? '学生可在名额已满时主动登记候补。' : '可从仍在招募但已满的队伍详情登记。'}
          />
        )}
        {list.data?.map((w) => {
          const direct = w.team?.join_mode === 'DIRECT'
          const offered = w.status === 'OFFERED'
          const remaining = timeLeft(deadline(w))
          const running = w.team && ['OPEN', 'FULL'].includes(w.team.status) && remaining > 0 && !list.error
          const active = ['WAITING', 'RECONFIRM', 'OFFERED'].includes(w.status) && remaining > 0
          return (
            <Section key={w.id} className="stack">
              <div className="spread">
                <h2>{id ? w.name || '候补同学' : w.team?.title || '招募暂不可见'}</h2>
                <span className="badge">{labels[w.status]}</span>
              </div>
              <small>
                登记于 {dateLabel(w.created_at, true)} {w.team && (direct ? '· 按顺序补位' : '· 队长挑选')}
              </small>
              {w.role?.trim() && <p>意向角色 · {w.role}</p>}
              {w.proposed_id && offered && (
                <strong>
                  本次补位岗位 · {w.team?.role_availability?.find((r) => r.id === w.proposed_id)?.name}
                </strong>
              )}
              {w.team && <RoleSummary team={w.team} />}
              {!!w.skills?.length && <p>技能 · {w.skills.join(' / ')}</p>}
              {w.team?.status === 'PAUSED' && active && <p>已暂停，恢复后保留原登记顺序。</p>}
              {w.status === 'WAITING' && (
                <p>{direct ? '当前顺位 · 第 ' + w.position + ' 位' : '等待队长选择'}</p>
              )}
              {offered && w.expires_at && <Countdown key={w.action_id} entry={w} remaining={remaining} />}
              {w.status === 'RECONFIRM' && <p>队伍条件已变更，重新确认后按原登记顺序参与补位。</p>}
              <div className="inline wrap">
                {id && w.can_offer && running && (
                  <button className="button primary" onClick={() => choose(w, 'offer')}>
                    发出补位邀约
                  </button>
                )}
                {!id && offered && running && (
                  <button className="button primary" onClick={() => choose(w, 'accept')}>
                    确认补位
                  </button>
                )}
                {!id && w.status === 'RECONFIRM' && running && (
                  <button className="button primary" onClick={() => choose(w, 'reconfirm')}>
                    重新确认意向
                  </button>
                )}
                {!id && active && (
                  <button className="button" onClick={() => choose(w, 'withdraw')}>
                    {offered ? '放弃名额' : '退出候补'}
                  </button>
                )}
                {!id && w.status === 'ACCEPTED' && w.team?.contact_mode === 'IN_APP' && (
                  <MemberLinks id={w.team.id} />
                )}
                {!id && w.team && (
                  <Link className="link-button" to={'/recruitments/' + w.team.id}>
                    {w.status === 'ACCEPTED' ? '进入队伍' : '查看招募'}
                  </Link>
                )}
              </div>
            </Section>
          )
        })}
        <Pager
          offset={offset}
          count={list.data?.length || 0}
          setOffset={(n) => setParams({ ...Object.fromEntries(params), offset: String(n) })}
        />
        {selected && (
          <Modal
            title={actions[selected.operation]}
            closeDisabled={act.busy}
            onClose={() => {
              setSelected(undefined)
              refresh()
            }}
          >
            <div className="stack">
              {changed && (
                <p role="alert" className="banner">
                  状态可能已变，请关闭后查看最新结果。
                  <button className="link-button" onClick={refresh}>
                    重试
                  </button>
                </p>
              )}
              {selected.entry.team?.role_availability &&
                ['offer', 'reconfirm'].includes(selected.operation) && (
                  <>
                    <RoleChoice
                      team={selected.entry.team}
                      selected={roleID}
                      update={setRoleID}
                      label={selected.operation === 'offer' ? '补位岗位' : '候补角色'}
                      availableOnly={selected.operation === 'offer'}
                    />
                    {selected.operation === 'offer' && roleID && selected.entry.role_id !== roleID && (
                      <small>与原意向不同，须本人确认后才能加入。</small>
                    )}
                  </>
                )}
              {selected.operation === 'accept' && selected.entry.role_id && selected.entry.team && (
                <>
                  <strong>
                    确认补位 · {selected.entry.proposed_id && selected.entry.role + ' → '}
                    {selected.entry.team.role_availability?.find((r) => r.id === roleID)?.name}
                  </strong>
                  <RoleSummary team={selected.entry.team} skills />
                </>
              )}
              {selected.operation === 'withdraw' ? (
                <p>退出后立即释放保留席位，重新登记将排到队尾。</p>
              ) : selected.operation === 'offer' ? (
                <p>为 {selected.entry.name} 保留一个名额，最长 30 分钟。</p>
              ) : (
                <Arrangement
                  entry={selected.entry}
                  accept={selected.operation === 'accept'}
                  submit={decide}
                  busy={act.busy || changed || (!!selected.entry.team?.role_availability && !roleID)}
                />
              )}
              <Failure error={act.error} />
              {['withdraw', 'offer'].includes(selected.operation) && (
                <button
                  className="button primary"
                  disabled={
                    act.busy ||
                    changed ||
                    (selected.operation === 'offer' && !!selected.entry.team?.role_availability && !roleID)
                  }
                  onClick={() => decide()}
                >
                  {selected.operation === 'offer' ? '确认发出' : '确认退出'}
                </button>
              )}
            </div>
          </Modal>
        )}
      </main>
    </>
  )
}

function Arrangement({
  entry,
  accept,
  submit,
  busy,
}: {
  entry: Entry
  accept: boolean
  submit: (confirm: boolean) => void
  busy: boolean
}) {
  const info = useResource<Recruitment>('/recruitments/' + entry.team?.id, student, 10000)
  const r = info.data
  return (
    <>
      <Failure error={info.error} retry={info.reload} />
      {info.loading && <Skeleton />}
      {r && (
        <>
          <h3>{r.title}</h3>
          {r.sessions?.length ? (
            r.sessions.map((slot) => (
              <p key={slot.id}>
                {slotLabel(slot, true)} · {slot.location_type === 'ONLINE' ? '线上' : '线下'} ·{' '}
                {slot.location}
              </p>
            ))
          ) : (
            <p>
              {timeLabel(r)} · {r.location}
            </p>
          )}
          <p>
            {feeNames[r.fee_type]} {r.fee_note} {r.requirements}
          </p>
          {r.capabilities.wait_id !== entry.id ? (
            <p className="banner">候补状态已变化，请关闭后刷新。</p>
          ) : accept ? (
            <Conflicts team={r.id}>
              {(ready, confirm) => (
                <button
                  className="button primary"
                  disabled={busy || !!info.error || !ready}
                  onClick={() => submit(confirm)}
                >
                  确认并入队
                </button>
              )}
            </Conflicts>
          ) : (
            <button className="button primary" disabled={busy || !!info.error} onClick={() => submit(false)}>
              愿意继续候补
            </button>
          )}
        </>
      )}
    </>
  )
}
