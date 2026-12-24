import { useState } from 'react'
import { useNavigate } from 'react-router'
import { student } from '../../shared/api'
import { useAction } from '../../shared/hooks'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Header, Section } from '../../shared/ui/Layout'
import { Modal } from '../../shared/ui/Modal'
import { ChallengeFields } from './AuthFields'
import { PasswordDialog } from './PasswordDialog'
import { NotificationSettings } from './NotificationSettings'
import { ChatSettings } from './ChatSettings'
import { blankProof, type Channel, validContact, validProof } from './validation'

export function Settings({
  username,
  email,
  phone,
  reload,
}: {
  username?: string
  email?: string
  phone?: string
  reload: () => void
}) {
  const navigate = useNavigate()
  const [changingPassword, setChangingPassword] = useState(false)
  const [signedOut, setSignedOut] = useState(false)
  const [flow, setFlow] = useState<'bind-phone' | 'bind-email' | 'change' | 'change-email' | 'deletion'>()
  const [old, setOld] = useState(blankProof)
  const [next, setNext] = useState(blankProof)
  const [confirmed, setConfirmed] = useState(false)
  const action = useAction()
  const deletionChannel: Channel = phone ? 'phone' : 'email'
  const phoneFlow = flow === 'bind-phone' || flow === 'change'
  const flowChannel: Channel = flow === 'deletion' ? deletionChannel : 'email'
  const title =
    flow === 'bind-phone'
      ? '绑定手机号'
      : flow === 'bind-email'
        ? '绑定邮箱'
        : flow === 'change'
          ? '更换手机号'
          : flow === 'change-email'
            ? '更换邮箱'
            : '申请注销账号'
  return (
    <>
      <Header title="账号与隐私" back="/me" />
      <main className="page stack">
        <Section title="登录账号">
          <p>{username || '未设置'}</p>
          <small className="muted">用户名用于登录，可在登录页使用用户名或邮箱。</small>
          <div className="inline wrap">
            <button className="button" onClick={() => setChangingPassword(true)}>修改密码</button>
            <button className="button" disabled={action.busy} onClick={() => {
              if (window.confirm('退出其他设备上的麓伴账号？当前设备会保留登录。')) {
                void action.run(async () => {
                  await student.logoutOthers()
                  setSignedOut(true)
                })
              }
            }}>退出其他设备</button>
          </div>
          {signedOut && <small role="status">其他设备已退出，当前设备已保留登录。</small>}
        </Section>
        {changingPassword && <PasswordDialog changing close={() => setChangingPassword(false)} done={() => {
          student.set(null)
          navigate('/login?changed=1', { replace: true })
        }} />}
        <Section title="账号绑定">
          <div className="binding-row">
            <strong>登录邮箱</strong>
            <p>{email || '未绑定'}</p>
            <button
              className="link-button accent"
              onClick={() => {
                setOld(blankProof)
                setNext(blankProof)
                setFlow(email ? 'change-email' : 'bind-email')
              }}
            >
              {email ? '更换邮箱' : '绑定邮箱'}
            </button>
          </div>
          <div className="binding-row">
            <strong>手机号</strong>
            <p>{phone ? phone.replace(/^\+86/, '').replace(/(\d{3})\d{4}(\d{4})$/, '$1****$2') : '未绑定'}</p>
            <button
              className="link-button accent"
              onClick={() => {
                setOld(blankProof)
                setNext(blankProof)
                setFlow(phone ? 'change' : 'bind-phone')
              }}
            >
              {phone ? '更换手机号' : '绑定手机号'}
            </button>
          </div>
          {!email && <small className="muted">绑定邮箱后可用于安全验证，手机号仍可继续使用。</small>}
        </Section>
        <NotificationSettings email={email} />
        <ChatSettings />
        <Section title="账号操作">
          <div className="inline wrap">
            <button
              className="button"
              disabled={action.busy}
              onClick={() =>
                void action.run(async () => {
                  await student.getJson('/auth/logout', { method: 'POST' })
                  student.set(null)
                  navigate('/', { replace: true })
                })
              }
            >
              退出登录
            </button>
            <button
              className="button danger"
              onClick={() => {
                setOld(blankProof)
                setConfirmed(false)
                setFlow('deletion')
              }}
            >
              申请注销
            </button>
          </div>
          <Failure error={action.error} />
        </Section>
        {flow && (
          <Modal title={title} onClose={() => setFlow(undefined)}>
            <div className="form-grid">
              {phoneFlow ? (
                <Field label={flow === 'change' ? '新手机号' : '手机号'}>
                  <input
                    type="tel"
                    autoComplete="tel-national"
                    maxLength={14}
                    placeholder="请输入手机号"
                    value={old.contact}
                    onChange={(e) => setOld({ ...blankProof, contact: e.target.value.trim() })}
                  />
                </Field>
              ) : (
                <ChallengeFields
                  key={flow}
                  channel={flowChannel}
                  purpose={flow === 'change-email' ? 'change_old' : flow === 'deletion' ? 'deletion' : 'bind'}
                  proof={old}
                  onChange={setOld}
                  label={flow === 'change-email' ? '当前登录邮箱' : undefined}
                />
              )}
              {flow === 'change-email' ? (
                <ChallengeFields channel="email" purpose="change_new" proof={next} onChange={setNext} label="新邮箱" />
              ) : null}
              {flow === 'deletion' ? (
                <label className="check-label">
                  <input
                    type="checkbox"
                    checked={confirmed}
                    onChange={(e) => setConfirmed(e.target.checked)}
                  />
                  确认注销，提交后账号将立即冻结并进入清理流程
                </label>
              ) : null}
              <Failure error={action.error} />
              <button
                className={'button ' + (flow === 'deletion' ? 'danger' : 'primary')}
                disabled={
                  (phoneFlow ? !validContact('phone', old.contact) : !validProof(flowChannel, old)) ||
                  (flow === 'change-email' && !validProof('email', next)) ||
                  (flow === 'deletion' && !confirmed) ||
                  action.busy
                }
                onClick={() =>
                  void action.run(async () => {
                    if (flow === 'bind-email') {
                      await student.getJson('/me/email-bind', {
                        method: 'POST',
                        body: { email: old.contact, code: old.code, challenge_id: old.challenge_id },
                      })
                      setFlow(undefined)
                      reload()
                      return
                    }
                    if (flow === 'bind-phone') {
                      await student.getJson('/me/phone-bind', {
                        method: 'POST',
                        body: { phone: old.contact },
                      })
                      setFlow(undefined)
                      reload()
                      return
                    }
                    if (flow === 'change-email') {
                      await student.getJson('/me/email-change', {
                        method: 'POST',
                        body: {
                          old: { email: old.contact, code: old.code, challenge_id: old.challenge_id },
                          new: { email: next.contact, code: next.code, challenge_id: next.challenge_id },
                        },
                      })
                      student.set(null)
                      navigate('/login', { replace: true })
                      return
                    }
                    if (flow === 'change') {
                      await student.getJson('/me/phone-change', {
                        method: 'POST',
                        body: { phone: old.contact },
                      })
                    } else {
                      await student.getJson('/me/deletion-request', {
                        method: 'POST',
                        body: {
                          [deletionChannel]: old.contact,
                          code: old.code,
                          challenge_id: old.challenge_id,
                          confirmed,
                        },
                      })
                    }
                    student.set(null)
                    navigate(flow === 'change' ? '/login' : '/', { replace: true })
                  })
                }
              >
                {flow === 'deletion'
                  ? '确认注销'
                  : flow === 'change' || flow === 'change-email'
                    ? '确认换绑'
                    : '确认绑定'}
              </button>
            </div>
          </Modal>
        )}
      </main>
    </>
  )
}
