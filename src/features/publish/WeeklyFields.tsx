import { PublishDate } from './PublishDate'
import { slotLabel, type Recruitment, type RecruitInput } from '../../shared/model'
import { Field } from '../../shared/ui/Field'
import { toApiDate, toInputDate, weekdayOf, weeklySchedule } from './form'
import type { useRecruitEditor } from './useRecruitEditor'

type Props = { form: RecruitInput; source?: Recruitment }
export function WeeklyPreview({ form, source }: Props) {
  const unchanged =
    source?.time_type === 'WEEKLY' &&
    source.start_at === form.start_at &&
    source.end_at === form.end_at &&
    source.repeat_until === form.repeat_until &&
    source.weekday === form.weekday
  const parsed = weeklySchedule(form)
  const onlyCutoff =
    source?.time_type === 'WEEKLY' &&
    source.start_at === form.start_at &&
    source.end_at === form.end_at &&
    form.weekday === source.weekday
  const slots = unchanged
    ? source.sessions || []
    : onlyCutoff && !parsed.error
      ? [
          ...(source.sessions || []).filter(
            (slot) => toInputDate(slot.start_at).slice(0, 10) <= (form.repeat_until || ''),
          ),
          ...parsed.slots.filter(
            (slot) => toInputDate(slot.start_at).slice(0, 10) > (source.repeat_until || ''),
          ),
        ]
      : parsed.slots
  if (!slots.length) return null
  return (
    <div className="panel weekly-preview">
      <strong>
        每周一次 · 共 {slots.length} 场{unchanged ? '待举行' : ''}
      </strong>
      {slots.slice(0, 3).map((slot) => (
        <span key={slot.start_at}>{slotLabel(slot, true)}</span>
      ))}
      <small>
        以上为最近 {Math.min(3, slots.length)} 场，均为北京时间。
        {source?.time_type === 'WEEKLY' && !onlyCutoff
          ? '修改重复规则会重排未来场次，单次调整请前往我的日程。'
          : ''}
      </small>
    </div>
  )
}

export function WeeklyFields({
  form,
  update,
  source,
  error,
}: Props & { update: ReturnType<typeof useRecruitEditor>['update']; error?: string }) {
  const first = toInputDate(form.start_at)
  const day = first.slice(0, 10)
  const end = toInputDate(form.end_at).slice(11)
  return (
    <div id="field-start_at" className="stack">
      <PublishDate
        label="首次日期与开始时刻"
        required
        error={error}
        value={first}
        onChange={(value) => {
          const start = toApiDate(value)
          update('start_at', start)
          if (start) {
            const date = value.slice(0, 10)
            update('weekday', weekdayOf(date))
            if (end) update('end_at', toApiDate(date + 'T' + end))
          } else {
            update('weekday', 0)
            update('end_at', null)
          }
        }}
      />
      <div className="columns">
        <Field label="星期" required>
          <select value={form.weekday || 0} onChange={(e) => update('weekday', Number(e.target.value))}>
            <option value={0} disabled>
              请选择
            </option>
            {[...'一二三四五六日'].map((w, i) => (
              <option key={w} value={i + 1}>
                每周{w}
              </option>
            ))}
          </select>
        </Field>
        <PublishDate
          label="结束时刻"
          required
          timeOnly
          disabled={!day}
          initial={first}
          value={day ? end : ''}
          onChange={time => update('end_at', time ? toApiDate(day + 'T' + time) : null)}
        />
      </div>
      <PublishDate
        label="重复至（含当天）"
        required
        dateOnly
        initial={day}
        value={form.repeat_until || ''}
        onChange={(value) => update('repeat_until', value)}
      />
      <small>每周同一天，最多 26 场。请在下方单独设置招募截止。</small>
      <WeeklyPreview form={form} source={source} />
    </div>
  )
}
