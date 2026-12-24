import { useEffect, useId, useState } from 'react'
import { ApiError, student } from '../../shared/api'
import { useAction } from '../../shared/hooks'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Icon } from '../../shared/ui/Icon'
import { blankProof, type Channel, type Proof, validContact } from './validation'

export function ChallengeFields({
  channel,
  purpose,
  proof,
  onChange,
  label,
  sendInline = false,
}: {
  channel: Channel
  purpose: string
  proof: Proof
  onChange: (value: Proof) => void
  label?: string
  sendInline?: boolean
}) {
  const [expires, setExpires] = useState(0)
  const [remaining, setRemaining] = useState(0)
  const action = useAction()
  const id = useId()
  useEffect(() => {
    if (!expires) return
    const tick = () => setRemaining(Math.max(0, Math.ceil((expires - Date.now()) / 1000)))
    const timer = window.setInterval(tick, 1000)
    return () => clearInterval(timer)
  }, [expires])
  const start = (seconds: number) => {
    setRemaining(seconds)
    setExpires(Date.now() + seconds * 1000)
  }
  const email = channel === 'email'
  const contactKey = email ? 'email' : 'phone'
  const contactLabel = label || (email ? '邮箱' : '手机号')
  const contactInput = (
    <input
      id={sendInline ? id : undefined}
      type={email ? 'email' : 'tel'}
      autoComplete={email ? 'email' : 'tel-national'}
      disabled={action.busy}
      inputMode={email ? 'email' : 'tel'}
      maxLength={email ? 254 : 14}
      value={proof.contact}
      onChange={(event) => onChange({ ...blankProof, contact: event.target.value.trim() })}
      placeholder={email ? 'name@example.com' : '+86'}
    />
  )
  const sendButton = (
    <button
      type="button"
      className="button"
      disabled={!validContact(channel, proof.contact) || remaining > 0 || action.busy}
      onClick={() =>
        void action.run(async () => {
          try {
            const result = await student.getJson<{ challenge_id: string; resend_after: number }>(
              email ? '/auth/email-challenges' : '/auth/sms-challenges',
              { method: 'POST', anonymous: purpose === 'appeal', body: { purpose, [contactKey]: proof.contact } },
            )
            onChange({ ...proof, code: '', challenge_id: result.challenge_id })
            start(result.resend_after || 60)
          } catch (error) {
            if (error instanceof ApiError && error.retryAfter) start(error.retryAfter)
            throw error
          }
        })
      }
    >
      {remaining ? remaining + ' 秒后可重发' : action.busy ? '发送中…' : '获取验证码'}
    </button>
  )
  return (
    <div className="form-grid">
      {sendInline ? (
        <div className="field">
          <label htmlFor={id}>
            {contactLabel}
            <b aria-hidden="true"> *</b>
          </label>
          <div className="contact-code-row">
            {contactInput}
            {sendButton}
          </div>
        </div>
      ) : (
        <Field label={contactLabel} required>
          {contactInput}
        </Field>
      )}
      <Field label={email ? '邮箱验证码' : '短信验证码'} required>
        <input
          type="text"
          autoComplete="one-time-code"
          inputMode="numeric"
          maxLength={6}
          disabled={action.busy}
          value={proof.code}
          onChange={(event) => onChange({ ...proof, code: event.target.value.replace(/\D/g, '') })}
        />
      </Field>
      {!sendInline && sendButton}
      {(purpose === 'reset' || purpose === 'appeal') && proof.contact && !validContact(channel, proof.contact) && (
        <small className="field-error">请填写有效的邮箱地址</small>
      )}
      {purpose === 'appeal' && proof.challenge_id && (
        <small role="status">验证码已发送，5 分钟内有效。可用于提交申诉或查询进度，仅限使用一次。</small>
      )}
      {purpose === 'reset' && proof.challenge_id && (
        <small role="status">若该邮箱可用于找回，我们已发送验证码。请在 5 分钟内完成验证。</small>
      )}
      <Failure error={action.error} />
    </div>
  )
}

export function PasswordField({
  label,
  value,
  onChange,
  autoComplete,
  minLength,
}: {
  label: string
  value: string
  onChange: (value: string) => void
  autoComplete: string
  minLength?: number
}) {
  const [visible, setVisible] = useState(false)
  const id = useId()
  return (
    <div className="field">
      <label htmlFor={id}>
        {label}
        <b aria-hidden="true"> *</b>
      </label>
      <div className="password-field">
        <input
          id={id}
          type={visible ? 'text' : 'password'}
          autoComplete={autoComplete}
          minLength={minLength}
          maxLength={72}
          value={value}
          onChange={(event) => onChange(event.target.value)}
        />
        <button
          type="button"
          className="password-toggle"
          aria-label={visible ? '隐藏密码' : '显示密码'}
          aria-pressed={visible}
          onClick={() => setVisible((current) => !current)}
        >
          <Icon name={visible ? 'eye' : 'eye-off'} size={18} />
        </button>
      </div>
    </div>
  )
}
