import { Link, useNavigate } from 'react-router'
import { admin } from '../../shared/api'
import { useAction } from '../../shared/hooks'
import { BrandMark } from '../../shared/ui/BrandMark'
import { Failure } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'

export function AdminLogin() {
  const navigate = useNavigate()
  const action = useAction()
  return (
    <main className="admin-auth">
      <Section>
        <h1 className="admin-brand"><BrandMark /><span>运营后台登录</span></h1>
        <form
          className="form-grid"
          onSubmit={(event) => {
            event.preventDefault()
            const data = Object.fromEntries(new FormData(event.currentTarget))
            void action.run(async () => {
              await admin.login('/auth/login', data)
              navigate('/admin', { replace: true })
            })
          }}
        >
          <Field label="管理员账号" required>
            <input name="username" autoComplete="username" required maxLength={64} />
          </Field>
          <Field label="密码" required>
            <input name="password" type="password" autoComplete="current-password" required />
          </Field>
          <Failure error={action.error} />
          <button className="button primary" disabled={action.busy}>
            登录后台
          </button>
          <Link className="link-button" to="/">
            返回学生端
          </Link>
        </form>
      </Section>
    </main>
  )
}
export function AdminPassword({ first }: { first?: boolean }) {
  const navigate = useNavigate()
  const action = useAction()
  const form = (
    <Section>
      {first && <h1 className="admin-brand"><BrandMark /><span>运营后台</span></h1>}
      <h2>{first ? '首次登录，请更换初始密码' : '修改密码'}</h2>
      <form
        className="form-grid"
        onSubmit={(e) => {
          e.preventDefault()
          const { current_password, new_password, confirmation } = Object.fromEntries(
            new FormData(e.currentTarget),
          )
          void action.run(async () => {
            if (confirmation !== new_password) throw new Error('两次输入的新密码不一致')
            await admin.getJson('/auth/password', {
              method: 'POST',
              body: { current_password, new_password },
            })
            admin.set(null)
            navigate('/admin', { replace: true })
          })
        }}
      >
        <Field label="当前密码" required>
          <input name="current_password" type="password" autoComplete="current-password" required />
        </Field>
        <Field label="新密码（至少 12 字符）" required>
          <input
            name="new_password"
            type="password"
            autoComplete="new-password"
            required
            minLength={12}
            maxLength={72}
          />
        </Field>
        <Field label="确认新密码" required>
          <input
            name="confirmation"
            type="password"
            autoComplete="new-password"
            required
            minLength={12}
            maxLength={72}
          />
        </Field>
        <Failure error={action.error} />
        <button className="button primary" disabled={action.busy}>
          更新密码并重新登录
        </button>
      </form>
    </Section>
  )
  return first ? <main className="admin-auth">{form}</main> : form
}
