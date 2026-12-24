import { useState, useContext } from 'react'
import { Link } from 'react-router'
import { student } from '../../shared/api'
import { Categories } from '../../shared/categories'
import { useAction, useResource, useEntries } from '../../shared/hooks'
import { dateLabel, type Me } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Header, Section } from '../../shared/ui/Layout'
import { Modal } from '../../shared/ui/Modal'
import { CardPreview, type CardFields, type SavedCard } from './CardPreview'

const path = '/me/card'
const split = (text: string) =>
  Array.from(
    new Set(
      text
        .split(/[,，、]/)
        .map((x) => x.trim())
        .filter(Boolean),
    ),
  )

export default function MyCard({ me }: { me?: Me }) {
  const card = useResource<SavedCard>(path)
  return (
    <>
      <Header
        title="组队名片"
        back="/me"
        right={
          <Link to="/?category=COMPETITION&seeking=true" className="link-button">
            竞赛求组队
          </Link>
        }
      />
      <main className="page stack">
        <Failure error={card.error} retry={card.reload} />
        {(card.loading || !me) && <Skeleton />}
        {card.data && me && <Editor key={me.account.id} me={me} initial={card.data} reload={card.reload} />}
      </main>
    </>
  )
}

function Editor({ initial, me, reload }: { initial: SavedCard; me: Me; reload: () => void }) {
  const categories = useContext(Categories)
  const schools = useEntries(me.verification.verified ? '/schools' : null)
  const [saved, setSaved] = useState(initial)
  const [data, setData] = useState(initial)
  const [skills, setSkills] = useState(initial.skills?.join('，') || '')
  const [preview, setPreview] = useState('')
  const [expires, setExpires] = useState('')
  const [message, setMessage] = useState('')
  const action = useAction()
  const verified = me.verification.verified
  const scope = data.scope === 'CITY' ? '同城已认证学生' : '本校已认证学生'
  const school = schools.data?.find((s) => s.id === me.verification.identity?.school_id)?.name || ''
  const fields: CardFields = {
    categories: data.categories || [],
    project: data.project,
    role: data.role,
    skills: split(skills),
    hours: data.hours,
    goal: data.goal,
    intro: data.intro,
    college: data.college,
    grade: data.grade,
  }
  function write(operation: string) {
    void action.run(async () => {
      const result = await student.getJson<SavedCard>(path, {
        method: 'PUT',
        body: { action: operation, version: saved.version, scope: data.scope, ...fields },
      })
      setSaved(result)
      setData(result)
      setSkills(result.skills?.join('，') || '')
      setPreview('')
      setMessage(
        result.enabled
          ? '已发布，' + scope + '可见，至 ' + dateLabel(result.expires_at)
          : operation === 'CLOSE'
            ? '名片已关闭，通过名片发出的未决邀请已失效'
            : '草稿已保存，仅自己可见',
      )
      reload()
    })
  }
  const field = (name: 'project' | 'role' | 'grade' | 'college' | 'goal', label: string, max: number) => (
    <Field label={label}>
      <input
        maxLength={max}
        value={data[name]}
        onChange={(e) => setData({ ...data, [name]: e.target.value })}
      />
    </Field>
  )
  return (
    <>
      <Section className="stack">
        <div className="spread">
          <strong>
            {saved.enabled
              ? '已开启 · ' + (saved.scope === 'CITY' ? '同城' : '本校') + '已认证学生可见'
              : '名片已关闭'}
          </strong>
          {saved.enabled && (
            <button
              className="link-button danger"
              onClick={() => {
                action.clear()
                setPreview('CLOSE')
              }}
            >
              关闭名片
            </button>
          )}
        </div>
        {saved.enabled ? (
          <small>有效期至 {dateLabel(saved.expires_at, true)}，到期自动隐藏。</small>
        ) : (
          <p className="muted">保存草稿后仅自己可见。开启后，可以在个人求组队帖中关联名片，向可见范围内的同学展示。</p>
        )}
      </Section>
      <Section className="stack card-intentions" title="我想参加">
        <p className="muted">至少选择一个分类，填写项目或角色。请勿填写真实姓名、学号和联系方式。</p>
        <div className="quick-filters" role="group" aria-label="意向分类">
          {categories
            .filter((c) => c.enabled)
            .map((c) => {
              const selected = (data.categories || []).includes(c.code)
              return (
                <button
                  key={c.code}
                  aria-pressed={selected}
                  onClick={() =>
                    setData({
                      ...data,
                      categories: selected
                        ? data.categories!.filter((x) => x !== c.code)
                        : [...(data.categories || []), c.code],
                    })
                  }
                >
                  {selected && <span aria-hidden="true">✓ </span>}{c.name}
                </button>
              )
            })}
        </div>
        <div className="columns">
          {field('project', '项目或比赛', 80)}
          {field('role', '希望担任的角色', 30)}
        </div>
        <Field label="技能（用逗号分隔，最多 10 项）">
          <input maxLength={220} value={skills} onChange={(e) => setSkills(e.target.value)} />
        </Field>
        <div className="columns">
          <Field label="每周可投入小时数">
            <input
              type="number"
              min={1}
              max={168}
              placeholder="选填"
              value={data.hours || ''}
              onChange={(e) => setData({ ...data, hours: Number(e.target.value) })}
            />
          </Field>
          {field('goal', '目标', 100)}
        </div>
        <Field label="自我介绍">
          <textarea
            rows={3}
            maxLength={300}
            value={data.intro}
            onChange={(e) => setData({ ...data, intro: e.target.value })}
          />
        </Field>
        <div className="columns">
          {field('college', '学院（自填，可选）', 50)}
          {field('grade', '年级（自填，可选）', 20)}
        </div>
        <Field label="可见范围">
          <select value={data.scope} onChange={(e) => setData({ ...data, scope: e.target.value })}>
            <option value="SCHOOL">本校已认证学生</option>
            <option value="CITY">同城已认证学生</option>
          </select>
        </Field>
        {!verified && (
          <Link className="link-button accent" to="/me/verification">
            完成校园认证后可开启
          </Link>
        )}
        <div className="inline wrap">
          {!saved.enabled && (
            <button className="button" disabled={action.busy} onClick={() => write('DRAFT')}>
              保存草稿
            </button>
          )}
          <button
            className="button primary"
            onClick={() => {
              action.clear()
              setExpires(new Date(Date.now() + 30 * 86400000).toISOString())
              setPreview(saved.enabled ? 'UPDATE' : 'PUBLISH')
            }}
          >
            {saved.enabled ? '预览更改' : '预览名片'}
          </button>
          {saved.enabled && (
            <button
              className="button"
              onClick={() => {
                action.clear()
                setExpires(new Date(Date.now() + 30 * 86400000).toISOString())
                setPreview('RENEW')
              }}
            >
              续期 30 天
            </button>
          )}
        </div>
        {message && (
          <p role="status" className="banner">
            {message}
          </p>
        )}
        {!preview && <Failure error={action.error} />}
      </Section>
      {preview && (
        <Modal
          title={preview === 'CLOSE' ? '关闭名片' : '名片预览'}
          closeDisabled={action.busy}
          onClose={() => setPreview('')}
        >
          <div className="stack">
            {preview === 'CLOSE' ? (
              <p>关闭后别人无法查看名片，通过名片发出的未决邀请将失效。求组队帖和已加入的队伍不受影响。未保存的修改会丢失。</p>
            ) : (
              <>
                <CardPreview
                  mine={me.account}
                  verified={verified}
                  card={{
                    ...fields,
                    school,
                    nickname: me.account.nickname,
                    user_id: me.account.id,
                    avatar: false,
                  }}
                />
                <p className="banner">
                  {scope}可见 · 至 {dateLabel(preview === 'UPDATE' ? saved.expires_at : expires, true)}
                  。收窄范围后，超出范围的名片邀请将失效。
                </p>
              </>
            )}
            <Failure error={action.error} />
            {(verified || preview === 'CLOSE') && (
              <button disabled={action.busy} className="button primary" onClick={() => write(preview)}>
                {{ CLOSE: '确认关闭', PUBLISH: '确认开启', UPDATE: '确认更新', RENEW: '确认续期' }[preview]}
              </button>
            )}
          </div>
        </Modal>
      )}
    </>
  )
}
