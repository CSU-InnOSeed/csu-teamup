import { useState } from 'react'
import { admin, query } from '../../shared/api'
import { useAction, useEntries, useResource } from '../../shared/hooks'
import { type Category, type Entry } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section } from '../../shared/ui/Layout'
import { Modal } from '../../shared/ui/Modal'
import { Pager } from '../../shared/ui/Pager'
import { AdminTitle, Table } from './components'

type DictionaryKind = 'cities' | 'schools' | 'campuses' | 'categories'
const dictionaries: Record<DictionaryKind, string> = {
  cities: '城市',
  schools: '学校',
  campuses: '校区',
  categories: '分类',
}
type DictionaryEntry = Partial<Entry> & Partial<Category>
export function Dictionary() {
  const [kind, setKind] = useState<DictionaryKind>('cities')
  const [school, setSchool] = useState('')
  const [keyword, setKeyword] = useState('')
  const [offset, setOffset] = useState(0)
  const [edit, setEdit] = useState<DictionaryEntry>()
  const schools = useEntries(kind === 'campuses' ? '/schools' : null, admin)
  const cities = useEntries(kind === 'campuses' ? '/cities' : null, admin)
  const paginated = kind === 'schools' || kind === 'cities'
  const path =
    kind === 'campuses'
      ? school
        ? '/schools/' + school + '/campuses'
        : null
      : query('/' + kind, { offset, limit: 20, q: kind === 'schools' ? keyword : '' })
  const entries = useResource<DictionaryEntry[]>(path, admin)
  return (
    <>
      <AdminTitle title="学校与分类">
        {kind !== 'categories' && (
          <button
            className="button primary"
            disabled={kind === 'campuses' && !school}
            onClick={() => setEdit({ enabled: true })}
          >
            新增{dictionaries[kind]}
          </button>
        )}
      </AdminTitle>
      <Section>
        <div className="admin-filter">
          <Field label="字典">
            <select
              value={kind}
              onChange={(e) => {
                setKind(e.target.value as DictionaryKind)
                setOffset(0)
                setEdit(undefined)
              }}
            >
              {Object.entries(dictionaries).map(([key, label]) => (
                <option key={key} value={key}>
                  {label}
                </option>
              ))}
            </select>
          </Field>
          {kind === 'campuses' && (
            <Field label="学校">
              <select value={school} onChange={(e) => setSchool(e.target.value)}>
                <option value="">选择学校</option>
                {schools.data?.map((entry) => (
                  <option key={entry.id} value={entry.id}>
                    {entry.name}
                  </option>
                ))}
              </select>
            </Field>
          )}
          {kind === 'schools' && (
            <Field label="搜索学校">
              <input
                type="search"
                value={keyword}
                maxLength={50}
                onChange={(e) => {
                  setKeyword(e.target.value)
                  setOffset(0)
                }}
              />
            </Field>
          )}
        </div>
        <Failure
          error={entries.error || schools.error || cities.error}
          retry={() => {
            entries.reload()
            schools.reload()
            cities.reload()
          }}
        />
        {entries.loading && <Skeleton count={1} />}
        {path && entries.data?.length === 0 && <Empty title="暂无字典记录" />}
        {kind === 'campuses' && !school && <Empty title="请选择学校查看校区" />}
        {!!entries.data?.length && (
          <Table headings={['名称', ...(kind === 'campuses' ? ['归属城市'] : []), '状态', '操作']}>
            {entries.data.map((entry) => (
              <tr key={entry.id || entry.code}>
                <td>{entry.name}</td>
                {kind === 'campuses' && (
                  <td>{cities.data?.find((city) => city.id === entry.city_id)?.name || entry.city_id}</td>
                )}
                <td>{entry.enabled ? '已启用' : '已停用'}</td>
                <td>
                  <button className="link-button accent" onClick={() => setEdit(entry)}>
                    编辑
                  </button>
                </td>
              </tr>
            ))}
          </Table>
        )}
        {paginated && <Pager offset={offset} count={entries.data?.length || 0} setOffset={setOffset} />}
      </Section>
      {edit && (
        <EditDictionary
          close={() => setEdit(undefined)}
          complete={() => {
            setEdit(undefined)
            entries.reload()
            schools.reload()
            cities.reload()
          }}
          entry={edit}
          kind={kind}
          school={school}
          cities={cities.data || []}
        />
      )}
    </>
  )
}

function EditDictionary({
  kind,
  school,
  entry,
  cities,
  close,
  complete,
}: {
  kind: DictionaryKind
  school: string
  entry: DictionaryEntry
  cities: Entry[]
  close: () => void
  complete: () => void
}) {
  const [city, setCity] = useState(entry.city_id || '')
  const [confirmed, setConfirmed] = useState(false)
  const isCampus = kind === 'campuses'
  const changed = Boolean(isCampus && entry.id && city !== entry.city_id)
  const impact = useResource<{ active_identity_snapshots: number; recruitment_snapshots: number }>(
    changed ? '/campuses/' + entry.id + '/impact' : null,
    admin,
  )
  const action = useAction()
  const key = entry.id || entry.code
  return (
    <Modal title={(key ? '编辑' : '新增') + dictionaries[kind]} onClose={close}>
      <form
        className="form-grid"
        onSubmit={(e) => {
          e.preventDefault()
          const data = new FormData(e.currentTarget)
          void action.run(async () => {
            await admin.getJson('/' + kind + (key ? '/' + key : ''), {
              method: key ? 'PATCH' : 'POST',
              body: {
                name: String(data.get('name') || '').trim(),
                enabled: data.has('enabled'),
                school_id: isCampus ? school : undefined,
                city_id: isCampus ? city : undefined,
                confirm_city_change: changed && confirmed,
              },
            })
            complete()
          })
        }}
      >
        <Field label="名称" required>
          <input name="name" defaultValue={entry.name} required maxLength={100} />
        </Field>
        {isCampus && (
          <Field label="归属城市" required>
            <select
              value={city}
              required
              onChange={(e) => {
                setCity(e.target.value)
                setConfirmed(false)
              }}
            >
              <option value="">选择城市</option>
              {cities.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </select>
          </Field>
        )}
        <label className="check-label">
          <input name="enabled" type="checkbox" defaultChecked={entry.enabled} />
          启用
        </label>
        {changed && (
          <>
            <Failure error={impact.error} retry={impact.reload} />
            {impact.loading && <p>正在查询归属变更影响…</p>}
            {impact.data && (
              <label className="check-label">
                <input type="checkbox" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} />
                已确认影响范围：{impact.data.active_identity_snapshots} 条有效身份归属和{' '}
                {impact.data.recruitment_snapshots} 条招募历史归属。
              </label>
            )}
          </>
        )}
        <Failure error={action.error} />
        <button
          className="button primary"
          disabled={action.busy || (changed && (!confirmed || !impact.data))}
        >
          保存字典
        </button>
      </form>
    </Modal>
  )
}
