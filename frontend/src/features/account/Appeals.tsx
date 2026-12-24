import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { statusNames } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Header, Section } from '../../shared/ui/Layout'
import { Pager } from '../../shared/ui/Pager'
import { ChallengeFields } from './AuthFields'
import { blankProof, validProof } from './validation'

type Appeal = { id: string; status: string; resolution?: string; message?: string }

function appealStatusLabel(status: string) {
  return status === 'OPEN' ? '待处理' : statusNames[status] || status
}

export function AccountAppeal() {
  const [proof, setProof] = useState(blankProof)
  const [statusMode, setStatusMode] = useState(false)
  const [result, setResult] = useState<Appeal>()
  const action = useAction()
  return (
    <>
      <Header title="账号受限申诉" back="/login" />
      <main className="page stack">
        <Section>
          <button
            className="link-button accent"
            onClick={() => {
              setStatusMode((value) => !value)
              action.clear()
              setResult(undefined)
            }}
          >
            {statusMode ? '提交申诉' : '查询申诉进度'}
          </button>
          <form
            className="form-grid"
            onSubmit={(event) => {
              event.preventDefault()
              const data = new FormData(event.currentTarget)
              void action.run(async () => {
                const id = String(data.get('id') || '')
                const identity = { email: proof.contact, code: proof.code, challenge_id: proof.challenge_id }
                const response = await student.getJson<Appeal>(
                  '/auth/account-appeals' + (statusMode ? '/' + id + '/status' : ''),
                  {
                    method: 'POST',
                    anonymous: true,
                    body: statusMode ? identity : { ...identity, message: data.get('message') },
                  },
                )
                setResult(response)
                setProof(blankProof)
              })
            }}
          >
            <ChallengeFields channel="email" purpose="appeal" proof={proof} onChange={setProof} sendInline />
            {statusMode ? (
              <Field label="申诉编号" required>
                <input name="id" inputMode="numeric" pattern="[0-9]+" required />
              </Field>
            ) : (
              <Field label="申诉说明" required>
                <textarea name="message" rows={4} minLength={10} maxLength={500} required />
              </Field>
            )}
            <Failure error={action.error} />
            <button className="button primary" disabled={!validProof('email', proof) || action.busy}>
              {statusMode ? '查询进度' : '提交申诉'}
            </button>
          </form>
        </Section>
        {result && (
          <Section title="申诉记录">
            <p>
              编号 {result.id} · {appealStatusLabel(result.status)}
            </p>
            {result.resolution && <p>{result.resolution}</p>}
          </Section>
        )}
      </main>
    </>
  )
}

export function Appeals() {
  const [params] = useSearchParams()
  const [offset, setOffset] = useState(0)
  const records = useResource<Appeal[]>(query('/me/appeals', { limit: 20, offset }))
  const action = useAction()
  const [done, setDone] = useState(false)
  const object_id = params.get('object_id')
  const object_type = params.get('object_type')
  return (
    <>
      <Header title="我的申诉" back="/me/help" />
      <main className="page stack">
        {object_id && object_type && !done && (
          <Section title="提交申诉">
            <form
              className="form-grid"
              onSubmit={(event) => {
                event.preventDefault()
                const message = new FormData(event.currentTarget).get('message')
                void action.run(async () => {
                  await student.getJson('/appeals', {
                    method: 'POST',
                    body: { object_id, object_type, message },
                  })
                  setDone(true)
                  records.reload()
                })
              }}
            >
              <Field label="申诉说明" required>
                <textarea name="message" rows={4} minLength={10} maxLength={500} required />
              </Field>
              <Failure error={action.error} />
              <button className="button primary" disabled={action.busy}>
                提交申诉
              </button>
            </form>
          </Section>
        )}
        <Failure error={records.error} retry={records.reload} />
        {records.loading && <Skeleton count={1} />}
        {records.data && !records.data.length && <Empty title="暂无申诉记录" />}
        {records.data?.map((item) => (
          <Section key={item.id} title={appealStatusLabel(item.status)}>
            <p>{item.message}</p>
            {item.resolution && <p>{item.resolution}</p>}
          </Section>
        ))}
        <Pager offset={offset} count={records.data?.length || 0} setOffset={setOffset} />
      </main>
    </>
  )
}
