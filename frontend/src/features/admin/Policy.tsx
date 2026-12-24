import { useState } from 'react'
import { ApiError, admin } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'
import { AdminTitle } from './components'

type ReviewMail = { enabled: boolean; recipient_count: number; version: number }
const reviewMailPath = '/policy/verification-mail'

function ReviewMailSwitch() {
  const state = useResource<ReviewMail>(reviewMailPath, admin, 60000)
  const [saved, setSaved] = useState<ReviewMail>()
  const action = useAction()
  const data = saved && state.data && saved.version > state.data.version ? saved : state.data
  const conflict = action.error instanceof ApiError && action.error.status === 409

  return (
    <Section className="review-mail">
      {state.loading && <Skeleton />}
      <Failure error={state.error} retry={state.reload} />
      {data && (
        <>
          <div className="review-mail-row">
            <h2 id="review-mail-label">校园认证审核邮件</h2>
            <button
              type="button"
              role="switch"
              aria-labelledby="review-mail-label"
              aria-describedby="review-mail-help"
              aria-checked={data.enabled}
              disabled={action.busy || !!state.error}
              onClick={() => void action.run(async () => {
                try {
                  setSaved(await admin.getJson<ReviewMail>(reviewMailPath, {
                    method: 'PUT',
                    body: { enabled: !data.enabled, version: data.version },
                  }))
                } finally {
                  state.reload()
                }
              })}
            >
              <span role="status">{action.busy ? '保存中…' : data.enabled ? '已开启' : '已关闭'}</span>
              <span className="review-mail-track" aria-hidden="true" />
            </button>
          </div>
          <p className="muted" id="review-mail-help">
            {data.recipient_count
              ? `新申请提交后，分别提醒 ${data.recipient_count} 个审核邮箱。`
              : '尚未配置审核邮箱，开启后也无法发送。'}
            开关即时保存。关闭后取消待发提醒，重新开启不补发。验证码和审核结果邮件不受影响。
          </p>
          {conflict ? <p role="alert">其他管理员已修改开关，请核对最新状态后再操作。</p> : <Failure error={action.error} />}
        </>
      )}
    </Section>
  )
}

type PolicyData = {
  version: number
  verification_months: number
  review_timeout_days: number
  max_capacity: number
  review_hours: string
  appeal_help: string
}
export function Policy() {
  const state = useResource<PolicyData>('/policy', admin)
  const action = useAction()
  const [done, setDone] = useState(false)
  const data = state.data
  return (
    <>
      <AdminTitle title="运营配置" />
      <ReviewMailSwitch />
      <Failure error={state.error} retry={state.reload} />
      {state.loading && <Skeleton />}
      {data && (
        <Section>
          <form
            className="form-grid"
            key={data.version}
            onSubmit={(e) => {
              e.preventDefault()
              const form = new FormData(e.currentTarget)
              const number = (name: string) => Number(form.get(name))
              void action.run(async () => {
                await admin.getJson('/policy', {
                  method: 'PUT',
                  body: {
                    version: data.version,
                    verification_months: number('verification_months'),
                    review_timeout_days: number('review_timeout_days'),
                    max_capacity: number('max_capacity'),
                    review_hours: form.get('review_hours'),
                    appeal_help: form.get('appeal_help'),
                  },
                })
                setDone(true)
                state.reload()
              })
            }}
          >
            <p className="muted">当前版本 {data.version}。认证期限、审核时限和容量变更用于之后创建的记录。</p>
            <div className="columns">
              <Field label="认证有效月数" required>
                <input
                  type="number"
                  name="verification_months"
                  required
                  min={1}
                  max={24}
                  defaultValue={data.verification_months}
                />
              </Field>
              <Field label="审核超时天数" required>
                <input
                  type="number"
                  name="review_timeout_days"
                  required
                  min={1}
                  max={30}
                  defaultValue={data.review_timeout_days}
                />
              </Field>
            </div>
            <Field label="队伍默认容量上限" required>
              <input
                type="number"
                name="max_capacity"
                required
                min={2}
                max={100}
                defaultValue={data.max_capacity}
              />
            </Field>
            <Field label="审核时段" required>
              <input name="review_hours" maxLength={200} required defaultValue={data.review_hours} />
            </Field>
            <Field label="申诉帮助" required>
              <textarea
                name="appeal_help"
                maxLength={1000}
                rows={4}
                required
                defaultValue={data.appeal_help}
              />
            </Field>
            <Failure
              error={action.error}
              retry={
                action.error instanceof ApiError && action.error.status === 409 ? state.reload : undefined
              }
            />
            {done && (
              <p className="banner" role="status">
                运营配置已保存。
              </p>
            )}
            <button className="button primary" disabled={action.busy}>
              保存配置
            </button>
          </form>
        </Section>
      )}
    </>
  )
}
