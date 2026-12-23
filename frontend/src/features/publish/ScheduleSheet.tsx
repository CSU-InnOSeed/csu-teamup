import { useState } from 'react'
import type { RecruitInput, Recruitment } from '../../shared/model'
import { Modal } from '../../shared/ui/Modal'
import { Field } from '../../shared/ui/Field'
import { WeeklyFields } from './WeeklyFields'
import { PublishDate } from './PublishDate'
import { locations, timeTypes, toApiDate, toInputDate } from './form'
import type { useRecruitEditor } from './useRecruitEditor'

export function ScheduleSheet({
  kind,
  initial,
  source,
  errors: initialErrors,
  close,
  apply,
}: {
  kind: 'time' | 'place'
  initial: RecruitInput
  source?: Recruitment
  errors: Record<string, string>
  close: () => void
  apply: (values: Partial<RecruitInput>) => void
}) {
  const [form, setForm] = useState(initial)
  const [errors, setErrors] = useState(initialErrors)
  const update: ReturnType<typeof useRecruitEditor>['update'] = (key, value) => {
    setForm((previous) => ({ ...previous, [key]: value }))
    setErrors({})
  }
  const isTime = kind === 'time'
  const title = isTime ? '活动时间' : '活动地点'
  const options: Record<string, string> = isTime ? timeTypes : locations
  const text = (key: 'location' | 'time_note', label: string, maxLength: number, required: boolean) => (
    <div id={'field-' + key}>
      <Field label={label} required={required} error={errors[key]}>
        <input
          value={form[key]}
          maxLength={maxLength}
          placeholder={
            key === 'location' ? (required ? '例如 南校体育馆' : '例如 腾讯会议') : '填写活动安排或可协商时段'
          }
          onChange={(e) => update(key, e.target.value)}
        />
      </Field>
    </div>
  )
  const date = (key: 'start_at' | 'end_at', label: string, required = false) => (
    <div id={'field-' + key}>
      <PublishDate
        label={label}
        error={errors[key]}
        required={required}
        value={toInputDate(form[key])}
        initial={key === 'end_at' ? toInputDate(form.start_at) : undefined}
        onChange={(input) => {
          const value = toApiDate(input)
          update(key, value)
        }}
      />
    </div>
  )

  function confirm() {
    const { time_type, start_at, end_at, weekday, repeat_until, time_note, location, location_type } = form
    apply(
      isTime
        ? { time_type, start_at, end_at, weekday, repeat_until, time_note }
        : { location, location_type },
    )
    close()
  }
  return (
    <Modal title={title} onClose={close} onBackdropClick={close} className="publish-sheet">
      <div className="form-grid">
        <div className="schedule-tabs">
          {Object.entries(options).map(([key, label]) => (
            <button
              type="button"
              key={key}
              aria-pressed={(isTime ? form.time_type : form.location_type) === key}
              onClick={() => (isTime ? update('time_type', key) : update('location_type', key))}
            >
              {label}
            </button>
          ))}
        </div>
        {isTime ? (
          <>
            {form.time_type === 'WEEKLY' ? (
              <WeeklyFields form={form} update={update} error={errors.start_at} source={source} />
            ) : form.time_type === 'FIXED' ? (
              <div className="columns date-columns">
                {date('start_at', '开始时间', true)}
                {date('end_at', '结束时间', true)}
              </div>
            ) : (
              text('time_note', '时间说明', 100, true)
            )}
            {form.time_type === 'RECURRING' && date('start_at', '首次活动（选填）')}
            {['RECURRING', 'FLEXIBLE'].includes(form.time_type) && (
              <small>时间待定，保留文字说明。确定时刻后可改为指定时间或每周重复，开启冲突提示和提醒。</small>
            )}
            <small>活动时间统一使用北京时间。</small>
          </>
        ) : (
          <>
            {text(
              'location',
              form.location_type === 'ONLINE' ? '线上平台（选填）' : '公共活动地点',
              100,
              form.location_type === 'OFFLINE',
            )}
          </>
        )}
        <button type="button" className="button primary" onClick={confirm}>
          确定
        </button>
      </div>
    </Modal>
  )
}
