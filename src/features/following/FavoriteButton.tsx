import { useRef, useState } from 'react'
import { useLocation, useNavigate, useSearchParams } from 'react-router'
import { ApiError, student } from '../../shared/api'
import { useAction, useCommand, useSession } from '../../shared/hooks'
import { type Recruitment } from '../../shared/model'
import { loginPath } from '../../shared/navigation'
import { Failure } from '../../shared/ui/Feedback'
import { Icon } from '../../shared/ui/Icon'
import { Modal } from '../../shared/ui/Modal'

export function FavoriteButton({
  team,
  compact,
  changed,
}: {
  team: Recruitment
  compact?: boolean
  changed?: () => void
}) {
  const session = useSession()
  const here = useLocation()
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const [change, setChange] = useState<{ source: Recruitment; saved: boolean }>()
  const saved = change?.source === team ? change.saved : team.favorited
  const button = useRef<HTMLButtonElement>(null)
  const [target, setTarget] = useState(false)
  const action = useAction()
  const command = useCommand()
  const confirm =
    !!session &&
    params.get('save_team') === team.id &&
    (compact ? here.pathname === '/' : here.pathname === '/recruitments/' + team.id)
  function clear() {
    const next = new URLSearchParams(params)
    action.clear()
    next.delete('save_team')
    setParams(next, { replace: true, preventScrollReset: true })
  }
  async function matches(enable: boolean) {
    const latest = await student.getJson<Recruitment>('/recruitments/' + team.id)
    return Boolean(latest.favorited) === enable
  }
  function save(enable: boolean, retry = false) {
    if (action.busy) return
    if (!session) {
      const next = new URLSearchParams(params)
      next.set('save_team', team.id)
      navigate(loginPath(here.pathname + '?' + next))
      return
    }
    void action.run(async () => {
      // A lost response may hide a successful write. Retry the original intent.
      setTarget(enable)
      if (!retry || !(await matches(enable))) {
        try {
          await command('/me/favorites/' + team.id, {}, enable ? 'PUT' : 'DELETE')
        } catch (error) {
          if (error instanceof ApiError && error.status < 500) throw error
          if (!(await matches(enable).catch(() => false))) throw error
        }
      }
      if (enable && !saved && !window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
        button.current?.querySelector('svg')?.animate(
          [{ scale: '.85' }, { scale: '1.2', rotate: '-10deg' }, { scale: '1', rotate: '0deg' }],
          { duration: 250, easing: 'ease-out' },
        )
      }
      setChange({ source: team, saved: enable })
      changed?.()
      if (confirm) clear()
    })
  }
  const label = saved ? '取消收藏' : '收藏'
  return (
    <>
      <button
        ref={button}
        type="button"
        className={'favorite-toggle ' + (compact ? 'icon-button' : 'link-button')}
        title={label}
        aria-label={compact ? '收藏 ' + team.title : '收藏'}
        aria-pressed={saved}
        aria-busy={action.busy}
        aria-disabled={action.busy}
        onClick={() => save(!saved)}
      >
        <Icon name="star" size={17} />
        {!compact && (action.busy ? '更新中…' : saved ? '已收藏' : '收藏')}
      </button>
      {confirm ? (
        <Modal title="确认收藏" closeDisabled={action.busy} onClose={clear}>
          <div className="stack">
            <p>{team.title}</p>
            <p>收藏后可在「我的收藏」查看最新状态，单独设置提醒。</p>
            <Failure error={action.error} />
            <button
              type="button"
              className="button primary"
              aria-busy={action.busy}
              disabled={action.busy}
              onClick={() => save(true, !!action.error)}
            >
              {action.busy ? '收藏中…' : '确认收藏'}
            </button>
          </div>
        </Modal>
      ) : (
        action.error && Boolean(saved) !== target && (
          <Modal title="请核对收藏状态" onClose={action.clear}>
            <Failure error={action.error} retry={() => save(target, true)} />
          </Modal>
        )
      )}
    </>
  )
}
