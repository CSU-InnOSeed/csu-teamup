import { PublishDate } from '../publish/PublishDate'
import { shanghaiDay } from './filters'

export function StartFields({ day, clock, change }: {
  day: string
  clock: string
  change: (day: string, clock: string) => void
}) {
  const today = shanghaiDay()
  return (
    <div className="start-fields">
      <PublishDate label="指定日期" dateOnly minDate={today} inputRequired value={day}
        error={day && day < today ? '日期已过，请重新选择' : undefined}
        onChange={(next) => change(next, clock)} />
      <PublishDate label="最早开始时间（选填）" timeOnly value={clock}
        onChange={(next) => change(day, next)} />
      {clock && (
        <div className="spread">
          <small>当天 {clock} 及以后开始</small>
          <button type="button" className="link-button accent" onClick={() => change(day, '')}>清除时刻</button>
        </div>
      )}
    </div>
  )
}
