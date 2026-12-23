import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { useAction, useCommand, useResource } from '../../shared/hooks'
import { query } from '../../shared/api'
import { loginPath } from '../../shared/navigation'
import type { Me } from '../../shared/model'
import { Modal } from '../../shared/ui/Modal'
import { Failure } from '../../shared/ui/Feedback'
import { Section } from '../../shared/ui/Layout'
import { discoverPath, readFilters, type Filters } from '../following/filters'
import { FilterSummary } from '../following/SubscriptionEditor'

export function VerificationHelp({
  signedIn,
  path,
  close,
}: {
  signedIn: boolean
  path: string
  close: () => void
}) {
  const help = useResource<{ review_hours: string }>('/help')
  const next = query('/me/verification', { discovery: '1', return_to: discoverPath(readFilters(path)) })
  return (
    <Modal title="校园认证需要什么？" onClose={close}>
      <div className="stack">
        <p>选择学校和校区，填写真实姓名与学号，提供 1–3 张校园证明，每张原图不超过 20 MB。证件有效期选填。</p>
        <div className="banner">
          <strong>材料示意 · 虚构样例</strong>
          <p>示例大学 · 北校区</p>
          <p>姓名 林小满 · 学号 20260001</p>
          <p>家庭地址 ████████</p>
          <small>学校、姓名和学号请保持清晰。无关信息可以遮挡。</small>
        </div>
        <p>材料仅限本人和具备审核权限的工作人员查看。找不到学校或校区可提交补录申请。</p>
        <small>
          {help.data?.review_hours ? '审核时段 ' + help.data.review_hours : '提交后可查看审核进度。'}
          认证通过后，结果仍取决于当前招募与筛选条件。
        </small>
        <Link className="button primary" to={signedIn ? next : loginPath(next)} onClick={close}>
          去认证
        </Link>
      </div>
    </Modal>
  )
}

export function VerificationGuide({
  me,
  path,
  browse,
  explain,
  secondary,
  canBrowse = true,
  onClear,
}: {
  me?: Me
  path: string
  browse: () => void
  explain: () => void
  secondary?: ReactNode
  canBrowse?: boolean
  onClear?: () => void
}) {
  const next = query('/me/verification', { discovery: '1', return_to: discoverPath(readFilters(path)) })
  const state = me?.verification.status || ''
  const label: Record<string, string> = {
    PENDING: '查看审核进度',
    REJECTED: '修改认证材料',
    EXPIRED: '续期认证',
    REVOKED: '查看处理结果',
  }
  return (
    <>
      <p>你现在浏览的是公开招募。校园认证后，可以查看向你开放的本校和同城队伍。</p>
      <div className="feed-empty-actions">
        {label[state] ? (
          <Link className="button primary" to={next}>
            {label[state]}
          </Link>
        ) : (
          <button type="button" className="button primary" onClick={explain}>
            了解认证
          </button>
        )}
        {secondary}
      </div>
      {(canBrowse || onClear) && (
        <div className="feed-empty-links">
          {onClear && (
            <button type="button" className="link-button" onClick={onClear}>
              清除筛选
            </button>
          )}
          {canBrowse && (
            <button type="button" className="link-button" onClick={browse}>
              继续浏览公开招募
            </button>
          )}
        </div>
      )}
    </>
  )
}

export function SearchResume({ verified, source }: { verified: boolean; source?: string }) {
  const saved = useResource<Filters | null>('/me/discovery-resume')
  const action = useAction()
  const command = useCommand()
  const current = source?.startsWith('/?') ? readFilters(source) : undefined
  const old = saved.data
  const same = old && current && discoverPath(old) === discoverPath(current)
  if (!current && !old && !saved.error) return null
  return (
    <Section title="继续找队" className="stack">
      {old && (
        <>
          <FilterSummary filters={old} />
          {verified && (
            <Link className="button primary" to={discoverPath(old)}>
              {old.q ? '继续搜索「' + old.q + '」' : '继续上次搜索'}
            </Link>
          )}
          <button
            className="link-button"
            disabled={action.busy}
            onClick={() =>
              void action.run(async () => {
                await command('/me/discovery-resume', {}, 'DELETE')
                saved.reload()
              })
            }
          >
            清除已保存搜索
          </button>
        </>
      )}
      {current && !same && !verified && (
        <>
          <FilterSummary filters={current} />
          <small>仅本账号可见，最多保存 14 天。通过后由你手动继续，不会自动报名。</small>
          <button
            className="button"
            disabled={action.busy || saved.loading || !!saved.error}
            onClick={() =>
              void action.run(async () => {
                if (old && !window.confirm('用这次搜索替换上次保存的条件？')) return
                await command('/me/discovery-resume', current, 'PUT')
                saved.reload()
              })
            }
          >
            {old ? '替换已保存搜索' : '通过后继续这次搜索'}
          </button>
        </>
      )}
      <Failure error={saved.error} retry={saved.reload} />
      {action.error && <small role="alert">这次更改没有保存，仍可继续认证。请稍后重试。</small>}
    </Section>
  )
}
