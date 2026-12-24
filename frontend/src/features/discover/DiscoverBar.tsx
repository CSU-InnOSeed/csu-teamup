import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import type { Category } from '../../shared/model'
import { Icon } from '../../shared/ui/Icon'
import { StartFields } from '../following/StartFields'
import { isDate, shanghaiDay, timeOptions } from '../following/filters'
import {
  filterKeys,
  groups,
  readSelection,
  resetSelection,
  selectTime,
  sorts,
  times,
  type Selection,
} from './filterOptions'

type Menu = 'sort' | 'time' | 'filter'
type Changes = Record<string, string>
const names = { sort: '排序', time: '时间', filter: '筛选招募' }

function QuickFilterStrip({ children, selectedTime }: { children: ReactNode; selectedTime: string }) {
  const viewport = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const row = viewport.current
    if (!row) return
    const measure = () => {
      row.toggleAttribute('data-left', row.scrollLeft > 1)
      row.toggleAttribute('data-right', row.scrollLeft + row.clientWidth < row.scrollWidth - 1)
    }
    const layout = () => {
      // 竞赛栏放不下三项时，让排序在横滑两端都完整可见，给箭头留出空间。
      const [modes, sort, time] = Array.from(row.children) as HTMLElement[]
      if (time) {
        const gap = parseFloat(getComputedStyle(row).columnGap)
        const width = row.clientWidth - sort.offsetWidth
        const spare = width - gap - 36
        sort.style.marginInline = modes.offsetWidth + time.offsetWidth + 2 * gap > width
          ? `${Math.max(0, spare - modes.offsetWidth)}px ${Math.max(0, spare - time.offsetWidth)}px`
          : ''
      }
      measure()
    }
    layout()
    // 选择时间后先露出完整时刻。后续滑动或缩放时不抢回滚动位置。
    row.scrollLeft = selectedTime ? row.scrollWidth : 0
    measure()
    const observer = new ResizeObserver(layout)
    observer.observe(row)
    for (const child of Array.from(row.children)) observer.observe(child)
    row.addEventListener('scroll', measure, { passive: true })
    return () => {
      observer.disconnect()
      row.removeEventListener('scroll', measure)
    }
  }, [selectedTime])

  function scroll(direction: number) {
    const row = viewport.current
    if (row) row.scrollLeft = direction > 0 ? row.scrollWidth : 0
  }

  return (
    <div className="quick-filter-strip">
      <div className="quick-filters" ref={viewport} role="group" aria-label="快捷筛选">
        {children}
      </div>
      <button type="button" className="filter-scroll left" aria-label="向左查看快捷筛选" onClick={() => scroll(-1)}>
        <Icon name="back" size={16} />
      </button>
      <button type="button" className="filter-scroll right" aria-label="向右查看快捷筛选" onClick={() => scroll(1)}>
        <Icon name="chevron" size={16} />
      </button>
    </div>
  )
}

