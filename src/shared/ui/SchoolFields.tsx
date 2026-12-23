import { useState } from 'react'
import { query } from '../api'
import { useEntries, useResource } from '../hooks'
import { type Entry } from '../model'
import { Failure } from './Feedback'
import { Field } from './Field'
import { Icon } from './Icon'

export function SchoolFields({
  schoolId,
  campusId,
  onSchool,
  onCampus,
  required,
}: {
  schoolId: string
  campusId: string
  onSchool: (value: string) => void
  onCampus: (value: string) => void
  required?: boolean
}) {
  const [keyword, setKeyword] = useState('')
  const [recent, setRecent] = useState<Entry>()
  const schools = useEntries(query('/schools', { q: keyword }))
  const selected = useEntries(schoolId && !recent && keyword ? '/schools' : null)
  const campuses = useResource<Entry[]>(schoolId ? '/schools/' + schoolId + '/campuses' : null)
  const visible = [...(schools.data || [])]
  const saved = recent?.id === schoolId ? recent : selected.data?.find((item) => item.id === schoolId)
  if (saved && !visible.some((item) => item.id === saved.id)) visible.unshift(saved)
  return (
    <>
      <Field label="搜索学校">
        <span className="search-box">
          <Icon name="search" size={17} />
          <input
            type="search"
            maxLength={50}
            aria-label="搜索学校"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder="输入学校名称"
          />
        </span>
      </Field>
      <div className="columns">
        <Field required={required} label="学校">
          <select
            required={required}
            value={schoolId}
            onChange={(e) => {
              setRecent(visible.find((item) => item.id === e.target.value))
              onSchool(e.target.value)
            }}
          >
            <option value="">请选择学校</option>
            {visible.map((item) => (
              <option key={item.id} value={item.id}>
                {item.name}
              </option>
            ))}
          </select>
        </Field>
        <Field required={required} label="校区">
          <select
            required={required}
            disabled={!schoolId || campuses.loading}
            value={campusId}
            onChange={(e) => onCampus(e.target.value)}
          >
            <option value="">{required ? '请选择校区' : '全部校区'}</option>
            {(campuses.data || []).map((item) => (
              <option key={item.id} value={item.id}>
                {item.name}
              </option>
            ))}
          </select>
        </Field>
      </div>
      <Failure
        error={schools.error || selected.error}
        retry={() => {
          schools.reload()
          selected.reload()
        }}
      />
      <Failure error={campuses.error} retry={campuses.reload} />
    </>
  )
}
