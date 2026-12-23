import { useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { reportReasons, statusNames } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { ImageUpload } from '../../shared/ui/ImageUpload'
import { Header, Section } from '../../shared/ui/Layout'
import { SecureImage } from '../../shared/ui/Media'
import { Pager } from '../../shared/ui/Pager'
import { When } from '../../shared/ui/When'

type Report = {
  id: string
  status: string
  reason: string
  description: string
  resolution?: string
  context_id?: string
  object_id: string
  object_type: string
  created_at: string
}
export function ReportForm() {
  const [params] = useSearchParams()
  const [ids, setIds] = useState<string[]>([])
  const [uploads, setUploads] = useState(0)
  const action = useAction()
  const navigate = useNavigate()
  const type = params.get('object_type')
  const id = params.get('object_id')
  const context = params.get('context_id')
  const back = (type === 'RECRUITMENT' && id) || context ? '/recruitments/' + (context || id) : '/'
  return (
    <>
      <Header title="提交举报" back={back} />
      <main className="page stack">
        {!id || !/^\d+$/.test(id) || !['RECRUITMENT', 'USER', 'CONTACT'].includes(type || '') ? (
          <Empty title="请选择要举报的对象" />
        ) : (
          <Section>
            <form
              className="form-grid"
              onSubmit={(e) => {
                e.preventDefault()
                const details = Object.fromEntries(new FormData(e.currentTarget))
                void action.run(async () => {
                  const report = await student.getJson<Report>('/reports', {
                    method: 'POST',
                    body: {
                      ...details,
                      object_type: type,
                      object_id: id,
                      context_id: context || '0',
                      asset_ids: ids,
                    },
                  })
                  navigate('/me/reports/' + report.id, { replace: true })
                })
              }}
            >
              <p className="muted">举报信息仅供具备权限的工作人员处理，请勿上传他人的证件或完整通讯录。</p>
              <Field label="举报理由" required>
                <select required name="reason" defaultValue="">
                  <option value="">选择举报理由</option>
                  {Object.entries(reportReasons).map(([value, label]) => (
                    <option value={value} key={value}>
                      {label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="说明" required>
                <textarea name="description" minLength={10} maxLength={500} required rows={4} />
              </Field>
              <ImageUpload
                purpose="REPORT"
                label="证据图片（选填，最多 3 张）"
                ids={ids}
                onChange={setIds}
                onPendingChange={(delta) => setUploads((count) => count + delta)}
              />
              <Failure error={action.error} />
              <button className="button primary" disabled={action.busy || uploads > 0}>
                提交举报
              </button>
            </form>
          </Section>
        )}
      </main>
    </>
  )
}

export function Reports() {
  const { id } = useParams()
  const [offset, setOffset] = useState(0)
  const list = useResource<Report[]>(id ? null : query('/me/reports', { offset, limit: 20 }))
  const detail = useResource<{ report: Report; asset_ids: string[] }>(id ? '/me/reports/' + id : null)
  const report = detail.data?.report
  return (
    <>
      <Header title={id ? '举报详情' : '我的举报'} back={id ? '/me/reports' : '/me'} />
      <main className="page stack">
        <Failure error={detail.error || list.error} retry={id ? detail.reload : list.reload} />
        {(detail.loading || list.loading) && <Skeleton />}
        {list.data && !list.data.length && <Empty title="暂无举报记录" />}
        {list.data?.map((item) => (
          <Link className="panel" key={item.id} to={'/me/reports/' + item.id}>
            <div className="spread">
              <h2>{reportReasons[item.reason]}</h2>
              <span className="badge">
                {item.status === 'OPEN' ? '待处理' : statusNames[item.status] || item.status}
              </span>
            </div>
            <small>
              <When date={item.created_at} />
            </small>
          </Link>
        ))}
        {report && (
          <Section title={reportReasons[report.reason]} className="stack">
            <span className="badge">
              {report.status === 'OPEN' ? '待处理' : statusNames[report.status] || report.status}
            </span>
            <p className="article">{report.description}</p>
            {report.resolution && <p>处理结果 · {report.resolution}</p>}
            <div className="photo-grid">
              {detail.data?.asset_ids?.map((asset) => (
                <SecureImage
                  key={asset}
                  path={'/assets/' + asset + '/content'}
                  alt="举报证据"
                  className="asset-photo"
                />
              ))}
            </div>
          </Section>
        )}
        {!id && <Pager offset={offset} count={list.data?.length || 0} setOffset={setOffset} />}
      </main>
    </>
  )
}
