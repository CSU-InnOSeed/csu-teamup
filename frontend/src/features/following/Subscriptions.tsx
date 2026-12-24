import { useState } from 'react'
import { Link, useSearchParams, useLocation } from 'react-router'
import { query, student } from '../../shared/api'
import { useResource, useEntries, useAction, useCommand } from '../../shared/hooks'
import { type Entry, type Me } from '../../shared/model'
import { Header, Section } from '../../shared/ui/Layout'
import { Failure, Skeleton, Empty } from '../../shared/ui/Feedback'
import { Modal } from '../../shared/ui/Modal'
import { Pager } from '../../shared/ui/Pager'
import { FilterSummary, SubscriptionEditor } from './SubscriptionEditor'
import { type Sub, discoverPath, payload, isDate, shanghaiDay } from './filters'

export default function Subscriptions({ me }: { me?: Me }) {
  const [params, setParams] = useSearchParams()
  const focus = params.get('focus') || ''
  const offset = Number(params.get('offset')) || 0
  const here = useLocation()
  const list = useResource<Sub[]>(query('/me/subscriptions', { focus, offset }), student, 30000)
  const cities = useEntries(list.data?.some((s) => s.city_id) ? '/cities' : null)
  const school = me?.verification.identity?.school_id
  const campuses = useResource<Entry[]>(school ? '/schools/' + school + '/campuses' : null)
  const command = useCommand()
  const act = useAction()
  const [edit, setEdit] = useState<Sub>()
  const [remove, setRemove] = useState<Sub>()
  function toggle(sub: Sub, del = false) {
    void act.run(async () => {
      await command(
        '/me/subscriptions/' + sub.id,
        del
          ? { version: sub.version }
          : { ...payload(sub), version: sub.version, name: sub.name, paused: !sub.paused },
        del ? 'DELETE' : 'PATCH',
      )
      if (del) {
        setRemove(undefined)
        if (focus || (offset > 0 && list.data?.length === 1)) setParams({})
      }
      list.reload()
    })
  }
  return (
    <>
      <Header
        title="我的订阅"
        back="/me"
        right={
          <Link to="/" className="link-button accent">
            去发现
          </Link>
        }
      />
      <main className="page stack">
        {focus && (
          <div className="spread">
            <p role="status">{here.state?.info}</p>
            <button className="link-button" onClick={() => setParams({})}>
              全部订阅
            </button>
          </div>
        )}
        <p className="muted">
          暂停期间不发消息，恢复后只提醒新发布的招募。
          <Link to="/me/settings" className="link-button accent">
            设置邮件提醒
          </Link>
        </p>
        <Failure error={list.error || (!remove ? act.error : undefined)} retry={list.reload} />
        {list.loading && <Skeleton />}
        {list.data?.length === 0 && (
          <Empty title="暂无订阅" text="在发现页设置条件后，点击「订阅此类招募」。" />
        )}
        {list.data?.map((sub) => (
          <Section className="stack" key={sub.id}>
            <div className="spread">
              <h2>{sub.name}</h2>
              <span className="badge">
                {sub.needs_update
                  ? isDate(sub.time) && sub.time < shanghaiDay()
                    ? '日期已过，请更新'
                    : '条件需更新'
                  : sub.paused
                    ? '已暂停'
                    : '订阅中'}
              </span>
            </div>
            <FilterSummary filters={sub} campuses={campuses.data} cities={cities.data} />
            <div className="inline wrap">
              {!sub.needs_update && (
                <Link to={discoverPath(sub)} className="button">
                  打开发现页
                </Link>
              )}
              <button className="button" onClick={() => setEdit(sub)}>
                修改条件
              </button>
              <button
                className="button"
                disabled={act.busy || (sub.needs_update && sub.paused)}
                onClick={() => toggle(sub)}
              >
                {sub.paused ? '恢复订阅' : '暂停订阅'}
              </button>
              <button
                className="link-button danger"
                onClick={() => {
                  act.clear()
                  setRemove(sub)
                }}
              >
                删除订阅
              </button>
            </div>
          </Section>
        ))}
        <Pager
          count={list.data?.length || 0}
          offset={offset}
          setOffset={(n) => setParams({ offset: String(n) })}
        />
        {edit && (
          <SubscriptionEditor
            initial={edit}
            sub={edit}
            me={me}
            done={list.reload}
            onClose={() => setEdit(undefined)}
          />
        )}
        {remove && (
          <Modal title="删除订阅" closeDisabled={act.busy} onClose={() => setRemove(undefined)}>
            <div className="stack">
              <p>确认删除「{remove.name}」吗？将不再根据此条件发送新招募提醒。</p>
              <Failure error={act.error} />
              <button className="button danger" disabled={act.busy} onClick={() => toggle(remove, true)}>
                确认删除
              </button>
            </div>
          </Modal>
        )}
      </main>
    </>
  )
}
