import { useState } from 'react'
import { student } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'

const options = [
  ['verification', '校园认证结果'],
  ['results', '申请处理与入队结果'],
  ['schedule', '活动取消或改期'],
  ['applications', '收到申请或催办（15 分钟内合并）'],
  ['chat', '私聊 30 分钟未读时提醒'],
  ['invitations', '收到定向邀请'],
  ['offers', '候补名额待确认'],
  ['favorites', '收藏队伍的截止与空位变化'],
  ['subscriptions', '订阅的新招募'],
  ['starts', '活动即将开始'],
] as const

export type Preferences = Record<(typeof options)[number][0] | 'quiet', boolean> & { from: string; until: string }
const path = '/me/notification-preferences'

export function NotificationSettings({ email }: { email?: string }) {
  const [open, setOpen] = useState(false)
  const settings = useResource<Preferences>(open ? path : null)
  const [draft, setDraft] = useState<Preferences>()
  const [saved, setSaved] = useState(false)
  const action = useAction()
  const form = draft ?? settings.data
  function change(values: Partial<Preferences>) {
    if (form) setDraft({ ...form, ...values })
    setSaved(false)
  }
  return (
    <Section title="通知偏好">
      <p className="muted">{email ? '发送到 ' + email.replace(/^(.).*@/, '$1***@') : '请先在上方绑定邮箱以接收提醒。'}</p>
      <button className="link-button accent" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? '收起邮件设置' : '管理邮件提醒'}
      </button>
      {open && <>
        <Failure error={settings.error} retry={settings.reload} />
        {!form && settings.loading && <Skeleton count={1} />}
        {form && <form className="form-grid" onSubmit={event => {
          event.preventDefault()
          void action.run(async () => {
            await student.getJson(path, { method: 'PUT', body: form })
            setSaved(true)
          })
        }}>
          <small>取消勾选后仍能查看站内通知。验证码和密码变更回执始终发送。</small>
          <fieldset className="mail-options" disabled={action.busy}>
            {options.map(([key, label]) => <label key={key} className="check-label">
              <input type="checkbox" checked={form[key]} onChange={e => change({ [key]: e.target.checked })} />
              {label}
            </label>)}
            <label className="check-label">
              <input type="checkbox" checked={form.quiet} onChange={e => change({ quiet: e.target.checked })} />
              邮件免打扰（北京时间）
            </label>
            {form.quiet && <>
              <div className="mail-hours">
                <Field label="开始"><input required type="time" value={form.from} onChange={e => change({from: e.target.value})} /></Field>
                <Field label="结束"><input required type="time" value={form.until} onChange={e => change({until: e.target.value})} /></Field>
              </div>
              <small>{form.from === form.until ? '请选择不同的起止时间。' :
                '时段内的业务邮件将延至' + (form.from > form.until ? '次日' : '') + form.until + '，已过期的提醒不再发送。'}</small>
            </>}
          </fieldset>
          <Failure error={action.error} />
          <button className="button primary" disabled={action.busy || !form.from || !form.until || form.from === form.until}>
            保存通知偏好
          </button>
          {saved && <small role="status">通知偏好已保存</small>}
        </form>}
      </>}
    </Section>
  )
}
