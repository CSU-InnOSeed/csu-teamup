import { useEffect, useState } from 'react'

type Expiring = { expires_at?: string; due_at?: string; server_time?: string }
export type DeadlineSource = { requestedAt?: number; receivedAt?: number; reload: () => void }

// Use elapsed time since the request started. A slow response or a changed
// device clock must never make a hold look longer than the server allowed.
function remaining(row: Expiring, elapsed: number) {
  const due = row.due_at ?? row.expires_at
  if (!due || !row.server_time) return Infinity
  return Date.parse(due) - Date.parse(row.server_time) - elapsed
}

export function useDeadlines(
  rows: Expiring[] | undefined,
  { requestedAt, receivedAt, reload: refresh }: DeadlineSource,
) {
  const [now, setNow] = useState(0)
  const elapsed = Math.max(0, Math.max(now, receivedAt ?? 0) - (requestedAt ?? now))
  const nearest = Math.min(...(rows || []).map((row) => remaining(row, 0)).filter((ms) => ms > 0))
  useEffect(() => {
    if (!Number.isFinite(nearest) || requestedAt === undefined) return
    const update = () => setNow(performance.now())
    const tick = window.setInterval(update, 1000)
    const timeout = window.setTimeout(
      () => {
        update()
        refresh()
      },
      Math.min(2147483647, Math.max(100, nearest + requestedAt - performance.now())),
    )
    return () => {
      window.clearInterval(tick)
      window.clearTimeout(timeout)
    }
  }, [nearest, requestedAt, refresh])
  return (row: Expiring) => remaining(row, elapsed)
}
