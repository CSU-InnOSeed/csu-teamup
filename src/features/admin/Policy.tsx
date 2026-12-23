import { useState } from 'react'
import { ApiError, admin } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'
import { AdminTitle } from './components'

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
