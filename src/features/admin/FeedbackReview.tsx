import { useState } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { admin } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'
import { FeedbackContent, type FeedbackDetail } from '../feedback/FeedbackContent'
import { AdminTitle } from './components'

export function FeedbackReview() {
  const { id } = useParams()
  const { search } = useLocation()
  const path = '/feedback/' + id
  const state = useResource<FeedbackDetail>(path, admin)
  const [reply, setReply] = useState('')
  const [sent, setSent] = useState(false)
  const action = useAction()
  return (
    <>
      <AdminTitle title="反馈详情">
        <Link className="button" to={{ pathname: '/admin/feedback', search }}>返回列表</Link>
      </AdminTitle>
      <Failure error={state.error} retry={state.reload} />
      {state.loading && <Skeleton />}
      {sent && <p className="banner" role="status">回复已发送，用户将收到站内消息。</p>}
      {state.data && !state.error && (
        <>
          <FeedbackContent item={state.data} review />
          {state.data.status === 'OPEN' && !sent && (
            <Section>
              <form className="form-grid" onSubmit={(e) => {
                e.preventDefault()
                if (!reply.trim()) return
                void action.run(async () => {
                  await admin.getJson(path + '/resolve', { method: 'POST', body: { resolution: reply.trim() } })
                  setSent(true)
                  state.reload()
                })
              }}>
                <Field label="回复用户" required>
                  <textarea rows={4} maxLength={500} disabled={action.busy} required value={reply}
                    placeholder="说明处理结果或给出建议，最多 500 字" onChange={(e) => setReply(e.target.value)} />
                </Field>
                <Failure error={action.error} retry={state.reload} />
                <button className="button primary" disabled={action.busy || !reply.trim()}>
                  {action.busy ? '发送中…' : '回复并标记已处理'}
                </button>
              </form>
            </Section>
          )}
        </>
      )}
    </>
  )
}
