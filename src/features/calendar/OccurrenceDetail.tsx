import { useState } from 'react'
import { Link } from 'react-router'
import { student } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import { slotLabel } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Header, Section } from '../../shared/ui/Layout'
import { Modal } from '../../shared/ui/Modal'
import { toApiDate, toInputDate } from '../publish/form'
import { place, responses, type Detail, type ResponseKind } from './model'
import { PlaceChange } from './PlaceChange'

function Change({
  snapshot: o,
  cancel,
  close,
  changed,
}: {
  snapshot: Detail
  cancel: boolean
  close: () => void
  changed: () => void
}) {
  const [scope, setScope] = useState('ONE')
  const weekly = o.team.time_type === 'WEEKLY'
  const action = useAction()
  const command = useCommand()
  const verb = cancel ? '取消' : '改期'
  const whole = cancel && !weekly
  return (
    <Modal title={whole ? '取消整项活动' : verb + '场次'} onClose={close} closeDisabled={action.busy}>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          const values = new FormData(e.currentTarget)
          void action.run(async () => {
            const start = toApiDate(String(values.get('start') || ''))
            const end = toApiDate(String(values.get('end') || ''))
            if (!cancel && (!start || !end || start >= end || Date.parse(start) <= Date.now()))
              throw new Error('请选择未来的开始和结束时间，结束须晚于开始。')
            if (
              !cancel &&
              start === new Date(o.start_at).toISOString() &&
              end === new Date(o.end_at).toISOString() &&
              scope === 'ONE'
            )
              throw new Error('请先选择新的活动时间。')
            await command('/occurrences/' + o.id + (cancel ? '/cancel' : '/reschedule'), {
              confirm: true,
              scope,
              team_version: o.team.version,
              version: o.version,
              ...(!cancel && { start_at: start, end_at: end }),
            })
            changed()
          })
        }}
      >
        <strong>{o.team.title}</strong>
        <p>原时间 · {slotLabel(o, true)}</p>
        {weekly && (
          <Field label="生效范围">
            <select value={scope} onChange={(e) => setScope(e.target.value)}>
              <option value="ONE">仅本次</option>
              <option value="FUTURE">本次及后续所有场次</option>
            </select>
          </Field>
        )}
        {!cancel && (
          <>
            <Field label="新开始时间（北京时间）">
              <input type="datetime-local" name="start" required defaultValue={toInputDate(o.start_at)} />
            </Field>
            <Field label="新结束时间（北京时间）">
              <input type="datetime-local" name="end" required defaultValue={toInputDate(o.end_at)} />
            </Field>
            {scope === 'FUTURE' && <small>从本场起每周顺延，保留已取消的场次。</small>}
          </>
        )}
        <p className="banner">
          {whole
            ? '将取消活动并停止招募。'
            : cancel
              ? '所选场次将标记已取消，不再发送开始提醒。'
              : '改期后，受影响的成员需重新确认出席，并重新导出日历。'}
          将通知当前成员。待审申请、邀请与候补需按新安排确认，原请假保留。
          {weekly && '若末场提前，招募最晚在末场结束时截止。取消全部剩余场次会停止招募并结束待审申请与候补。'}
        </p>
        <Failure error={action.error} />
        <button className={'button ' + (cancel ? 'danger' : 'primary')} disabled={action.busy}>
          {whole ? '确认取消活动' : '确认' + verb + (scope === 'ONE' ? '本场' : '本场及后续')}
        </button>
      </form>
    </Modal>
  )
}

function Roster({ detail: o }: { detail: Detail }) {
  return (
    <Section title="本场出席清单" className="stack">
      {(Object.keys(responses) as ResponseKind[]).map((key) => {
        const people = o.roster?.filter((person) => person.response === key) || []
        return (
          <div key={key}>
            <strong>
              {responses[key]} {people.length} 人
            </strong>
            {people.length > 0 && (
              <p>{people.map((p) => p.nickname + (p.reconfirm ? '（需重新确认）' : '')).join('、')}</p>
            )}
            {people.some((p) => p.reconfirm) && (
              <small>其中 {people.filter((p) => p.reconfirm).length} 人需重新确认</small>
            )}
          </div>
        )
      })}
      <small>平台外 {o.external_count} 人 · 不计入出席统计</small>
    </Section>
  )
}

