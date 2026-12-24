import { useContext, useState } from 'react'
import { useNavigate } from 'react-router'
import { event } from '../../shared/api'
import { StartFields } from './StartFields'
import { validStart, type Sub, type Filters, payload, timeOptions as times, isDate, shanghaiDay } from './filters'
import { Categories } from '../../shared/categories'
import { useAction, useCommand, useEntries, useResource } from '../../shared/hooks'
import { categoryNames, feeNames, type Entry, type Me } from '../../shared/model'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Modal } from '../../shared/ui/Modal'

export function FilterSummary({
  filters: f,
  campuses,
  cities,
}: {
  filters: Filters
  campuses?: Entry[]
  cities?: Entry[]
}) {
  const categories = useContext(Categories)
  const labels = [
    f.school_id ? '本校' : '',
    f.campus_id ? campuses?.find((c) => c.id === f.campus_id)?.name || '指定校区' : '',
    f.city_id ? cities?.find((c) => c.id === f.city_id)?.name || '指定城市' : '',
    f.category === 'COMPETITION' ? (f.seeking ? '求组队' : '找队伍') : '',
    categories.find((c) => c.code === f.category)?.name || categoryNames[f.category] || f.category,
    f.q.trim(),
    times[f.time] || f.time,
    f.start_after && f.start_after + ' 起',
    f.evening && '晚上 18:00 起',
    f.fee_type && feeNames[f.fee_type],
    f.location_type === 'ONLINE' ? '线上' : f.location_type === 'OFFLINE' ? '线下' : '',
    f.join_mode === 'DIRECT' ? '直接加入' : f.join_mode === 'APPLICATION' ? '申请审核' : '',
    f.include_full ? '含已招满' : '',
  ].filter(Boolean)
  return <p className="banner">{labels.length ? labels.join(' · ') : '请至少设置一项筛选条件'}</p>
}

