import { PublishDate } from '../publish/PublishDate'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import { slotLabel } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Header, Section } from '../../shared/ui/Layout'
import { Icon } from '../../shared/ui/Icon'
import { Modal } from '../../shared/ui/Modal'
import { Segments } from '../../shared/ui/Segments'
import { toInputDate } from '../publish/form'
import { place, responses, type Feed, type Occurrence, type Team } from './model'
import { OccurrenceDetail } from './OccurrenceDetail'
import './calendar.css'

function ReminderOptions({ close }: { close: () => void }) {
  const path = '/me/calendar-preferences'
  const prefs = useResource<{ day: boolean; short: boolean; version: number }>(path)
  const p = prefs.data
  const action = useAction()
  const command = useCommand()
  return (
    <Modal title="开始前提醒" onClose={close} closeDisabled={action.busy}>
      <div className="stack">
        <p>按北京时间发送站内提醒。请假后暂停本场提醒，已过的提醒不补发。</p>
        <Failure error={prefs.error} retry={prefs.reload} />
        {prefs.loading && <Skeleton count={1} />}
        {p && (
          <form
            className="stack"
            key={p.version}
            onSubmit={(e) => {
              e.preventDefault()
              const values = new FormData(e.currentTarget)
              void action.run(async () => {
                await command(
                  path,
                  { version: p.version, day: values.has('day'), short: values.has('short') },
                  'PUT',
                )
                close()
              })
            }}
          >
            <label className="inline">
              <input type="checkbox" name="day" defaultChecked={p.day} />
              提前 24 小时
            </label>
            <label className="inline">
              <input type="checkbox" name="short" defaultChecked={p.short} />
              提前 2 小时
            </label>
            <small>需要邮件提醒时，请在「账号与隐私」中打开活动开始邮件。</small>
            <Failure error={action.error} retry={prefs.reload} />
            <button disabled={action.busy} className="button primary">
              保存提醒设置
            </button>
          </form>
        )}
      </div>
    </Modal>
  )
}

function Undated({ team }: { team: Team }) {
  const link = '/recruitments/' + team.id
  const cancelled = team.activity_status === 'CANCELLED'
  return (
    <Section className="stack">
      <div className="spread">
        <Link to={link}>
          <strong>{team.title}</strong>
        </Link>
        <span className="badge">{cancelled ? '已取消' : '时间待定'}</span>
      </div>
      <p>
        {team.time_note} · {place(team)}
      </p>
      {team.owner && !cancelled ? (
        <Link to={link + '/edit'} className="button">
          补全活动时间
        </Link>
      ) : (
        <Link to={link} className="link-button">
          查看队伍
        </Link>
      )}
    </Section>
  )
}

function Dated({ items, today, path }: { items: Occurrence[]; today: string; path: string }) {
  const groups = new Map<string, Occurrence[]>()
  for (const item of items) {
    const day = toInputDate(item.start_at).slice(0, 10)
    const list = groups.get(day) || []
    list.push(item)
    groups.set(day, list)
  }
  return [...groups].map(([day, group]) => (
    <Section className="calendar-day" key={day}>
      <h2>
        {day === today ? '今天 · ' : ''}
        {day} · 周{'日一二三四五六'[new Date(day + 'T00:00:00Z').getUTCDay()]}
      </h2>
      {group.map((o) => (
        <Link
          className="calendar-row"
          key={o.id}
          to={path + (path.includes('?') ? '&' : '?') + 'focus=' + o.id}
        >
          <span className="calendar-entry">
            <time dateTime={o.start_at}>{slotLabel(o)}</time>
            <strong>{o.team.title}</strong>
            <small>
              {place(o.team)}
              {o.team.owner ? ' · 我负责' : ''}
            </small>
          </span>
          <span
            className={
              'badge ' +
              (o.status === 'CANCELLED'
                ? ''
                : o.response === 'GOING'
                  ? 'green'
                  : o.response === 'LEAVE'
                    ? 'orange'
                    : 'blue')
            }
          >
            {o.status === 'CANCELLED' ? '已取消' : responses[o.response]}
          </span>
          <Icon name="chevron" size={16} />
        </Link>
      ))}
    </Section>
  ))
}

export default function Calendar() {
  const [params, setParams] = useSearchParams()
  const [options, setOptions] = useState(false)
  const date = params.get('date') || ''
  const team_id = params.get('team_id') || ''
  const focus = params.get('focus')
  const path = query('/me/calendar', { team_id, date })
  const list = useResource<Feed>(focus ? null : path, student, 20000)
  const feed = list.data
  if (focus) return <OccurrenceDetail key={focus} id={focus} back={path} />
  return (
    <>
      <Header
        title={team_id ? '队伍日程' : '我的日程'}
        back={team_id ? '/recruitments/' + team_id : '/me'}
        right={
          <button className="link-button accent" onClick={() => setOptions(true)}>
            提醒设置
          </button>
        }
      />
      <main className="page stack">
        <Section className="stack">
          <div className="spread">
            <strong className="inline">
              <Icon name="calendar" size={18} />
              北京时间
            </strong>
            {team_id && (
              <Link className="link-button" to="/me/calendar">
                全部队伍
              </Link>
            )}
          </div>
          <Segments
            label="日程范围"
            value={date ? 'date' : 'all'}
            options={[
              ['all', '近期日程'],
              ['date', '按日查看'],
            ]}
            onChange={(v) =>
              setParams(
                v === 'date'
                  ? {
                      team_id,
                      date: date || feed?.today || toInputDate(new Date().toISOString()).slice(0, 10),
                    }
                  : { team_id },
              )
            }
          />
          {date && (
            <PublishDate
              label="选择日期"
              dateOnly
              value={date}
              onChange={(next) => setParams(next ? { team_id, date: next } : { team_id }, { replace: true })}
            />
          )}
        </Section>
        <Failure error={list.error} retry={list.reload} />
        {list.loading && <Skeleton />}
        {feed && (
          <>
            {feed.items.length ? (
              <Dated items={feed.items} today={feed.today} path={path} />
            ) : (
              !feed.undated.length && (
                <Empty
                  icon="calendar"
                  title={date ? '这一天没有活动' : '暂时没有日程'}
                  text="加入队伍后，已确定时间的场次会出现在这里。"
                />
              )
            )}
            {feed.undated.length > 0 && (
              <>
                <h2 className="group-label">时间待定 · {feed.undated.length}</h2>
                <small>队长补全时间后才会提醒和检查冲突。</small>
                {feed.undated.map((team) => (
                  <Undated key={team.id} team={team} />
                ))}
              </>
            )}
          </>
        )}
        {options && <ReminderOptions close={() => setOptions(false)} />}
      </main>
    </>
  )
}
