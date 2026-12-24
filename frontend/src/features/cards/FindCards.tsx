import { useContext, useState } from 'react'
import { Link } from 'react-router'
import { query, student } from '../../shared/api'
import { Categories } from '../../shared/categories'
import { loginPath } from '../../shared/navigation'
import { useAction, useResource, useSession } from '../../shared/hooks'
import { categoryNames, type Me } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Icon } from '../../shared/ui/Icon'
import { Pager } from '../../shared/ui/Pager'
import { CardPreview, type PublicCard, type SavedCard } from './CardPreview'

const keys = ['q', 'category', 'skill', 'role', 'college', 'grade', 'hours']
const cardFields = ['categories', 'project', 'role', 'skills', 'hours', 'goal', 'intro', 'college', 'grade'] as const
export default function FindCards({
  me,
  params,
  update,
}: {
  me?: Me
  params: URLSearchParams
  update: (values: Record<string, string>) => void
}) {
  const categories = useContext(Categories)
  const signedIn = useSession()
  const values = Object.fromEntries(keys.map((k) => [k, params.get('card_' + k) || '']))
  const offset = Number(params.get('card_offset')) || 0
  const path = query('/team-cards', { ...values, offset })
  const verified = Boolean(me?.verification.verified)
  const rows = useResource<PublicCard[]>(verified ? path : null, student, 30000)
  const owned = useResource<SavedCard>(verified ? '/me/card' : null, student, 30000)
  const action = useAction()
  const [changed, setChanged] = useState<{ source: SavedCard; value: SavedCard }>()
  const raw = changed && changed.source === owned.data ? changed.value : owned.data
  const card =
    raw &&
    (raw.enabled ||
      raw.project ||
      raw.role ||
      raw.categories?.length ||
      raw.skills?.length ||
      raw.intro ||
      raw.goal ||
      raw.hours > 0 ||
      raw.college ||
      raw.grade)
      ? raw
      : undefined
  function apply(form?: FormData) {
    update({
      ...Object.fromEntries(keys.map((k) => ['card_' + k, String(form?.get(k) || '').trim()])),
      card_offset: '',
    })
  }
  function toggle() {
    if (!card || !owned.data) return
    const source = owned.data
    const current = card
    void action.run(async () => {
      const result = await student.getJson<SavedCard>('/me/card', {
        method: 'PUT',
        body: {
          action: current.enabled ? 'CLOSE' : 'PUBLISH',
          version: current.version,
          scope: current.scope,
          ...Object.fromEntries(
            cardFields.map((key) => [
              key,
              current[key] ?? (key === 'categories' || key === 'skills' ? [] : ''),
            ]),
          ),
        },
      })
      setChanged({ source, value: result })
      owned.reload()
    })
  }
  const field = (name: string, label: string) => (
    <Field label={label}>
      <input name={name} defaultValue={values[name]} maxLength={60} />
    </Field>
  )
  const cardCategories = (card?.categories || []).map(
    (code) => categories.find((c) => c.code === code)?.name || categoryNames[code] || code,
  )
  const cardMeta = card
    ? [
        card.hours > 0 ? '每周 ' + card.hours + ' 小时' : '',
        [card.college, card.grade].filter(Boolean).join(' · '),
        card.enabled ? (card.scope === 'CITY' ? '同城可见' : '本校可见') : '仅自己可见',
      ].filter(Boolean)
    : []
  return (
    <main className="page tab-page stack">
      <div className="cards-head">
        <p className="muted">只展示同学主动开启的名片</p>
      </div>
      {!me?.verification.verified ? (
        <Empty
          title="校园认证后可找搭子"
          text="可以先准备你的组队名片。"
          action={
            <Link to={signedIn ? '/me/verification' : loginPath('/?' + params)} className="button primary">
              {signedIn ? '去认证' : '登录后认证'}
            </Link>
          }
        />
      ) : (
        <div className={'cards-layout' + (card ? ' has-side' : '')}>
          <form
            className="panel stack card-filter-panel"
            key={path}
            onSubmit={(e) => {
              e.preventDefault()
              apply(new FormData(e.currentTarget))
            }}
          >
            <div className="card-filters">
              {field('q', '搜索队友或项目')}
              <Field label="意向分类">
                <select name="category" defaultValue={values.category}>
                  <option value="">全部分类</option>
                  {categories
                    .filter((c) => c.enabled)
                    .map((c) => (
                      <option key={c.code} value={c.code}>
                        {c.name}
                      </option>
                    ))}
                </select>
              </Field>
              {field('skill', '技能')}
              {field('role', '角色')}
              {field('college', '学院')}
              {field('grade', '年级')}
              <Field label="每周至少投入（小时）">
                <input name="hours" type="number" min={1} max={168} defaultValue={values.hours} />
              </Field>
            </div>
            <div className="card-filter-actions">
              <button type="button" className="link-button" onClick={() => apply()}>
                清空条件
              </button>
              <button className="button primary">筛选队友</button>
            </div>
          </form>
          {card && (
            <aside className={'cards-side panel ' + (card.enabled ? 'is-on' : 'is-off')} aria-label="我的名片">
              <div className="cards-side-info">
                <h2>我的名片</h2>
                <div className="cards-side-summary">
                  {!!cardCategories.length && (
                    <div className="inline wrap cards-side-tags">
                      {cardCategories.map((name) => (
                        <span className="badge" key={name}>
                          {name}
                        </span>
                      ))}
                    </div>
                  )}
                  {(card.project || card.role) && (
                    <strong>{[card.project, card.role].filter(Boolean).join(' · ')}</strong>
                  )}
                  {!!card.skills?.length && <p>{card.skills.join(' / ')}</p>}
                  {!!cardMeta.length && <small>{cardMeta.join(' · ')}</small>}
                </div>
              </div>
              <div className="cards-side-actions">
                <button
                  type="button"
                  className={'button' + (card.enabled ? '' : ' primary')}
                  disabled={action.busy}
                  aria-busy={action.busy}
                  onClick={toggle}
                >
                  <Icon name={card.enabled ? 'eye-off' : 'eye'} size={16} />
                  {action.busy ? '处理中…' : card.enabled ? '隐藏' : '展示'}
                </button>
                <Link className="button warn" to="/me/card">
                  <Icon name="edit" size={16} />
                  修改
                </Link>
              </div>
              {action.error && <Failure error={action.error} retry={toggle} />}
            </aside>
          )}
          <div className="cards-results">
            <Failure error={rows.error} retry={rows.reload} />
            {rows.loading && <Skeleton />}
            {rows.data?.length === 0 && (
              <Empty title="没有符合条件的队友" text="试试减少筛选条件，或稍后再来。" />
            )}
            <div className="card-list">
              {rows.data?.map((item) => (
                <Link
                  className="panel card-item"
                  key={item.user_id}
                  to={'/team-cards/' + item.user_id}
                  state={{ from: '/?' + params }}
                >
                  <CardPreview card={item} compact />
                  <span className="button card-open">
                    查看名片
                    <Icon name="chevron" size={16} />
                  </span>
                </Link>
              ))}
            </div>
            <Pager
              offset={offset}
              count={rows.data?.length || 0}
              setOffset={(next) => update({ card_offset: String(next) })}
            />
          </div>
        </div>
      )}
    </main>
  )
}
