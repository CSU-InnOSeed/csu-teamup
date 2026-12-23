import { Link, useLocation, useParams } from 'react-router'
import { admin } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'
import { Modal } from '../../shared/ui/Modal'
import { AdminTitle, Table } from './components'

export function CreateAdmin({ close, done }: { close: () => void; done: () => void }) {
  const action = useAction()
  return (
    <Modal title="新增管理员" onClose={close}>
      <form
        className="form-grid"
        onSubmit={(e) => {
          e.preventDefault()
          const body = Object.fromEntries(new FormData(e.currentTarget))
          void action.run(async () => {
            await admin.getJson('/admins', { method: 'POST', body })
            done()
          })
        }}
      >
        <Field label="管理员用户名" required>
          <input name="username" required minLength={3} maxLength={64} />
        </Field>
        <Field label="临时密码" required>
          <input
            name="password"
            type="password"
            autoComplete="new-password"
            required
            minLength={12}
            maxLength={72}
          />
        </Field>
        <Failure error={action.error} />
        <button className="button primary" disabled={action.busy}>
          创建
        </button>
      </form>
    </Modal>
  )
}

export function AdminRoles() {
  const location = useLocation()
  const { id } = useParams()
  const base = '/admins/' + id + '/roles'
  const source = useResource<{ assigned: { role: string }[] | null; definitions: Record<string, string[]> }>(
    base,
    admin,
  )
  const action = useAction()
  return (
    <>
      <AdminTitle title="管理员角色">
        <Link className="button" to={{ pathname: '/admin/admins', search: location.search }}>
          返回列表
        </Link>
      </AdminTitle>
      <Failure error={source.error} retry={source.reload} />
      <Failure error={action.error} />
      {source.loading && <Skeleton count={1} />}
      {source.data && (
        <Section>
          <Table headings={['角色', '权限', '操作']}>
            {Object.entries(source.data.definitions).map(([role, permissions]) => {
              const assigned = source.data?.assigned?.some((item) => item.role === role)
              return (
                <tr key={role}>
                  <td>{role}</td>
                  <td>{permissions.join('、')}</td>
                  <td>
                    <button
                      className={'button ' + (assigned ? 'danger' : '')}
                      disabled={action.busy}
                      onClick={() => {
                        if (window.confirm((assigned ? '撤销 ' : '授予 ') + role + ' 角色？'))
                          void action.run(async () => {
                            await admin.getJson(base + '/' + role, { method: assigned ? 'DELETE' : 'PUT' })
                            source.reload()
                          })
                      }}
                    >
                      {assigned ? '撤销角色' : '授予角色'}
                    </button>
                  </td>
                </tr>
              )
            })}
          </Table>
        </Section>
      )}
    </>
  )
}
