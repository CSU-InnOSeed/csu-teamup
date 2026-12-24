import { useState } from 'react'
import { Link } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import { dateLabel, statusNames, type TeamSummary } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Header, Section } from '../../shared/ui/Layout'
import { Pager } from '../../shared/ui/Pager'
import { Segments } from '../../shared/ui/Segments'

const settings = { deadline_enabled: '即将截止', low_enabled: '最后一席', open_enabled: '重新开放' }
type Item = Record<keyof typeof settings, boolean> & {
  team?: TeamSummary
  recruitment_id: string
  version: number
  created_at: string
}
export default function Favorites() {
  const [scope, setScope] = useState('all')
  const [offset, setOffset] = useState(0)
  const action = useAction()
  const command = useCommand()
  const items = useResource<Item[]>(query('/me/favorites', { open: scope, offset }), student, 30000)
  function change(item: Item, key?: keyof typeof settings) {
    void action.run(async () => {
      const path = '/me/favorites/' + item.recruitment_id
      if (key) {
        const { deadline_enabled, open_enabled, low_enabled, version } = item
        await command(
          path,
          { version, deadline_enabled, open_enabled, low_enabled, [key]: !item[key] },
          'PATCH',
        )
      } else {
        await command(path, {}, 'DELETE')
        if (offset > 0 && items.data?.length === 1) setOffset(offset - 20)
      }
      items.reload()
    })
  }
  return (
    <>
      <Header
        title="我的收藏"
        back="/me"
        right={
          <Link to="/me/subscriptions" className="link-button">
            我的订阅
          </Link>
        }
      />
      <main className="page stack">
        <Segments
          label="收藏筛选"
          options={[
            ['all', '全部收藏'],
            ['1', '仍可加入'],
          ]}
          value={scope}
          onChange={(v) => {
            setScope(v)
            setOffset(0)
          }}
        />
        <p className="muted">
          默认发送站内提醒，名额变化每天最多一次。
          <Link className="link-button accent" to="/me/settings">
            设置邮件提醒
          </Link>
        </p>
        <Failure error={action.error || items.error} retry={items.reload} />
        {items.loading && <Skeleton />}
        {items.data?.length === 0 && (
          <Empty
            title={scope === '1' ? '暂无可加入的收藏' : '还没有收藏'}
            action={
              <Link className="button" to="/">
                去发现
              </Link>
            }
          />
        )}
        {items.data?.map((item) => {
          const team = item.team
          return (
            <Section className="stack" key={item.recruitment_id}>
              <div className="spread">
                <h2>{team?.title || '招募已不可见'}</h2>
                {team && <span className="badge">{statusNames[team.status] || team.status}</span>}
              </div>
              {team && (
                <>
                  <p>
                    已确认 {team.confirmed_count}/{team.capacity} 人 ·{' '}
                    {team.reserved_count > 0 && team.reserved_count + ' 席待确认 · '}余 {team.remaining_count}{' '}
                    席
                  </p>
                  <small>招募截止 {dateLabel(team.deadline, true)}</small>
                  <div className="inline wrap" role="group" aria-label="收藏提醒">
                    {(Object.keys(settings) as (keyof typeof settings)[]).map((k) => (
                      <label className="inline" key={k}>
                        <input
                          type="checkbox"
                          checked={item[k]}
                          disabled={action.busy}
                          onChange={() => change(item, k)}
                        />
                        {settings[k]}
                      </label>
                    ))}
                  </div>
                </>
              )}
              <div className="spread">
                {team && (
                  <Link to={'/recruitments/' + item.recruitment_id} className="button primary">
                    查看招募
                  </Link>
                )}
                <button className="link-button" disabled={action.busy} onClick={() => change(item)}>
                  取消收藏
                </button>
              </div>
            </Section>
          )
        })}
        <Pager offset={offset} count={items.data?.length || 0} setOffset={setOffset} />
      </main>
    </>
  )
}
