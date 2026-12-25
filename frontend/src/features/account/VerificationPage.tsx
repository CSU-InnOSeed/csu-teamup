import { PublishDate } from '../publish/PublishDate'
import { verificationReason } from '../../shared/errorMessages'
import { type FormEvent, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { statusNames, verificationStatusNames, type Verification, type VerificationRequest } from '../../shared/model'
import { safePath } from '../../shared/navigation'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { ImageUpload } from '../../shared/ui/ImageUpload'
import { Header, Section } from '../../shared/ui/Layout'
import { SecureImage } from '../../shared/ui/Media'
import { Modal } from '../../shared/ui/Modal'
import { SchoolFields } from '../../shared/ui/SchoolFields'
import { ResumeList } from '../recruitment/Resume'
import { SearchResume } from '../discover/SearchResume'
import { toInputDate } from '../publish/form'
import { When } from '../../shared/ui/When'

export function VerificationPage({ reloadMe }: { reloadMe: () => void }) {
  const [params] = useSearchParams()
  const returnTo = safePath(params.get('return_to'), '/me')
  const verification = useResource<Verification>('/me/verification')
  const help = useResource<{ review_hours: string }>('/help')
  const action = useAction()
  const [show, setShow] = useState(false)
  const [selected, setSelected] = useState('')
  const detail = useResource<{
    verification: VerificationRequest
    document: { name: string; student_no: string; note: string }
    asset_ids: string[]
  }>(selected ? '/verification-requests/' + selected : null)
  const latest = verification.data?.requests?.[0]
  return (
    <>
      <Header title="校园认证" back={returnTo} />
      <main className="page stack">
        <ResumeList verified={!!verification.data?.verified} follow={params.get('continue')==='1'} />
        {verification.data && <SearchResume verified={verification.data.verified} source={params.get('discovery')==='1'?returnTo:undefined}/>}
        <Failure error={verification.error} retry={verification.reload} />
        <Failure error={action.error} />
        {verification.loading && <Skeleton count={1} />}
        {verification.data && (
          <Section
            title={
              verification.data.status === 'PENDING'
                ? '校园身份审核中'
                : verificationStatusNames[verification.data.status] ||
                  statusNames[verification.data.status] ||
                  '校园认证'
            }
          >
            {help.data?.review_hours && <p>审核时段 {help.data.review_hours}</p>}
            {verification.data.verified && (
              <p>
                认证有效期至 <When date={verification.data.identity?.valid_until} full />
              </p>
            )}
            {latest?.reason && <p>审核说明 {verificationReason(latest.reason)}</p>}
            {latest?.status === 'PENDING' ? (
              <button
                className="button danger"
                disabled={action.busy}
                onClick={() => {
                  if (window.confirm('撤回这份校园认证申请？'))
                    void action.run(async () => {
                      await student.getJson('/verification-requests/' + latest.id + '/withdraw', {
                        method: 'POST',
                        body: { version: latest.version },
                      })
                      verification.reload()
                      reloadMe()
                    })
                }}
              >
                撤回审核申请
              </button>
            ) : (
              <button className="button primary" onClick={() => setShow((value) => !value)}>
                {show ? '收起认证表单' : verification.data.verified ? '提交续期认证' : '填写认证申请'}
              </button>
            )}
          </Section>
        )}
        {show && (
          <VerificationForm
            onDone={() => {
              setShow(false)
              verification.reload()
              reloadMe()
            }}
          />
        )}
        {verification.data?.requests?.length ? (
          <Section title="认证记录">
            {verification.data.requests.map((item) => (
              <div className="menu-row" key={item.id}>
                <span>{verificationStatusNames[item.status] || statusNames[item.status] || item.status}</span>
                <small>
                  <When date={item.created_at} />
                </small>
                <button className="link-button accent" onClick={() => setSelected(item.id)}>
                  查看
                </button>
              </div>
            ))}
          </Section>
        ) : null}
        {latest && ['REJECTED', 'REVOKED'].includes(verification.data?.status || '') && (
          <Link
            className="button"
            to={query('/me/appeals', { object_type: 'VERIFICATION', object_id: latest.id })}
          >
            提交认证申诉
          </Link>
        )}
        {selected && (
          <Modal title="认证申请材料" onClose={() => setSelected('')}>
            {detail.loading && <Skeleton count={1} />}
            <Failure error={detail.error} retry={detail.reload} />
            {detail.data && (
              <div className="stack">
                <p>姓名 {detail.data.document.name}</p>
                <p>学号 {detail.data.document.student_no}</p>
                <p>证件到期日期 {toInputDate(detail.data.verification.card_expires_at).slice(0, 10) || '未填写'}</p>
                {detail.data.document.note && <p>{detail.data.document.note}</p>}
                <div className="photo-grid">
                  {detail.data.asset_ids?.map((id) => (
                    <SecureImage
                      key={id}
                      path={'/assets/' + id + '/content'}
                      alt="本人提交的认证材料"
                      className="asset-photo"
                    />
                  ))}
                </div>
              </div>
            )}
          </Modal>
        )}
      </main>
    </>
  )
}

function VerificationForm({ onDone }: { onDone: () => void }) {
  const [expires, setExpires] = useState('')
  const today = toInputDate(new Date().toISOString()).slice(0, 10)
  const [school, setSchool] = useState('')
  const [campus, setCampus] = useState('')
  const [ids, setIds] = useState<string[]>([])
  const [uploads, setUploads] = useState(0)
  const [suggest, setSuggest] = useState(false)
  const action = useAction()
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    void action.run(async () => {
      if (!ids.length) throw new Error('请上传至少一张清晰的校园身份证明')
      await student.getJson('/verification-requests', {
        method: 'POST',
        body: {
          school_id: school,
          campus_id: campus,
          name: String(form.get('name')).trim(),
          student_no: String(form.get('student_no')).trim(),
          note: form.get('note'),
          asset_ids: ids,
          consent_version: 'v1',
          card_expires_at: expires ? new Date(expires + 'T23:59:59+08:00').toISOString() : undefined,
        },
      })
      onDone()
    })
  }
  return (
    <>
      <Section title="填写校园身份">
        <form className="form-grid" onSubmit={submit}>
          <SchoolFields
            schoolId={school}
            campusId={campus}
            onSchool={(value) => {
              setSchool(value)
              setCampus('')
            }}
            onCampus={setCampus}
            required
          />
          <button type="button" className="link-button accent" onClick={() => setSuggest(true)}>
            找不到学校或校区
          </button>
          <Field label="真实姓名" required>
            <input name="name" required minLength={2} maxLength={50} autoComplete="name" />
          </Field>
          <Field label="学号" required>
            <input name="student_no" required minLength={2} maxLength={40} autoComplete="off" />
          </Field>
          <PublishDate
            label="证件到期日期（选填）"
            dateOnly
            value={expires}
            onChange={setExpires}
            minDate={today}
            hint="请勿填写发证日期。证件未注明到期日期时，请留空。"
            error={expires && expires < today ? '证件到期日期不能早于今天。' : undefined}
          />
          <Field label="补充说明（选填）">
            <textarea name="note" rows={2} maxLength={300} />
          </Field>
          <ImageUpload
            purpose="VERIFICATION"
            ids={ids}
            onChange={setIds}
            onPendingChange={(delta) => setUploads((count) => count + delta)}
            label="校园身份证明（1–3 张，每张原图不超过 20 MB）"
          />
          <small className="muted">大图会自动缩放。提交前请点开预览，确认姓名、学号和学校名称清晰可读。</small>
          <label className="check-label">
            <input type="checkbox" required />
            我同意将以上信息用于校园身份人工审核
          </label>
          <p className="muted">申请材料仅限本人和具备审核权限的工作人员查看。</p>
          <Failure error={action.error} />
          <button className="button primary" disabled={action.busy || uploads > 0}>
            提交审核
          </button>
        </form>
      </Section>
      {suggest && <SchoolSuggestion close={() => setSuggest(false)} />}
    </>
  )
}

function SchoolSuggestion({ close }: { close: () => void }) {
  const action = useAction()
  const [done, setDone] = useState(false)
  return (
    <Modal title="学校或校区补录" onClose={close}>
      {done ? (
        <p role="status">补录申请已提交，处理结果会通过站内消息通知。</p>
      ) : (
        <form
          className="form-grid"
          onSubmit={(event) => {
            event.preventDefault()
            const data = new FormData(event.currentTarget)
            void action.run(async () => {
              const school = String(data.get('school') || '').trim()
              const campus = String(data.get('campus') || '').trim()
              const city = String(data.get('city') || '').trim()
              if (!school || !city) throw new Error('请填写学校全名和所在城市')
              await student.getJson('/school-suggestions', { method: 'POST', body: { school, campus, city } })
              setDone(true)
            })
          }}
        >
          <Field label="学校全名" required>
            <input name="school" required maxLength={100} />
          </Field>
          <Field label="校区名称">
            <input name="campus" maxLength={100} />
          </Field>
          <Field label="所在城市" required>
            <input name="city" required maxLength={50} />
          </Field>
          <Failure error={action.error} />
          <button className="button primary" disabled={action.busy}>
            提交补录
          </button>
        </form>
      )}
    </Modal>
  )
}
