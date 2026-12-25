import { useId, useState } from 'react'
import { Icon } from '../../shared/ui/Icon'
import { Modal } from '../../shared/ui/Modal'
import { toInputDate } from './form'
import { TimeWheel } from './TimeWheel'
import './publish-date.css'

const pad = (n: number) => String(n).padStart(2, '0')

type DateProps = {
  label: string
  value: string
  minDate?: string
  inputRequired?: boolean
  initial?: string
  required?: boolean
  error?: string
  hint?: string
  dateOnly?: boolean
  timeOnly?: boolean
  disabled?: boolean
  onChange: (value: string) => void
}

export function PublishDate(props: DateProps) {
  const { label, required, error, dateOnly, value, onChange } = props
  const [open, setOpen] = useState(false)
  const id = useId()
  return (
    <div className="field">
      <label htmlFor={id}>{label}{required && <b aria-hidden="true"> *</b>}</label>
      <div className="publish-date">
        <input
          id={id}
          min={props.minDate}
          required={props.inputRequired}
          aria-describedby={error ? id + '-error' : props.hint ? id + '-hint' : undefined}
          disabled={props.disabled}
          type={props.timeOnly ? 'time' : dateOnly ? 'date' : 'datetime-local'}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          aria-invalid={!!error}
        />
        <button type="button" disabled={props.disabled} aria-label={props.timeOnly ? "选择时刻" : "打开日历"} aria-description={label} aria-haspopup="dialog" onClick={() => setOpen(true)}>
          <Icon name={props.timeOnly ? 'clock' : 'calendar'} size={18} />
        </button>
      </div>
      {props.hint && <small id={id + '-hint'} className="muted">{props.hint}</small>}
      {error && <small id={id + '-error'} className="field-error">{error}</small>}
      {open && <Calendar {...props} close={() => setOpen(false)} />}
    </div>
  )
}

function Calendar({ minDate, inputRequired, label, value, initial, dateOnly, timeOnly, onChange, close }: DateProps & { close: () => void }) {
  const now = toInputDate(new Date().toISOString())
  const today = now.slice(0, 10)
  const [day, setDay] = useState(timeOnly ? today : (value || initial || today).slice(0, 10))
  const [time, setTime] = useState((timeOnly ? value : value.slice(11)) || initial?.slice(11) || now.slice(11))
  const [month, setMonth] = useState(day.slice(0, 7))
  const [year, number] = month.split('-').map(Number)
  const first = new Date(month + '-01T00:00:00Z')
  const offset = (first.getUTCDay() + 6) % 7
  const count = new Date(first).setUTCMonth(number, 0)
  const days = new Date(count).getUTCDate()
  function move(step: number) {
    const next = new Date(first)
    next.setUTCMonth(number - 1 + step)
    setMonth(next.toISOString().slice(0, 7))
  }
  function commit(next: string) {
    onChange(next)
    close()
  }
  return (
    <Modal title={label} className="publish-calendar" onClose={close} onBackdropClick={close}>
      {!timeOnly && <>
        <div className="spread month-nav">
          <button type="button" aria-label="上个月" disabled={month === '0001-01'} onClick={() => move(-1)}><Icon name="chevron" /></button>
          <strong aria-live="polite">{year} 年 {number} 月</strong>
          <button type="button" aria-label="下个月" disabled={month === '9999-12'} onClick={() => move(1)}><Icon name="chevron" /></button>
        </div>
        <div className="month-days">
          {[...'一二三四五六日'].map(w => <small key={w}>{w}</small>)}
          {Array.from({ length: days }, (_, i) => {
            const date = month + '-' + pad(i + 1)
            return (
              <button
                type="button"
                key={date}
                style={i === 0 ? { gridColumnStart: offset + 1 } : undefined}
                aria-label={date}
                disabled={!!minDate && date < minDate}
                aria-current={date === today ? 'date' : undefined}
                aria-pressed={day === date}
                onClick={() => setDay(date)}
              >
                {i + 1}
              </button>
            )
          })}
        </div>
      </>}
      {!dateOnly && <TimeWheel time={time} setTime={setTime} />}
      <div className="spread calendar-actions">
        <button type="button" className="link-button" disabled={inputRequired} onClick={() => commit('')}>清空</button>
        <button
          type="button"
          className="button primary"
          disabled={(!!minDate && day < minDate) || !day.startsWith(month) || (!dateOnly && !time)}
          onClick={() => commit(timeOnly ? time : dateOnly ? day : day + 'T' + time)}
        >
          {timeOnly ? '确定 · ' + time : day.startsWith(month) ? '确定 · ' + Number(day.slice(5, 7)) + ' 月 ' + Number(day.slice(8)) + ' 日' : '请选择日期'}
        </button>
      </div>
    </Modal>
  )
}
