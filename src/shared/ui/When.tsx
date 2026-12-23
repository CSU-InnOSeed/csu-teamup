import { dateLabel } from '../model'

export function When({ date, full }: { date?: string; full?: boolean }) {
  return <time dateTime={date}>{dateLabel(date, full)}</time>
}