export function OccurrenceDetail({ id, back }: { id: string; back: string }) {
  const path = '/occurrences/' + id
  const info = useResource<Detail>(path, student, 15000)
  const command = useCommand()
  const action = useAction()
  const [decision, setDecision] = useState<{
    kind: 'cancel' | 'reschedule' | 'leave' | 'place'
    snapshot: Detail
  }>()
  const o = info.data
  const cancelled = o?.status === 'CANCELLED'
  function changed() {
    setDecision(undefined)
    info.reload()
  }
  function respond(response: ResponseKind, version: number) {
    void action.run(async () => {
      await command(path + '/attendance', { version, response })
      changed()
    })
  }
  function download(all: boolean) {
    void action.run(async () => {
      const url = URL.createObjectURL(await student.blob(path + '/export' + (all ? '?remaining=1' : '')))
      const link = document.createElement('a')
      link.href = url
      link.download = 'luban-' + (all ? 'series-' : '') + id + '.ics'
      link.click()
      window.setTimeout(() => URL.revokeObjectURL(url), 30000)
    })
  }
  return (
    <>
      <Header
        title="场次详情"
        back={back}
        right={
          <button className="link-button" onClick={info.reload}>
            刷新
          </button>
        }
      />
      <main className="page stack">
        <Failure error={info.error} retry={info.reload} />
        {info.loading && <Skeleton />}
        {!decision && <Failure error={action.error} retry={info.reload} />}
        {o && (
          <>
            <Section className="stack">
              <div className="spread">
                <h2>{o.team.title}</h2>
                <span className="badge">{cancelled ? '已取消' : responses[o.response]}</span>
              </div>
              <strong>{slotLabel(o, true)}</strong>
              <p>{place(o.team)} · 北京时间</p>
              {o.previous_location && !cancelled && (
                <p className="banner">
                  地点已从 {o.previous_location} 改至 {place(o.team)}。{o.reconfirm && '请重新确认本场出席。'}
                </p>
              )}
              {o.reconfirm && !o.previous_location && !cancelled && (
                <p className="banner">时间已变化，请重新确认本场出席。</p>
              )}
              {o.meeting_note && <p>成员集合说明 · {o.meeting_note}</p>}
              <Link className="link-button accent" to={'/recruitments/' + o.team.id}>
                查看队伍
              </Link>
              {o.editable ? (
                <div className="inline wrap">
                  <button
                    className="button primary"
                    disabled={action.busy || o.response === 'GOING'}
                    onClick={() => respond('GOING', o.version)}
                  >
                    确认参加
                  </button>
                  {o.response !== 'LEAVE' ? (
                    <button
                      className="button"
                      disabled={action.busy}
                      onClick={() => {
                        action.clear()
                        setDecision({ kind: 'leave', snapshot: o })
                      }}
                    >
                      本次请假
                    </button>
                  ) : (
                    <button
                      className="button"
                      disabled={action.busy}
                      onClick={() => respond('PENDING', o.version)}
                    >
                      撤销请假
                    </button>
                  )}
                  {o.response === 'GOING' && (
                    <button
                      className="link-button"
                      disabled={action.busy}
                      onClick={() => respond('PENDING', o.version)}
                    >
                      撤销确认
                    </button>
                  )}
                </div>
              ) : (
                <small>{cancelled ? '本场已取消，提醒已停止。' : '活动已开始，出席状态不可修改。'}</small>
              )}
              {o.response === 'LEAVE' && o.editable && (
                <small>已暂停本场提醒。撤销请假后，仅恢复尚未到点的提醒。</small>
              )}
            </Section>
            {o.team.owner && !cancelled && <Roster detail={o} />}
            {o.team.owner && o.editable && (
              <Section title="安排变更" className="stack">
                <div className="inline wrap">
                  <button className="button" onClick={() => setDecision({ kind: 'place', snapshot: o })}>
                    更换地点
                  </button>
                  <button className="button" onClick={() => setDecision({ kind: 'reschedule', snapshot: o })}>
                    调整时间
                  </button>
                  <button className="button" onClick={() => setDecision({ kind: 'cancel', snapshot: o })}>
                    {o.team.time_type === 'WEEKLY' ? '取消场次' : '取消活动'}
                  </button>
                </div>
                {o.team.time_type === 'WEEKLY' && <small>如需取消整项活动，请从队伍详情管理招募。</small>}
              </Section>
            )}
            {!cancelled && (
              <Section className="stack" title="导出到系统日历">
                <small>下载的 .ics 文件是当前快照。换地点或改期后请重新导出，取消后请从系统日历移除。</small>
                <div className="inline wrap">
                  <button className="button" disabled={action.busy} onClick={() => download(false)}>
                    导出本场
                  </button>
                  {o.team.time_type === 'WEEKLY' && o.editable && (
                    <button className="button" disabled={action.busy} onClick={() => download(true)}>
                      导出剩余场次
                    </button>
                  )}
                </div>
              </Section>
            )}
            {decision &&
              (decision.kind === 'place' ? (
                <PlaceChange
                  snapshot={decision.snapshot}
                  close={() => setDecision(undefined)}
                  changed={changed}
                />
              ) : decision.kind === 'leave' ? (
                <Modal title="本次请假" onClose={() => setDecision(undefined)} closeDisabled={action.busy}>
                  <div className="stack">
                    <p>{slotLabel(decision.snapshot, true)}</p>
                    <p>仅本次请假，不会退出队伍，也不会释放名额或触发候补。</p>
                    <Failure error={action.error} />
                    <button
                      className="button primary"
                      disabled={action.busy}
                      onClick={() => respond('LEAVE', decision.snapshot.version)}
                    >
                      确认请假
                    </button>
                  </div>
                </Modal>
              ) : (
                <Change
                  snapshot={decision.snapshot}
                  cancel={decision.kind === 'cancel'}
                  close={() => setDecision(undefined)}
                  changed={changed}
                />
              ))}
          </>
        )}
      </main>
    </>
  )
}
