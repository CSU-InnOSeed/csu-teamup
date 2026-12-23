import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router'
import { student, event } from '../../shared/api'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Icon } from '../../shared/ui/Icon'
import { TeamCard } from '../recruitment/TeamCard'
import { CampusScene } from './CampusScene'
import { VerificationGuide } from './SearchResume'
import type { Me } from '../../shared/model'
import { query } from '../../shared/api'
import { readFilters } from '../following/filters'
import { readFeed, type Feed, type Results } from './feed'

type FeedProps = {
  explain: () => void
  me?: Me
  onSubscribe: (source: 'RESULTS' | 'EMPTY') => void
  path: string
  active: boolean
  scope: string
  keyword: string
  filtered: boolean
  tag: string
  onTags: (tags: string[]) => void
  clearClock: () => void
  clear: () => void
}

export function DiscoverFeed({
  explain,
  me,
  path,
  active,
  scope,
  keyword,
  filtered,
  tag,
  onTags,
  clear,
  clearClock,
  onSubscribe,
}: FeedProps) {
  const [data, setData] = useState<Results>()
  const [error, setError] = useState<Error>()
  const [busy, setBusy] = useState(false)
  const depth = useRef(1)
  const request = useRef<AbortController | null>(null)

  const load = useCallback(
    async (previous?: Results) => {
      request.current?.abort()
      const controller = new AbortController()
      request.current = controller
      setBusy(true)
      setError(undefined)
      try {
        const result = await readFeed(
          (cursor) =>
            student.getJson<Feed>(path + (cursor ? '&cursor=' + encodeURIComponent(cursor) : ''), {
              signal: controller.signal,
            }),
          depth.current,
          previous,
        )
        if (controller.signal.aborted) return
        depth.current = result.pages
        setData(result)
      } catch (err) {
        if (!controller.signal.aborted) setError(err instanceof Error ? err : new Error('加载失败，请重试'))
      } finally {
        if (!controller.signal.aborted) setBusy(false)
      }
    },
    [path],
  )

  useEffect(() => {
    if (!active) return
    function refresh() {
      if (!document.hidden) void load()
    }
    const timer = window.setTimeout(refresh, 0)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', refresh)
      request.current?.abort()
    }
  }, [active, load])

  const tags = useMemo(() => {
    const list: string[] = []
    for (const item of data?.items || []) {
      for (const value of item.tags || []) if (!list.includes(value)) list.push(value)
    }
    return list
  }, [data])
  useEffect(() => {
    onTags(tags)
  }, [onTags, tags])
  const items = data?.items ?? []
  const visible = tag ? items.filter((item) => item.tags?.includes(tag)) : items
  const entry = visible.length ? 'RESULTS' : 'EMPTY'
  const feedRef = useRef<HTMLDivElement>(null)
  const [pull, setPull] = useState(0)
  const [refreshing, setRefreshing] = useState(false)
  const subscribeRef = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    const node = subscribeRef.current
    if (!node || !active || !data || !student.get()) return
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) {
        event('subscription_view', '0', entry)
        observer.disconnect()
      }
    })
    observer.observe(node)
    return () => observer.disconnect()
  }, [entry, active, data, busy, error])
  useEffect(() => {
    const node = feedRef.current
    if (!active || !node || busy) return
    let origin: Touch | undefined
    let distance = 0
    function cancel() {
      origin = undefined
      distance = 0
      setPull(0)
    }
    function start(event: TouchEvent) {
      cancel()
      if (window.scrollY <= 0 && event.touches.length === 1) origin = event.touches[0]
    }
    function move(event: TouchEvent) {
      if (!origin) return
      const point = event.touches[0]
      if (!point || event.touches.length !== 1 || window.scrollY > 0) return cancel()
      const dy = point.clientY - origin.clientY
      const dx = Math.abs(point.clientX - origin.clientX)
      if (Math.max(dx, Math.abs(dy)) < 5 && !distance) return
      if (dy <= dx) return cancel()
      if (event.cancelable) event.preventDefault()
      distance = Math.min(80, dy * 0.6)
      setPull(distance)
    }
    function finish() {
      const refresh = distance >= 54
      cancel()
      if (refresh) {
        setRefreshing(true)
        void load().finally(() => setRefreshing(false))
      }
    }
    node.addEventListener('touchstart', start, { passive: true })
    node.addEventListener('touchmove', move, { passive: false })
    node.addEventListener('touchend', finish)
    node.addEventListener('touchcancel', cancel)
    return () => {
      node.removeEventListener('touchstart', start)
      node.removeEventListener('touchmove', move)
      node.removeEventListener('touchend', finish)
      node.removeEventListener('touchcancel', cancel)
    }
  }, [active, busy, load])
  const scoped = scope !== 'all'
  const f = readFilters(path)
  const undated = (team: Results['items'][number]) =>
    f.hide_conflicts && ['FLEXIBLE', 'RECURRING'].includes(team.time_type)
  const empty = !!data && !visible.length && !error && !busy && !data.next_cursor
  const subscribe = active && (
    <button
      ref={subscribeRef}
      type="button"
      className={empty ? 'button empty-secondary' : 'link-button accent'}
      onClick={() => onSubscribe(entry)}
    >
      <Icon name="bell" size={16} />
      订阅此类招募
    </button>
  )
  const emptyTitle = tag
    ? '没有找到「' + tag + '」相关的招募'
    : keyword
      ? '没有找到“' + keyword + '”相关的招募'
      : f.seeking
        ? '暂时没有符合条件的求组队帖'
        : filtered
          ? '暂时没有符合条件的招募'
          : scoped
            ? (scope === 'campus' ? '本校区' : scope === 'school' ? '本校' : '该城市') + '暂时没有招募'
            : me?.verification.verified
              ? '暂时没有可参与的招募'
              : '暂时没有公开招募'

  return (
    <div className="discover-feed" ref={feedRef}>
      {(pull > 0 || refreshing) && (
        <div role="status" className="discover-pull" style={{ height: refreshing ? 44 : pull }}>
          <Icon name="refresh" size={16} />
          {refreshing ? '正在刷新…' : pull >= 54 ? '松开刷新' : '下拉刷新'}
        </div>
      )}
      <Failure error={error} retry={() => void load()} />
      {!data && !error && (
        <div className="discover-feed-loading">
          <Skeleton />
        </div>
      )}
      {empty && (
        <div className="feed-empty" role="status">
          <CampusScene />
          <h2>{emptyTitle}</h2>
          {f.start_after && <button className="link-button accent" onClick={clearClock}>清除时刻，查看当天活动</button>}
          {!me?.verification.verified ? (
            active && (
              <VerificationGuide
                me={me}
                path={path}
                browse={() => void load()}
                explain={explain}
                secondary={subscribe}
                canBrowse={filtered || scoped}
                onClear={filtered ? clear : undefined}
              />
            )
          ) : (
            <>
              <div className="feed-empty-actions">
                <Link
                  className="button primary"
                  to={query('/publish', {
                    category: f.category,
                    keyword: f.q,
                    seeking: f.seeking ? 'true' : undefined,
                  })}
                >
                  <Icon name="plus" size={17} />
                  {f.seeking ? '发布求组队' : '发起招募'}
                </Link>
                {subscribe}
              </div>
              {filtered && (
                <div className="feed-empty-links">
                  <button type="button" className="link-button" onClick={clear}>
                    清除筛选
                  </button>
                </div>
              )}
            </>
          )}
        </div>
      )}
      {data && (
        <div className="stack discover-feed-results" aria-busy={busy}>
          {visible
            .filter((team) => !undated(team))
            .map((team) => (
              <TeamCard key={team.id} team={team} />
            ))}
          {visible.some(undated) && (
            <>
              <h3>时间待定 · 无法判断冲突</h3>
              {visible.filter(undated).map((team) => (
                <TeamCard key={team.id} team={team} />
              ))}
            </>
          )}
          {!!visible.length && subscribe}
          {data.next_cursor && (
            <button className="button" disabled={busy} onClick={() => void load(data)}>
              {busy ? '加载中…' : '加载更多'}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
