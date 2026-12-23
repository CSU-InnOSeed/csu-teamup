import { useEffect, useState } from 'react'
import { Link, useLocation, useSearchParams } from 'react-router'
import { student } from '../../shared/api'
import { useAction, useSession } from '../../shared/hooks'
import { loginPath } from '../../shared/navigation'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Icon } from '../../shared/ui/Icon'
import { ImageUpload } from '../../shared/ui/ImageUpload'
import { Modal } from '../../shared/ui/Modal'

export function FeedbackEntry({ compact = false }: { compact?: boolean }) {
  const session = useSession()
  const { pathname } = useLocation()
  const [params, setParams] = useSearchParams()
  const [open, setOpen] = useState(() => params.get('feedback') === 'new')
  const returnParams = new URLSearchParams(params)
  returnParams.set('feedback', 'new')

  // Consume the login return flag once so switching tabs won't reopen the dialog.
  useEffect(() => {
    if (params.get('feedback') !== 'new') return
    const next = new URLSearchParams(params)
    next.delete('feedback')
    setParams(next, { replace: true })
  }, [params, setParams])

  return (
    <>
      <button
        type="button"
        className={compact ? 'link-button feedback-trigger' : 'button primary'}
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
      >
        <Icon name="message" size={18} />{compact ? '反馈' : '提反馈'}
      </button>
      {open && (session ? (
        <FeedbackDialog onClose={() => setOpen(false)} />
      ) : (
        <Modal title="意见反馈" onClose={() => setOpen(false)} className="feedback-dialog">
          <div className="form-grid">
            <p>登录后即可发送文字或图片，无需校园认证。处理结果会通过站内消息通知你。</p>
            <Link className="button primary" to={loginPath(pathname + '?' + returnParams.toString())}>
              登录后反馈
            </Link>
          </div>
        </Modal>
      ))}
    </>
  )
}

function FeedbackDialog({ onClose }: { onClose: () => void }) {
  const [message, setMessage] = useState('')
  const [images, setImages] = useState<string[]>([])
  const [pending, setPending] = useState(0)
  const [submitted, setSubmitted] = useState<string>()
  const action = useAction()
  const length = Array.from(message).length
  const ready = !pending && !action.busy && length <= 1000 && Boolean(message.trim() || images.length)
  return (
    <Modal
      title={submitted ? '反馈已提交' : '意见反馈'}
      className="feedback-dialog"
      onClose={onClose}
      closeDisabled={action.busy}
    >
      {submitted ? (
        <div className="form-grid feedback-done">
          <p role="status">感谢你的反馈。管理员回复后，你会收到站内消息。</p>
          <Link className="button primary" to={'/me/feedback/' + submitted}>查看这条反馈</Link>
        </div>
      ) : (
        <form className="form-grid feedback-form" onSubmit={(e) => {
          e.preventDefault()
          if (!ready) return
          void action.run(async () => {
            const item = await student.getJson<{ id: string }>('/feedback', {
              method: 'POST', body: { message: message.trim(), asset_ids: images },
            })
            setSubmitted(item.id)
          })
        }}>
          <div className="feedback-step">
            <Field label="问题或建议">
              <textarea
                rows={4}
                placeholder="哪里不太好用？你希望我们怎样改进？"
                aria-invalid={length > 1000}
                aria-describedby="feedback-count"
                value={message}
                disabled={action.busy}
                onChange={(e) => setMessage(e.target.value)}
              />
            </Field>
            <small className="feedback-count" id="feedback-count">
              {length > 1000 && '请删减 ' + (length - 1000) + ' 字，'}{length} / 1000
            </small>
          </div>
          <ImageUpload
            label="图片（最多 3 张，每张原图不超过 20 MB）"
            purpose="FEEDBACK"
            ids={images}
            onChange={setImages}
            onPendingChange={(delta) => setPending((count) => count + delta)}
            disabled={action.busy}
          />
          <p className="feedback-tip">文字和图片至少提供一项。请先遮挡截图中的隐私信息。</p>
          <Failure error={action.error} />
          <div className="dialog-actions feedback-actions">
            <button className="button primary" disabled={!ready}>
              {pending ? '图片上传中…' : action.busy ? '正在提交…' : '提交反馈'}
            </button>
          </div>
        </form>
      )}
    </Modal>
  )
}
