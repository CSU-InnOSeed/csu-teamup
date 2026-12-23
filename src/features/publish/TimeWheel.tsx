import { useLayoutEffect, useRef, useState, type Dispatch, type SetStateAction } from 'react'

const pad = (n: number) => String(n).padStart(2, '0')
const row = 36

function Wheel({ unit, count, value, change }: {
  unit: string
  count: number
  value: number
  change: (n: number) => void
}) {
  const ref = useRef<HTMLDivElement>(null)
  const drag = useRef<{ y: number; top: number } | null>(null)
  const [start] = useState(count + value)
  useLayoutEffect(() => {
    const wheel = ref.current!
    const frame = requestAnimationFrame(() => {
      wheel.scrollTop = start * row
    })
    function center() {
      if (drag.current) return
      const index = Math.round(wheel.scrollTop / row)
      if (index < count || index >= count * 2) {
        wheel.scrollTop = (count + index % count) * row
      }
    }
    wheel.addEventListener('scrollend', center)
    return () => {
      cancelAnimationFrame(frame)
      wheel.removeEventListener('scrollend', center)
    }
  }, [start, count])

  function go(index: number) {
    ref.current?.scrollTo({
      top: index * row,
      behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
    })
  }

  return (
    <div
      className="time-wheel"
      ref={ref}
      role="spinbutton"
      tabIndex={0}
      aria-label={unit}
      aria-valuemin={0}
      aria-valuemax={count - 1}
      aria-valuenow={value}
      aria-valuetext={pad(value) + unit}
      onScroll={event => {
        const index = Math.round(event.currentTarget.scrollTop / row)
        const next = ((index % count) + count) % count
        if (value !== next) change(next)
      }}
      onKeyDown={event => {
        const steps: Record<string, number> = { ArrowUp: 1, ArrowDown: -1, PageUp: 5, PageDown: -5 }
        const index = Math.round(event.currentTarget.scrollTop / row)
        if (event.key === 'Home') go(count)
        else if (event.key === 'End') go(2 * count - 1)
        else if (steps[event.key]) go(index + steps[event.key])
        else return
        event.preventDefault()
      }}
      onPointerDown={event => {
        if (event.pointerType !== 'mouse' || event.button !== 0) return
        drag.current = { y: event.clientY, top: event.currentTarget.scrollTop }
      }}
      onPointerMove={event => {
        const from = drag.current
        if (!from || !event.buttons) return
        const wheel = event.currentTarget
        const offset = from.y - event.clientY
        if (Math.abs(offset) < 4 && !wheel.hasPointerCapture(event.pointerId)) return
        wheel.setPointerCapture(event.pointerId)
        wheel.style.scrollSnapType = 'none'
        wheel.scrollTop = from.top + offset
      }}
      onPointerUp={() => { drag.current = null }}
      onPointerCancel={() => { drag.current = null }}
      onLostPointerCapture={event => {
        drag.current = null
        event.currentTarget.style.scrollSnapType = ''
      }}
      onPointerLeave={event => {
        if (!event.currentTarget.hasPointerCapture(event.pointerId)) drag.current = null
      }}
    >
      {Array.from({ length: count * 3 }, (_, i) => (
        <span key={i} aria-hidden="true" data-active={i % count === value} onClick={() => go(i)}>
          {pad(i % count)}
        </span>
      ))}
    </div>
  )
}

export function TimeWheel({ time, setTime }: {
  time: string
  setTime: Dispatch<SetStateAction<string>>
}) {
  const [hour, minute] = time.split(':').map(Number)
  return (
    <div className="calendar-time">
      <small>北京时间</small>
      <div className="time-wheels">
        <Wheel unit="小时" count={24} value={hour} change={n => setTime(t => pad(n) + t.slice(2))} />
        <strong aria-hidden="true">:</strong>
        <Wheel unit="分钟" count={60} value={minute} change={n => setTime(t => t.slice(0, 3) + pad(n))} />
      </div>
    </div>
  )
}