export function DiscoverBar({
  categories,
  params,
  signedIn,
  seeking,
  tags,
  update,
}: {
  categories: Category[]
  params: URLSearchParams
  signedIn: boolean
  seeking: boolean
  tags: string[]
  update: (values: Changes) => void
}) {
  const [popup, setPopup] = useState<{ menu: Menu; trigger: HTMLButtonElement }>()
  const menu = popup?.menu
  const root = useRef<HTMLDivElement>(null)
  const nav = useRef<HTMLDivElement>(null)
  const category = params.get('category') || ''
  const tag = params.get('tag') || ''
  const applied = readSelection(params)
  const count = (seeking ? 0 : filterKeys.filter((key) => applied[key]).length) + Number(!!tag)
  const day = applied.time
  const clock = applied.start_after || (applied.evening ? '18:00' : '')
  const label = isDate(day) ? day.slice(5).replace('-', '月') + '日' : timeOptions[day]
  const timeLabel = [label, clock && clock + ' 起'].filter(Boolean).join(' ') || '时间'
  const toggle = (next: Menu, button: HTMLButtonElement) => {
    setPopup(menu === next ? undefined : { menu: next, trigger: button })
  }
  const apply = (changes: Changes) => {
    popup?.trigger.focus({ preventScroll: true })
    setPopup(undefined)
    update(changes)
    window.scrollTo(0, 0)
  }
  useLayoutEffect(() => {
    const row = nav.current
    if (!row) return
    const measure = () => {
      const current = row.querySelector<HTMLButtonElement>('[aria-pressed="true"]')
      if (!current) return
      const center = current.offsetLeft + current.offsetWidth / 2
      row.style.setProperty('--category-center', center + 'px')
      if (
        current.offsetLeft < row.scrollLeft ||
        current.offsetLeft + current.offsetWidth > row.scrollLeft + row.clientWidth
      )
        row.scrollLeft = center - row.clientWidth / 2
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(row)
    return () => observer.disconnect()
  }, [category, categories.length, seeking])

  useLayoutEffect(() => {
    const host = root.current
    if (!host || !menu) return
    const measure = () => {
      const top = host.getBoundingClientRect().bottom || 0
      host.style.setProperty('--menu-top', top + 'px')
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(host)
    window.addEventListener('resize', measure)
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', measure)
    }
  }, [menu])
  useEffect(() => {
    if (!popup) return
    const host = root.current
    function outside(event: Event) {
      if (event.target instanceof Node && !root.current?.contains(event.target)) setPopup(undefined)
    }
    function escape(event: KeyboardEvent) {
      if (event.key === 'Escape' && !host?.querySelector('dialog[open]')) {
        setPopup(undefined)
        popup?.trigger.focus()
      }
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [popup])

  const dropdown = (key: 'sort' | 'time', label: string, chosen: boolean) => (
    <button
      type="button"
      aria-haspopup="dialog"
      aria-expanded={menu === key}
      data-chosen={chosen}
      onClick={(e) => toggle(key, e.currentTarget)}
    >
      {label}
      <Icon name="down" size={14} />
    </button>
  )
  const optionList = (options: Record<string, string>, value: string, choose: (v: string) => void) => (
    <div className="discover-option-list">
      {Object.entries(options).map(([v, label]) => (
        <button type="button" key={v} aria-pressed={v === value} onClick={() => choose(v)}>
          {label}
          {v === value && <Icon name="check" size={17} />}
        </button>
      ))}
    </div>
  )
  const tagList = tag && !tags.includes(tag) ? [tag, ...tags] : tags
  return (
    <div className="discover-bar" ref={root}>
      <div className="categories" ref={nav} role="group" aria-label="招募分类">
        {[{ code: '', name: '推荐' }, ...categories].map(({ code, name }) => (
          <button
            key={code}
            type="button"
            aria-pressed={category === code}
            onClick={() => apply({ category: code, seeking: '', tag: '', view: '' })}
          >
            {name}
          </button>
        ))}
      </div>
      <div className="browse-filters">
        <QuickFilterStrip key={category + seeking} selectedTime={day || clock ? timeLabel : ''}>
          {category === 'COMPETITION' && (
            <div className="competition-switch" role="group" aria-label="竞赛组队方式">
              <button
                type="button"
                aria-pressed={!seeking}
                onClick={() =>
                  apply({ ...(seeking ? resetSelection : {}), category: 'COMPETITION', seeking: '', tag: '', view: '' })
                }
              >
                找队伍
              </button>
              <button
                type="button"
                aria-pressed={seeking}
                onClick={() =>
                  apply({ ...resetSelection, category: 'COMPETITION', seeking: 'true', tag: '', view: '' })
                }
              >
                求组队
              </button>
            </div>
          )}
          {!seeking && (
            <>
              {dropdown('sort', applied.sort === 'start' ? '最近开始' : '智能排序', !!applied.sort)}
              {dropdown('time', timeLabel, !!day || !!clock)}
            </>
          )}
        </QuickFilterStrip>
        {(!seeking || tagList.length > 0) && (
          <button
            className="discover-filter-toggle"
            type="button"
            aria-haspopup="dialog"
            aria-expanded={menu === 'filter'}
            data-chosen={count > 0}
            onClick={(e) => toggle('filter', e.currentTarget)}
          >
            筛选{count > 0 && ' (' + count + ')'}
            <Icon name="filter" size={16} />
          </button>
        )}
      </div>
      {menu && (
        <>
          <div className="discover-shade" aria-hidden="true" onClick={() => setPopup(undefined)} />
          <div key={menu} className={'discover-dropdown ' + menu} role="dialog" aria-label={names[menu]}>
            {menu === 'sort' && optionList(sorts, applied.sort, (sort) => apply({ sort }))}
            {menu === 'time' && <QuickTime initial={applied} apply={apply} render={optionList} />}
            {menu === 'filter' && (
              <FilterGrid
                tags={tagList}
                tag={tag}
                seeking={seeking}
                initial={applied}
                signedIn={signedIn}
                apply={apply}
              />
            )}
          </div>
        </>
      )}
    </div>
  )
}

function withStart(draft: Selection, time: string, clock: string): Selection {
  return { ...draft, time, start_after: clock, evening: clock ? '' : draft.evening }
}

function QuickTime({
  initial,
  apply,
  render,
}: {
  initial: Selection
  apply: (changes: Changes) => void
  render: (options: Record<string, string>, value: string, choose: (v: string) => void) => ReactNode
}) {
  const value = initial.time
  const [custom, setCustom] = useState(isDate(value))
  const [draft, setDraft] = useState({ ...initial, time: isDate(value) ? value : shanghaiDay() })
  return (
    <>
      {render(times, custom ? 'date' : value, (v) => (v === 'date' ? setCustom(true) : apply(selectTime(v))))}
      {custom && (
        <form
          className="discover-date"
          onSubmit={(e) => {
            e.preventDefault()
            apply({ time: draft.time, start_after: draft.start_after, evening: draft.evening })
          }}
        >
          <StartFields day={draft.time} clock={draft.start_after} change={(day, clock) => setDraft(withStart(draft, day, clock))} />
          <button className="button primary">确定</button>
        </form>
      )}
    </>
  )
}

function FilterGrid({
  tag,
  tags,
  seeking,
  initial,
  signedIn,
  apply,
}: {
  tag: string
  tags: string[]
  seeking: boolean
  initial: Selection
  signedIn: boolean
  apply: (changes: Changes) => void
}) {
  const [draft, setDraft] = useState(seeking ? resetSelection : initial)
  const [picked, setPicked] = useState(tag)
  const [custom, setCustom] = useState(isDate(initial.time))
  const count = filterKeys.filter((k) => draft[k]).length + Number(!!picked)
  const switcher = (key: 'evening' | 'include_full' | 'hide_conflicts', label: string) => (
    <button
      type="button"
      disabled={key === 'evening' && draft.time === 'undated'}
      aria-pressed={draft[key] === 'true'}
      onClick={() => setDraft({ ...draft, [key]: draft[key] ? '' : 'true', ...(key === 'evening' && { start_after: '' }) })}
    >
      {label}
    </button>
  )
  const sections = groups.map(([label, key, options]) => (
    <fieldset key={key}>
      <legend>{label}</legend>
      <div className={key === 'time' ? 'discover-chips time-choices' : 'discover-chips'}>
        {Object.entries(options).map(([v, text]) => (
          <button
            type="button"
            key={v}
            aria-pressed={(key === 'time' && custom ? 'date' : draft[key]) === v}
            onClick={() => {
              if (key === 'time') {
                setCustom(v === 'date')
                setDraft({
                  ...draft,
                  ...selectTime(
                    v === 'date' ? (isDate(draft.time) ? draft.time : shanghaiDay()) : v,
                  ),
                })
              } else setDraft({ ...draft, [key]: v })
            }}
          >
            {key === 'time' && v === '' ? '不限' : text}
          </button>
        ))}
        {key === 'time' && switcher('evening', '晚上 18:00 起')}
      </div>
      {key === 'time' && custom && (
        <StartFields day={draft.time} clock={draft.start_after} change={(day, clock) => setDraft(withStart(draft, day, clock))} />
      )}
    </fieldset>
  ))
  return (
    <form
      className="discover-filter-form"
      onSubmit={(e) => {
        e.preventDefault()
        apply({ ...draft, tag: picked })
      }}
    >
      <div className="discover-filter-body">
        {!!tags.length && (
          <fieldset>
            <legend>活动标签</legend>
            <div className="discover-chips tag-choices" role="group" aria-label="标签筛选">
              {['', ...tags].map((item) => (
                <button
                  key={item}
                  type="button"
                  aria-pressed={picked === item}
                  onClick={() => setPicked(picked === item ? '' : item)}
                >
                  {item || '全部'}
                </button>
              ))}
            </div>
          </fieldset>
        )}
        {!seeking && (
          <div className="discover-filter-columns">
            <div>{sections.slice(0, 2)}</div>
            <div>
              {sections.slice(2)}
              <fieldset>
                <legend>更多条件</legend>
                <div className="discover-chips">
                  {signedIn && switcher('hide_conflicts', '隐藏与我冲突的场次')}
                  {switcher('include_full', '包含已招满的队伍')}
                </div>
              </fieldset>
            </div>
          </div>
        )}
      </div>
      <div className="discover-filter-actions">
        <button
          type="button"
          className="button"
          onClick={() => {
            setDraft(resetSelection)
            setPicked('')
            setCustom(false)
          }}
        >
          重置
        </button>
        <button className="button primary">完成{count > 0 ? '（' + count + '）' : ''}</button>
      </div>
    </form>
  )
}