export function SubscriptionEditor({
  entry,
  initial,
  sub,
  me,
  onClose,
  done,
}: {
  initial: Filters
  entry?: 'EMPTY' | 'RESULTS'
  sub?: Sub
  me?: Me
  onClose: () => void
  done?: () => void
}) {
  const categories = useContext(Categories)
  const [f, set] = useState<Filters>(payload(initial))
  const [customDate, setCustomDate] = useState(isDate(initial.time))
  const [ignoreConflicts, setIgnoreConflicts] = useState(false)
  const [upgrade, setUpgrade] = useState(false)
  const legacy = sub?.match_version === 1 && !upgrade
  const [name, setName] = useState(
    sub?.name || (initial.q || categoryNames[initial.category] || '新招募') + '订阅',
  )
  const action = useAction()
  const command = useCommand()
  const navigate = useNavigate()
  const campus = useResource<Entry[]>(f.school_id ? '/schools/' + f.school_id + '/campuses' : null)
  const cities = useEntries('/cities')
  const school = me?.verification.verified ? me.verification.identity?.school_id : undefined
  const scope = f.school_id ? 'school' : f.city_id ? 'city' : 'all'
  const [chosen, setChosen] = useState(scope)
  const valid =
    (!initial.hide_conflicts || ignoreConflicts) &&
    (!customDate || isDate(f.time)) &&
    validStart(f.time, f.start_after || '', !!f.evening) &&
    (!isDate(f.time) || f.time >= shanghaiDay()) &&
    Object.values(payload(f)).some(Boolean) &&
    !!name.trim() &&
    (!f.school_id || f.school_id === school) &&
    (chosen !== 'city' || !!f.city_id)
  return (
    <Modal title={sub ? '编辑订阅' : '订阅此类招募'} closeDisabled={action.busy} onClose={onClose}>
      <form
        className="form-grid"
        onSubmit={(e) => {
          e.preventDefault()
          if (!valid) return
          void action.run(async () => {
            const result = await command<Sub>(
              sub ? '/me/subscriptions/' + sub.id : '/me/subscriptions',
              {
                ...payload(f),
                name,
                version: sub?.version || 0,
                paused: !!sub?.paused,
                upgrade,
                confirm_update: !!sub?.needs_update,
              },
              sub ? 'PATCH' : 'POST',
            )
            if (entry && !sub && !result.existing) event('subscription_saved', result.id, entry)
            done?.()
            onClose()
            navigate('/me/subscriptions?focus=' + result.id, {
              state: {
                info: result.existing
                  ? '已有相同条件，已为你定位原订阅'
                  : sub
                    ? '订阅已更新'
                    : '订阅已保存，只提醒未来发布的招募',
              },
            })
          })
        }}
      >
        <FilterSummary filters={f} campuses={campus.data} cities={cities.data} />
        {sub?.needs_update && (
          <p className="banner">
            原订阅条件已失效。请核对范围和日期，确认保存后才会继续匹配。
            {sub.paused && '已暂停的订阅仍需手动恢复。'}
          </p>
        )}
        {initial.hide_conflicts && (
          <label className="check-label">
            <input
              type="checkbox"
              checked={ignoreConflicts}
              onChange={(e) => setIgnoreConflicts(e.target.checked)}
            />
            订阅不会排除日程冲突，我同意仅订阅其他条件
          </label>
        )}
        {sub?.match_version === 1 && (
          <label className="check-label">
            <input
              type="checkbox"
              checked={upgrade}
              onChange={(e) => {
                setUpgrade(e.target.checked)
                if (!e.target.checked) {
                  setCustomDate(isDate(initial.time))
                  set(payload(initial))
                }
              }}
            />
            升级匹配方式，包含公开地点、参与要求和组合关键词
          </label>
        )}
        <Field label="订阅名称">
          <input maxLength={40} required value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <div className="columns">
          <Field label="分类">
            <select
              value={f.category}
              onChange={(e) => set({ ...f, category: e.target.value, seeking: false })}
            >
              <option value="">不限分类</option>
              {categories
                .filter((c) => c.enabled)
                .map((c) => (
                  <option key={c.code} value={c.code}>
                    {c.name}
                  </option>
                ))}
            </select>
          </Field>
          {f.category === 'COMPETITION' && (
            <Field label="竞赛组队方式">
              <select
                value={f.seeking ? 'seek' : 'team'}
                onChange={(e) => {
                  setCustomDate(false)
                  set({
                    ...f,
                    seeking: e.target.value === 'seek',
                    time: '',
                    start_after: '',
                    evening: false,
                    fee_type: '',
                    join_mode: '',
                    location_type: '',
                    include_full: false,
                  })
                }}
              >
                <option value="team">找队伍</option>
                <option value="seek">求组队</option>
              </select>
            </Field>
          )}
          <Field label="关键词">
            <input maxLength={50} value={f.q} onChange={(e) => set({ ...f, q: e.target.value })} />
          </Field>
        </div>
        <div className="columns">
          <Field label="地区范围">
            <select
              value={chosen}
              onChange={(e) => {
                const next = e.target.value
                setChosen(next)
                set({
                  ...f,
                  school_id: next === 'school' ? school : undefined,
                  campus_id: undefined,
                  city_id: undefined,
                })
              }}
            >
              <option value="all">全部地区</option>
              <option value="school" disabled={!school}>
                本校
              </option>
              <option value="city">指定城市</option>
            </select>
          </Field>
          {chosen === 'school' && (
            <Field label="校区">
              <select
                value={f.campus_id || ''}
                onChange={(e) => set({ ...f, campus_id: e.target.value || undefined })}
              >
                <option value="">全部校区</option>
                {campus.data?.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </Field>
          )}
          {chosen === 'city' && (
            <Field label="城市">
              <select
                value={f.city_id || ''}
                required
                onChange={(e) => set({ ...f, city_id: e.target.value || undefined })}
              >
                <option value="">请选择城市</option>
                {cities.data?.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </Field>
          )}
        </div>
        {!f.seeking && (
          <>
            <div className="columns">
              <Field label="活动时间">
                <select
                  value={customDate ? 'date' : f.time}
                  onChange={(e) => {
                    setCustomDate(e.target.value === 'date')
                    const time = e.target.value === 'date' ? shanghaiDay() : e.target.value
                    set({ ...f, time, start_after: '', evening: time !== 'undated' && f.evening })
                  }}
                >
                  <option value="">不限</option>
                  {Object.entries(times)
                    .filter(([key]) => !legacy || ['today', 'week', 'recurring'].includes(key))
                    .map(([k, v]) => (
                      <option key={k} value={k}>
                        {v}
                      </option>
                    ))}
                  {!legacy && <option value="date">指定日期</option>}
                </select>
              </Field>
              {customDate && (
                <StartFields day={f.time} clock={f.start_after || ''}
                  change={(time, clock) => set({ ...f, time, start_after: clock, evening: !clock && f.evening })} />
              )}
              {!legacy && (
                <Field label="活动费用">
                  <select value={f.fee_type || ''} onChange={(e) => set({ ...f, fee_type: e.target.value })}>
                    <option value="">不限</option>
                    {Object.entries(feeNames).map(([k, v]) => (
                      <option key={k} value={k}>
                        {v}
                      </option>
                    ))}
                  </select>
                </Field>
              )}
              <Field label="活动地点">
                <select
                  value={f.location_type}
                  onChange={(e) => set({ ...f, location_type: e.target.value })}
                >
                  <option value="">不限</option>
                  <option value="ONLINE">线上</option>
                  <option value="OFFLINE">线下</option>
                </select>
              </Field>
              <Field label="加入方式">
                <select value={f.join_mode} onChange={(e) => set({ ...f, join_mode: e.target.value })}>
                  <option value="">不限</option>
                  <option value="APPLICATION">申请审核</option>
                  <option value="DIRECT">直接加入</option>
                </select>
              </Field>
            </div>
            <label className="inline">
              <input
                type="checkbox"
                checked={f.include_full}
                onChange={(e) => set({ ...f, include_full: e.target.checked })}
              />
              含已招满
            </label>
            {!legacy && (
              <label className="check-label">
                <input
                  type="checkbox"
                  checked={!!f.evening}
                  onChange={(e) => set({ ...f, evening: e.target.checked, start_after: '' })}
                  disabled={f.time === 'undated'}
                />
                晚上 18:00 起
              </label>
            )}
          </>
        )}
        {isDate(f.time) && f.time < shanghaiDay() && <small>日期已过，请更新。</small>}
        <small>仅匹配保存后新发布的招募。多个订阅同时命中只提醒一次。</small>
        {f.school_id && f.school_id !== school && (
          <p className="banner">原学校条件不可用，请重新选择地区范围。</p>
        )}
        <Failure error={action.error || campus.error || cities.error} />
        <button className="button primary" disabled={action.busy || !valid}>
          {sub?.needs_update ? '确认并保存订阅' : '保存订阅'}
        </button>
      </form>
    </Modal>
  )
}
