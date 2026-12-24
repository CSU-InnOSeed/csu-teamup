import { verificationReason } from '../../shared/errorMessages'
import { type FormEvent, useState } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { admin } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { verificationStatusNames } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'
import { SecureImage } from '../../shared/ui/Media'
import { Modal } from '../../shared/ui/Modal'
import { When } from '../../shared/ui/When'
import { AdminTitle } from './components'

type ReviewData = {
  applicant_nickname?: string
  school_name?: string
  campus_name?: string
  verification: {
    id: string
    user_id: string
    status: string
    version: number
    reason?: string
    review_by?: string
    created_at: string
  }
  document: { name: string; student_no: string; note: string }
  asset_ids: string[]
}
export function VerificationReview() {
  const location = useLocation()
  const { id } = useParams()
  const base = '/verification-requests/' + id
  const source = useResource<ReviewData>(base, admin)
  const action = useAction()
  const [decision, setDecision] = useState<'approve' | 'reject' | 'revoke'>()
  const data = source.data
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const until = String(form.get('valid_until') || '')
    void action.run(async () => {
      await admin.getJson(
        decision === 'revoke'
          ? '/users/' + data?.verification.user_id + '/revoke-verification'
          : base + '/' + decision,
        {
          method: 'POST',
          body: {
            version: data?.verification.version,
            reason: String(form.get('reason') || '').trim(),
            valid_until: until ? new Date(until + 'T23:59:59+08:00').toISOString() : undefined,
          },
        },
      )
      setDecision(undefined)
      source.reload()
    })
  }
  return (
    <>
      <AdminTitle title="校园认证审核">
        <Link className="button" to={{ pathname: '/admin/verification-requests', search: location.search }}>
          返回列表
        </Link>
      </AdminTitle>
      <Failure error={source.error} retry={source.reload} />
      {source.loading && <Skeleton />}
      {data && !source.error && (
        <Section className="stack">
          <div className="spread">
            <h2>申请单 {data.verification.id}</h2>
            <span className="badge">
              {verificationStatusNames[data.verification.status] || data.verification.status}
            </span>
          </div>
          <p>申请人昵称：{data.applicant_nickname || '—'}</p>
          <p>
            学校：{data.school_name || '—'} · 校区：{data.campus_name || '—'}
          </p>
          <p>
            提交时间 <When date={data.verification.created_at} /> · 处理期限{' '}
            <When date={data.verification.review_by} />
          </p>
          <p>
            真实姓名 {data.document.name} · 学号 {data.document.student_no}
          </p>
          {data.document.note && <p>补充说明 {data.document.note}</p>}
          {data.verification.reason && <p>处理原因 {verificationReason(data.verification.reason)}</p>}
          <div className="inline wrap">
            {data.verification.status === 'PENDING' && (
              <>
                <button className="button primary" onClick={() => setDecision('approve')}>
                  通过审核
                </button>
                <button className="button danger" onClick={() => setDecision('reject')}>
                  退回材料
                </button>
              </>
            )}
            {data.verification.status === 'APPROVED' && (
              <button className="button danger" onClick={() => setDecision('revoke')}>
                撤销用户认证
              </button>
            )}
          </div>
          {Boolean(data.asset_ids?.length) && (
            <div className="photo-grid">
              {data.asset_ids.map((asset) => (
                <SecureImage
                  key={asset}
                  previewable
                  api={admin}
                  path={base + '/assets/' + asset}
                  alt="带水印的认证材料"
                  className="asset-photo"
                />
              ))}
            </div>
          )}
        </Section>
      )}
      {decision && (
        <Modal
          title={
            decision === 'approve' ? '确认通过审核' : decision === 'reject' ? '退回认证材料' : '撤销用户认证'
          }
          onClose={() => setDecision(undefined)}
        >
          <form className="form-grid" onSubmit={submit}>
            {decision === 'approve' && (
              <Field label="有效期至（选填）">
                <input type="date" name="valid_until" />
              </Field>
            )}
            <Field label="处理说明" required={decision !== 'approve'}>
              <textarea name="reason" rows={3} maxLength={300} required={decision !== 'approve'} />
            </Field>
            <Failure error={action.error} />
            <button className="button primary" disabled={action.busy}>
              确认提交
            </button>
          </form>
        </Modal>
      )}
    </>
  )
}
