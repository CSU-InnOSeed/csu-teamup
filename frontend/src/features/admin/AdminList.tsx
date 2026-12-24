import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { admin, query } from '../../shared/api'
import { useEntries, useResource } from '../../shared/hooks'
import { categoryNames } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'
import { Pager } from '../../shared/ui/Pager'
import { ReasonModal } from '../../shared/ui/ReasonModal'
import { SuggestionReview } from './SuggestionReview'
import { nav } from './navigation'
import { CreateAdmin } from './AdminRoles'
import { AdminTitle, Table } from './components'
import { cell, listConfig, type ListKind, type ListRow } from './listConfig'

type RowAction = {
  path: string
  label: string
  required?: boolean
  property?: string
  method?: string
  body?: unknown
  target?: string
}
export function AdminList({ kind }: { kind: ListKind }) {
  const [openedAt] = useState(() => Date.now())
  const config = listConfig[kind]
  const title = nav.find(([path]) => path === kind)?.[1] || '清理任务'
  const [search, setSearch] = useSearchParams()
  const selected = search.get('status')
  const status = selected !== null && Object.hasOwn(config.statuses || {}, selected)
    ? selected
    : config.defaultStatus || ''
  const pageStart = Number(search.get('offset'))
  const offset = Number.isSafeInteger(pageStart) && pageStart > 0 && pageStart % 20 === 0 ? pageStart : 0
  const [audit, setAudit] = useState<Record<string, string>>({})
  const params = kind === 'recruitments'
    ? Object.fromEntries(['category', 'school_id', 'city_id'].filter((key) => search.get(key)).map((key) => [key, search.get(key)!]))
    : audit
  function setOffset(value: number, nextStatus = status, fields = params) {
    setSearch({
      ...(kind === 'recruitments' ? fields : {}),
      ...(nextStatus || config.defaultStatus ? { status: nextStatus } : {}),
      ...(value ? { offset: String(value) } : {}),
    }, { replace: true })
  }
  const [myAudit, setMyAudit] = useState(true)
  const [choice, setChoice] = useState<RowAction>()
  const [suggestion, setSuggestion] = useState<ListRow>()
  const [notice, setNotice] = useState('')
  const [creating, setCreating] = useState(false)
  const cities = useEntries(kind === 'recruitments' ? '/cities' : null, admin)
  const schools = useEntries(kind === 'recruitments' ? '/schools' : null, admin)
  const path = kind === 'jobs' ? '/jobs/assets' : kind === 'audit' && myAudit ? '/audit/mine' : '/' + kind
  const state = useResource<(ListRow | { recruitment: ListRow })[]>(
    query(path, { status, offset, limit: 21, ...params, actor_id: myAudit ? undefined : params.actor_id }),
    admin,
    kind === 'feedback' ? 30000 : 0,
  )
  const rows = (state.data || [])
    .slice(0, 20)
    .map((item) =>
      'recruitment' in item && typeof item.recruitment === 'object' && item.recruitment
        ? item.recruitment
        : (item as ListRow),
    )
  const detail = ['verification-requests', 'recruitments', 'reports', 'feedback', 'admins'].includes(kind)
  function actions(row: ListRow): RowAction[] {
    const base = '/' + kind + '/' + row.id
    if (kind === 'users')
      return [
        ...(row.status === 'ACTIVE'
          ? [
              ...(row.pending_username && row.username_request_id
                ? ['approve', 'reject'].map((decision) => ({
                    path: base + '/username-review',
                    label: (decision === 'approve' ? '通过' : '驳回') + '改名为「' + row.pending_username + '」',
                    body: { request_id: row.username_request_id, decision },
                  }))
                : []),
              { path: base + '/disable', label: '禁用', required: true },
              { path: base + '/revoke-sessions', label: '撤销会话' },
            ]
          : []),
        ...(row.status === 'DISABLED' ? [{ path: base + '/restore', label: '恢复' }] : []),
        ...(row.status === 'DELETION_PENDING'
          ? [{ path: base + '/complete-deletion', label: '标记完成注销' }]
          : []),
      ]
    if (kind === 'appeals')
      return row.status === 'RESOLVED'
        ? []
        : [{ path: base + '/resolve', label: '填写结论', property: 'resolution', required: true }]
    if (kind === 'jobs') return [{ path: '/jobs/assets/' + row.id + '/retry', label: '重试清理', body: {} }]
    if (kind === 'admins')
      return [
        {
          path: base,
          label: row.status === 'ACTIVE' ? '停用' : '启用',
          method: 'PATCH',
          body: { enabled: row.status !== 'ACTIVE' },
        },
      ]
    return []
  }
  return (
    <>
      <AdminTitle title={title}>
        {kind === 'admins' && (
          <button className="button primary" onClick={() => setCreating(true)}>
            新增管理员
          </button>
        )}
      </AdminTitle>
      <Section>
        <form
          className="admin-filter"
          key={kind + myAudit}
          onSubmit={(event) => {
            event.preventDefault()
            const fields = Object.fromEntries(
              Array.from(new FormData(event.currentTarget), ([key, value]) => [key, String(value).trim()]),
            )
            if (kind === 'audit') setAudit(fields)
            setOffset(0, status, fields)
          }}
        >
          {config.statuses && (
            <Field label="状态">
              <select
                value={status}
                onChange={(e) => {
                  setNotice('')
                  setOffset(0, e.target.value)
                }}
              >
                {Object.entries(config.statuses).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </Field>
          )}
          {kind === 'recruitments' && (
            <>
              <Field label="分类">
                <select name="category" defaultValue={params.category}>
                  <option value="">全部分类</option>
                  {Object.entries(categoryNames).map(([code, label]) => (
                    <option key={code} value={code}>
                      {label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="学校">
                <select key={String(schools.loading)} name="school_id" defaultValue={params.school_id}>
                  <option value="">全部学校</option>
                  {schools.data?.map((school) => (
                    <option key={school.id} value={school.id}>
                      {school.name}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="城市">
                <select key={String(cities.loading)} name="city_id" defaultValue={params.city_id}>
                  <option value="">全部城市</option>
                  {cities.data?.map((city) => (
                    <option key={city.id} value={city.id}>
                      {city.name}
                    </option>
                  ))}
                </select>
              </Field>
              <button className="button">查询</button>
            </>
          )}
          {kind === 'audit' && (
            <>
              <Field label="可查询范围">
                <select
                  value={myAudit ? 'mine' : 'all'}
                  onChange={(e) => {
                    setMyAudit(e.target.value === 'mine')
                    setOffset(0)
                    setAudit({})
                  }}
                >
                  <option value="mine">本人操作</option>
                  <option value="all">全局审计</option>
                </select>
              </Field>
              {!myAudit && (
                <Field label="操作人编号">
                  <input name="actor_id" inputMode="numeric" pattern="[0-9]*" />
                </Field>
              )}
              <Field label="对象编号">
                <input name="object_id" inputMode="numeric" pattern="[0-9]*" />
              </Field>
              <Field label="动作">
                <input name="action" />
              </Field>
              <button className="button">查询</button>
            </>
          )}
          {!['audit', 'recruitments'].includes(kind) && (
            <button type="button" className="button" onClick={state.reload}>
              刷新
            </button>
          )}
        </form>
        {notice && (
          <p className="banner" role="status">
            {notice}
          </p>
        )}
        <Failure error={state.error} retry={state.reload} />
        {state.loading && <Skeleton count={1} />}
        {!state.error && state.data && !rows.length && <Empty title="暂无符合条件的记录" />}
        {!state.error && rows.length > 0 && (
          <Table
            headings={[...config.fields.map(([, caption]) => caption), ...(kind === 'audit' ? [] : ['操作'])]}
          >
            {rows.map((row) => (
              <tr
                key={row.id}
                className={
                  kind === 'verification-requests' &&
                  row.status === 'PENDING' &&
                  openedAt - Date.parse(String(row.created_at)) > 86400000
                    ? 'overdue'
                    : ''
                }
              >
                {config.fields.map(([key]) => (
                  <td key={key}>{cell(key, row[key], kind)}</td>
                ))}
                {kind !== 'audit' && (
                  <td>
                    <div className="inline wrap">
                      {kind === 'school-suggestions' && row.status === 'OPEN' && (
                        <button
                          className="link-button accent"
                          onClick={() => {
                            setNotice('')
                            setSuggestion(row)
                          }}
                        >
                          处理补录
                        </button>
                      )}
                      {detail && (
                        <Link className="link-button accent" to={{ pathname: '/admin/' + kind + '/' + row.id, search: search.toString() }}>
                          查看
                        </Link>
                      )}
                      {actions(row).map((item) => (
                        <button
                          key={item.path + item.label}
                          className="link-button accent"
                          onClick={() => {
                            setNotice('')
                            setChoice({
                              ...item,
                              target:
                                String(row.username || row.nickname || title) + '（编号 ' + row.id + '）',
                            })
                          }}
                        >
                          {item.label}
                        </button>
                      ))}
                    </div>
                  </td>
                )}
              </tr>
            ))}
          </Table>
        )}
        <Pager
          offset={offset}
          count={rows.length}
          hasNext={(state.data?.length || 0) > 20}
          setOffset={(value) => {
            setNotice('')
            setOffset(value)
          }}
        />
      </Section>
      {suggestion && (
        <SuggestionReview
          row={suggestion}
          close={() => setSuggestion(undefined)}
          done={() => {
            setSuggestion(undefined)
            setNotice('已处理「' + suggestion.school + '」的补录申请，结果已发送给申请人。')
            if (status === 'OPEN' && rows.length === 1 && offset) setOffset(offset - 20)
            else state.reload()
          }}
        />
      )}
      {choice && (
        <ReasonModal
          title={choice.label + ' · ' + choice.target}
          caption={'确认' + choice.label}
          fieldLabel={choice.body ? null : choice.property === 'resolution' ? '处理结论' : '原因'}
          close={() => setChoice(undefined)}
          required={choice.required}
          submit={async (reason) => {
            await admin.getJson(choice.path, {
              method: choice.method || 'POST',
              body: choice.body || { [choice.property || 'reason']: reason },
            })
            setNotice(choice.target + ' 已完成' + choice.label)
            setChoice(undefined)
            state.reload()
          }}
        />
      )}
      {creating && (
        <CreateAdmin
          close={() => setCreating(false)}
          done={() => {
            setCreating(false)
            state.reload()
          }}
        />
      )}
    </>
  )
}
