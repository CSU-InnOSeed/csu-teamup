import { useState } from 'react'
import type { TeamSummary } from '../../shared/model'
import { Field } from '../../shared/ui/Field'
import { offeredRoles, roleText } from './roles'

export function RoleSummary({ team, skills = false }: { team: TeamSummary; skills?: boolean }) {
  const roles = offeredRoles(team)
  if (!roles.length) return null
  return (
    <div className="stack">
      <strong className="article">{roles.map(roleText).join('，')}</strong>
      {skills &&
        roles
          .filter((r) => r.skills)
          .map((r) => (
            <small key={r.id} className="article">
              {r.name} · {r.skills}
            </small>
          ))}
    </div>
  )
}

type Choice = {
  team: TeamSummary
  label: string
  selected?: string
  update?: (id: string) => void
  availableOnly?: boolean
  exclude?: string
}

export function RoleChoice({ team, label, selected, update, availableOnly, exclude }: Choice) {
  const roles = offeredRoles(team).filter((r) => r.id !== exclude)
  return (
    <Field label={label} required>
      <select required name="role_id" value={selected} onChange={(e) => update?.(e.target.value)}>
        <option value="">请选择岗位</option>
        {roles.map((r) => (
          <option key={r.id} value={r.id} disabled={availableOnly && !r.remaining}>
            {roleText(r)}
            {r.skills && ' · ' + r.skills}
          </option>
        ))}
      </select>
    </Field>
  )
}

export function JoinRoles({ team, id, setID }: {
  team: TeamSummary
  id: string
  setID: (value: string) => void
}) {
  const [flexible, setFlexible] = useState(false)
  const direct = team.join_mode === 'DIRECT'
  const roles = offeredRoles(team)
  const selected = roles.find((r) => r.id === id)
  const others = roles.filter((r) => r.remaining > 0)
  function select(id: string) {
    setID(id)
    setFlexible(false)
  }
  if (!roles.length)
    return (
      <Field label="意向角色（选填）">
        <input name="intended_role" maxLength={30} placeholder="例如后卫、设计、自习搭子" />
      </Field>
    )
  return (
    <>
      <RoleSummary team={team} />
      <RoleChoice team={team} label="意向角色" selected={id} update={select} />
      {selected && !selected.remaining && (
        <div className="banner stack">
          <strong>
            {roleText(selected)}
            {others.length > 0 && '，仍缺' + others.map((r) => r.name + ' ' + r.remaining + ' 人').join('、')}
          </strong>
          <div className="inline wrap">
            {others.map((r) => (
              <button key={r.id} type="button" className="button" onClick={() => select(r.id)}>
                改报{r.name}
              </button>
            ))}
          </div>
          <small>只想报原角色，可返回详情收藏队伍，关注空位。</small>
        </div>
      )}
      {selected && selected.remaining > 0 && (
        <p>
          本次选择 · {selected.name}
          {selected.skills && ' · ' + selected.skills}
        </p>
      )}
      {direct && selected && !selected.remaining && (
        <small className="field-error">请先改报仍有空位的岗位，确认后加入。</small>
      )}
      {!direct && selected && (
        <label className="check-label">
          <input
            type="checkbox"
            name="flexible"
            checked={flexible}
            required={!selected.remaining}
            onChange={(e) => setFlexible(e.target.checked)}
          />
          {selected.remaining ? '愿意收到调剂提议' : '申请调剂'} · 保留{selected.name}
          意向，收到具体提议后由我确认
        </label>
      )}
    </>
  )
}
