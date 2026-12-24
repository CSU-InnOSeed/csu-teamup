import { lazy, Suspense, useEffect, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { loginPath } from '../../shared/navigation'
import { event, query } from '../../shared/api'
import { useCampusNames, useEntries, useResource, useSession } from '../../shared/hooks'
import { categoryOrder, type Category, type Me } from '../../shared/model'
import { isDate, shanghaiDay, validStart } from '../following/filters'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Icon } from '../../shared/ui/Icon'
import { Modal } from '../../shared/ui/Modal'
import { DiscoverBar } from './DiscoverBar'
import { filterKeys, resetSelection } from './filterOptions'
import { DiscoverFeed } from './DiscoverFeed'
import { VerificationHelp } from './SearchResume'
import { useLocatedCity } from './location'

const Subscribe = lazy(() => import('../following/Subscribe'))
type Region = 'all' | 'city' | 'school' | 'campus'

export default function Discover({
  profile,
  categories,
  active,
  savedSearch,
}: {
  profile: ReturnType<typeof useResource<Me>>
  categories: ReturnType<typeof useResource<Category[]>>
  active: boolean
  savedSearch: string
}) {
  const [current, setSearch] = useSearchParams()
  const [entry, setEntry] = useState<'EMPTY' | 'RESULTS'>()
  const navigate = useNavigate()
  const params = active ? current : new URLSearchParams(savedSearch)
  const [panel, setPanel] = useState<'location' | 'verify'>()
  const me = profile.data
  const [tags, setTags] = useState<string[]>([])
  const identity = me?.verification.verified ? me.verification.identity : undefined
  const category = params.get('category') || ''
  const seeking = category === 'COMPETITION' && params.get('seeking') === 'true'
  const keyword = params.get('q') || ''
  const activeTag = params.get('tag') || ''
  const signedIn = Boolean(useSession())
  const waitingForProfile = signedIn && !me
  const requestedScope = params.get('scope')
  const autoLocate = requestedScope !== 'all' && !waitingForProfile && !me?.verification.verified
  const { city: locatedCity, retry } = useLocatedCity(active && autoLocate)
  const locating = autoLocate && locatedCity === undefined
  // 游客先浏览全国，定位结果只作提示。明确选了本市才按设备位置筛选。
  const cityId = identity?.city_id ?? (autoLocate && requestedScope === 'city' ? locatedCity?.id : undefined)
  const suggestedCity = autoLocate && requestedScope !== 'city' ? locatedCity : undefined
  // 订阅链接中的学校、校区必须与当前认证身份一致。
  const requestedSchool = params.get('school_id')
  const requestedCampus = params.get('campus_id')
  const schoolOnly =
    requestedScope === 'school' && identity &&
    (!requestedSchool || requestedSchool === identity.school_id) &&
    (!requestedCampus || requestedCampus === identity.campus_id)
  const region: Region = schoolOnly ? (requestedCampus ? 'campus' : 'school')
    : requestedScope === 'all' || !cityId ? 'all' : 'city'
  const choosingRegion = panel === 'location'
  const cities = useEntries(active && identity && (choosingRegion || region === 'city') ? '/cities' : null)
  const { school, campus, loading: loadingCampus } = useCampusNames(active && (choosingRegion || schoolOnly) ? identity : undefined)
  const regionNames = {
    all: undefined,
    city: identity ? cities.data?.find((city) => city.id === cityId)?.name : locatedCity?.name,
    school,
    campus,
  }
  function optionName(option: Region) {
    if (option === 'all') return '全国'
    const loading = option === 'city' ? cities.loading || locating : loadingCampus
    const fallback = loading ? '加载中…' : identity ? '暂无名称' : '未定位'
    return `${regionLabels[option]}（${regionNames[option] || fallback}）`
  }
  const regionLabels = { all: '全国', city: identity ? '校区所在城市' : '本城市', school: '本校', campus: '本校区' }
  const regions: Region[] = identity ? ['all', 'city', 'school', 'campus'] : ['all', 'city']
  const locationLabel = waitingForProfile && requestedScope !== 'all' ? '核对中…'
    : regionNames[region] || regionLabels[region]
  const activeFilters = seeking ? [] : filterKeys.filter((key) => params.has(key))
  const filtered = Boolean(category || activeTag || activeFilters.length)
  const choices = categoryOrder.flatMap((code) =>
    (categories.data || []).filter((item) => item.code === code && item.enabled),
  )
  const filters = {
    scope: region === 'campus' ? 'school' : region,
    school_id: schoolOnly ? identity.school_id : undefined,
    campus_id: region === 'campus' ? identity?.campus_id : undefined,
    city_id: region === 'city' ? cityId : undefined,
    seeking: seeking ? 'true' : undefined,
    q: keyword,
    ...Object.fromEntries(activeFilters.map((key) => [key, params.get(key) || undefined])),
    category,
  }
  const feedPath = query('/recruitments', filters)
  const timeValue = seeking ? '' : params.get('time') || ''
  const invalidStart = !seeking && !validStart(timeValue, params.get('start_after') || '', params.get('evening') === 'true')
  const expired = isDate(timeValue) && timeValue < shanghaiDay()
  const badCategory = !!category && !!categories.data && !choices.some((c) => c.code === category)
  useEffect(() => {
    if (active) event('discovery_view')
  }, [active])

  function update(values: Record<string, string>) {
    // 连续切换地区、分类和搜索时，地址栏可能已更新，但上一轮路由还没渲染完成。
    const next = new URLSearchParams(window.location.search)
    for (const [key, value] of Object.entries(values)) {
      if (value) next.set(key, value)
      else next.delete(key)
    }
    setSearch(next, { replace: true })
  }

  function switchRegion(next: Region) {
    const school = next === 'school' || next === 'campus'
    if (next === 'city' && !identity && !locating && (!autoLocate || !locatedCity)) retry()
    update({
      scope: school ? 'school' : next,
      school_id: school && identity ? identity.school_id : '',
      campus_id: next === 'campus' && identity ? identity.campus_id : '',
      city_id: '',
    })
    setPanel(undefined)
    window.scrollTo(0, 0)
  }

  const emptyActions = []
  if (keyword) emptyActions.push({ label: '清除关键词', run: () => update({ q: '' }) })
  if (!seeking && params.get('start_after')) {
    emptyActions.push({ label: '清除时刻，查看当天活动', run: () => update({ start_after: '' }) })
  }
  if (filtered) {
    emptyActions.push({
      label: '清除筛选',
      run: () => update({ ...resetSelection, category: '', seeking: '', tag: '' }),
    })
  }
  if (region !== 'all') {
    emptyActions.push({ label: '查看全国公开招募', run: () => switchRegion('all') })
  }

  return (
    <div hidden={!active} className="discover-page">
      <div className="discover-top discover-controls">
        <header className="heading discover-header">
          <h1>
            <span className="desktop-title">发现组队</span>
          </h1>
        </header>
        <div className="discover-query">
          <button
            type="button"
            className="link-button school-picker"
            disabled={waitingForProfile}
            aria-haspopup="dialog"
            aria-label={'浏览地区：' + locationLabel}
            onClick={() => setPanel('location')}
          >
            <Icon name="pin" size={17} />
            <span>{locationLabel}</span>
            <Icon name="down" size={14} />
          </button>
          <form
            className="search-box"
            role="search"
            onSubmit={(e) => {
              e.preventDefault()
              update({ q: String(new FormData(e.currentTarget).get('q') || '').trim() })
            }}
          >
            <Icon name="search" size={19} />
            <input
              key={keyword}
              name="q"
              type="search"
              aria-label="搜索活动、角色或技能"
              placeholder="搜索活动、角色或技能"
              enterKeyHint="search"
              defaultValue={keyword}
              maxLength={50}
            />
            {keyword && (
              <button className="link-button" type="button" onClick={() => update({ q: '' })}>
                清除
              </button>
            )}
            <button className="button discover-search-submit" type="submit">
              搜索
            </button>
          </form>
        </div>
        {active && (
          <DiscoverBar
            categories={choices}
            params={params}
            signedIn={signedIn}
            seeking={seeking}
            tags={tags}
            update={update}
          />
        )}
        <Failure error={categories.error} retry={categories.reload} />
      </div>
      {active && suggestedCity && (
        <div className="city-suggestion" role="status">
          <Icon name="pin" size={16} />
          <span>定位到{suggestedCity.name}</span>
          <button type="button" className="link-button" onClick={() => switchRegion('city')}>切换到本市</button>
          <button type="button" className="icon-button" aria-label="关闭提示，继续浏览全国" onClick={() => switchRegion('all')}>
            <Icon name="close" size={17} />
          </button>
        </div>
      )}
      <main className="page tab-page">
        {invalidStart || expired || badCategory || (params.has('hide_conflicts') && !signedIn) ? (
          <div className="banner stack">
            <p>
              {invalidStart
                ? '最早开始时间无效，请指定日期并重新选择时刻。'
                : expired
                ? '指定日期已过，请重新选择日期。'
                : badCategory
                  ? '当前分类已不可用。'
                  : '登录后可以隐藏与自己日程冲突的场次。'}
            </p>
            <button
              className="link-button"
              onClick={() => update(expired ? { time: '', start_after: '', evening: '' } :
                { [invalidStart ? 'start_after' : badCategory ? 'category' : 'hide_conflicts']: '' })}
            >
              移除这项条件
            </button>
          </div>
        ) : waitingForProfile && profile.error ? (
          <Failure error={profile.error} retry={profile.reload} />
        ) : waitingForProfile ? (
          <Skeleton />
        ) : (
          <DiscoverFeed
            explain={() => setPanel('verify')}
            key={feedPath + ':' + signedIn + ':' + (me?.account.id || '') + ':' + (identity?.school_id || '')}
            me={me}
            path={feedPath}
            onSubscribe={(from) => {
              setEntry(from)
              if (signedIn) {
                update({ subscribe: '1' })
                return
              }
              const next = new URLSearchParams(params)
              next.set('subscribe', '1')
              navigate(loginPath('/?' + next))
            }}
            active={active}
            scope={region}
            filtered={filtered}
            emptyActions={emptyActions}
            tag={activeTag}
            onTags={setTags}
          />
        )}
        {active && signedIn && me && !invalidStart && !expired && params.get('subscribe') === '1' && (
          <Suspense fallback={null}>
            <Subscribe path={feedPath} entry={entry} me={me} onClose={() => update({ subscribe: '' })} />
          </Suspense>
        )}
      </main>
      {active && panel === 'location' && (
        <Modal title="浏览地区" onClose={() => setPanel(undefined)}>
          <div className="discover-option-list">
            {regions.map((option) => (
              <button
                key={option}
                type="button"
                className="link-button"
                aria-pressed={option === region}
                onClick={() => switchRegion(option)}
              >
                {optionName(option)}
                {option === region && <Icon name="check" size={17} />}
              </button>
            ))}
            {autoLocate && locatedCity === null && (
              <small>未能定位到已开放的城市，当前显示全国招募。请确认定位权限后点「本城市」重试。</small>
            )}
          </div>
        </Modal>
      )}
      {active && panel === 'verify' && !waitingForProfile && (
        <VerificationHelp signedIn={signedIn} path={feedPath} close={() => setPanel(undefined)} />
      )}
      <Link
        className="discover-publish"
        to={seeking ? '/publish?category=COMPETITION&seeking=true' : '/publish'}
        state={{ from: '/' + (params.size ? '?' + params.toString() : '') }}
      >
        <Icon name="plus" size={17} />
        发布
      </Link>
    </div>
  )
}
