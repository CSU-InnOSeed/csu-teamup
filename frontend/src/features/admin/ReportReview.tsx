import { useState } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { admin } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { contactNames, dateLabel, type Contact } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'
import { SecureImage } from '../../shared/ui/Media'
import { Modal } from '../../shared/ui/Modal'
import { AdminTitle } from './components'
import { cell, type ListRow } from './listConfig'

export function ReportReview() {
  const location = useLocation()
  const { id } = useParams()
  const base = '/reports/' + id
  const state = useResource<{ report: ListRow; asset_ids: string[] }>(base, admin)
  const [reviewContact, setReviewContact] = useState(false)
  const [status, setStatus] = useState<string>()
  const contact = useResource<Contact[]>(reviewContact ? base + '/contact' : null, admin)
  const action = useAction()
  const item = state.error ? undefined : state.data?.report
  const evidence = useResource<{ sent_at: string; body: string; sender_role: string }[]>(
    item?.object_type === 'CHAT' ? base + '/evidence' : null, admin,
  )
  const open = item?.status === 'OPEN' || item?.status === 'IN_REVIEW'
  function choose(value: string) {
    action.clear()
    setStatus(value)
  }
  return (
    <>
      <AdminTitle title="举报工单详情">
        <Link className="button" to={{ pathname: '/admin/reports', search: location.search }}>
          返回列表
        </Link>
      </AdminTitle>
      <Failure error={state.error} retry={state.reload} />
      {state.loading && <Skeleton />}
      {item && (
        <Section className="stack">
          <div className="spread">
            <h2>工单 {item.id}</h2>
            <span className="badge">{cell('status', item.status, 'reports')}</span>
          </div>
          <p>
            举报理由 {cell('reason', item.reason, 'reports')} ·{' '}
            {cell('object_type', item.object_type, 'reports')} {item.object_id}
          </p>
          <p className="article">{item.description}</p>
          {item.object_type === 'CHAT' && (
            <div className="stack">
              <h3>举报人选择的消息 · 招募 {item.context_id}</h3>
              <Failure error={evidence.error} retry={evidence.reload} />
              {evidence.loading && <Skeleton count={1} />}
              {evidence.data?.length === 0 && <p>证据已清理</p>}
              {!evidence.error && evidence.data?.map((row, index) => (
                <article className="panel" key={index}>
                  <small>{row.sender_role} · {dateLabel(row.sent_at)}</small>
                  <p className="article">{row.body}</p>
                </article>
              ))}
            </div>
          )}
          {item.resolution && <p>处理结论 {item.resolution}</p>}
          <div className="photo-grid">
            {state.data?.asset_ids?.map((asset) => (
              <SecureImage
                key={asset}
                api={admin}
                path={base + '/assets/' + asset}
                alt="举报证据"
                className="asset-photo"
              />
            ))}
          </div>
          {open && (
            <div className="inline wrap">
              {item.status === 'OPEN' && (
                <button className="button" onClick={() => choose('IN_REVIEW')}>
                  开始处理
                </button>
              )}
              <button className="button primary" onClick={() => choose('RESOLVED')}>
                结案
              </button>
              <button className="button danger" onClick={() => choose('DISMISSED')}>
                标记不成立
              </button>
              {item.object_type === 'CONTACT' && (
                <button className="button" onClick={() => setReviewContact((value) => !value)}>
                  {reviewContact ? '收起联系证据' : '专项查看联系证据'}
                </button>
              )}
            </div>
          )}
          {open && reviewContact && (
            <>
              <Failure error={contact.error} retry={contact.reload} />
              {contact.loading && <Skeleton count={1} />}
              {!contact.error &&
                contact.data?.map((entry, index) => (
                  <div className="contact-row stack" key={index}>
                    <p>
                      {contactNames[entry.type]} {entry.value}
                    </p>
                    {entry.asset_id && (
                      <SecureImage
                        api={admin}
                        path={base + '/contact/assets/' + entry.asset_id}
                        className="asset-photo"
                        alt="涉事联系二维码"
                      />
                    )}
                  </div>
                ))}
            </>
          )}
        </Section>
      )}
      {status && (
        <Modal
          title={
            status === 'IN_REVIEW' ? '开始处理工单' : status === 'RESOLVED' ? '确认结案' : '确认举报不成立'
          }
          onClose={() => setStatus(undefined)}
        >
          <form
            className="form-grid"
            onSubmit={(e) => {
              e.preventDefault()
              const resolution = String(new FormData(e.currentTarget).get('resolution') || '').trim()
              void action.run(async () => {
                if (status !== 'IN_REVIEW' && !resolution) throw new Error('请填写结案说明')
                await admin.getJson(base + '/decision', { method: 'POST', body: { status, resolution } })
                setStatus(undefined)
                setReviewContact(false)
                state.reload()
              })
            }}
          >
            {status === 'IN_REVIEW' ? (
              <p>将工单 {id} 标为处理中，调查完成后再填写结论。</p>
            ) : (
              <Field label="处理结论（举报人可见）" required>
                <textarea name="resolution" maxLength={500} rows={4} required />
              </Field>
            )}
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
