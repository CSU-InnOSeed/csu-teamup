import { useState } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { admin } from '../../shared/api'
import { useResource } from '../../shared/hooks'
import { contactNames, type RecruitInput } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Section } from '../../shared/ui/Layout'
import { SecureImage } from '../../shared/ui/Media'
import { ReasonModal } from '../../shared/ui/ReasonModal'
import { TeamFacts } from '../recruitment/TeamFacts'
import { AdminTitle } from './components'

type AdminRecruitment = Omit<RecruitInput, 'contacts'> & {
  id: string
  member_count: number
  moderation_status: string
  school_name: string
  campus_name: string
  owner_id: string
}
export function RecruitmentReview() {
  const location = useLocation()
  const { id } = useParams()
  const base = '/recruitments/' + id
  const state = useResource<{
    recruitment: AdminRecruitment
    moderation_reason?: string
    contact_types: string[]
    asset_ids?: string[]
  }>(base, admin)
  const [choosing, setChoosing] = useState(false)
  const data = state.data
  const team = data?.recruitment
  const hidden = team?.moderation_status === 'HIDDEN'
  return (
    <>
      <AdminTitle title="招募内容巡检">
        <Link className="button" to={{ pathname: '/admin/recruitments', search: location.search }}>
          返回列表
        </Link>
      </AdminTitle>
      <Failure error={state.error} retry={state.reload} />
      {state.loading && <Skeleton />}
      {team && (
        <Section title={team.title} className="stack">
          <p>
            {team.school_name} · {team.campus_name} · 发起人 {team.owner_id}
          </p>
          <TeamFacts team={team} confirmed={team.member_count + team.external_count} />
          {data.contact_types?.length ? (
            <p className="muted">
              联系类型 {data.contact_types.map((type) => contactNames[type] || type).join('、')}
            </p>
          ) : null}
          {data.moderation_reason && <p>下架原因 {data.moderation_reason}</p>}
          <div className="photo-grid">
            {(data.asset_ids || team.asset_ids || []).map((asset) => (
              <SecureImage
                key={asset}
                api={admin}
                path={base + '/assets/' + asset}
                alt="招募图片"
                className="asset-photo"
              />
            ))}
          </div>
          <button className={'button ' + (hidden ? 'primary' : 'danger')} onClick={() => setChoosing(true)}>
            {hidden ? '恢复招募' : '下架招募'}
          </button>
        </Section>
      )}
      {choosing && (
        <ReasonModal
          title={hidden ? '恢复招募' : '下架招募'}
          caption="确认提交"
          required={!hidden}
          close={() => setChoosing(false)}
          submit={async (reason) => {
            await admin.getJson(base + (hidden ? '/restore' : '/hide'), { method: 'POST', body: { reason } })
            setChoosing(false)
            state.reload()
          }}
        />
      )}
    </>
  )
}
