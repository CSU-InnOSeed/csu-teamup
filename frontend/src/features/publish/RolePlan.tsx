import type { CompetitionRole, RecruitInput, Recruitment } from '../../shared/model'
import { Field } from '../../shared/ui/Field'
import { rolePreview } from '../recruitment/roles'

type Props = { form: RecruitInput; source?: Recruitment }

export function RolePreview({ form, source }: Props) {
  if (form.category !== 'COMPETITION' || !form.role_plan?.length) return null
  const { owner, external, spare, unassigned } = rolePreview(form, source)
  return (
    <div className="banner stack">
      <strong>
        总人数 {form.capacity} · 队长{owner ? '负责' + owner.name : '暂不分岗'} · 队外已确认{' '}
        {form.external_count} 人
      </strong>
      {form.role_plan.map((role, i) => (
        <p key={i} className="article">
          {role.name || '角色 ' + (i + 1)} · 计划 {role.target} 人{role.owner && ' · 含队长'} · 队外{' '}
          {role.external_count} 人 {role.skills && ' · ' + role.skills}
        </p>
      ))}
      <small>
        未分岗 {Math.max(0, unassigned)} 人，含队外未分配 {Math.max(0, external)} 人 · 通用空位{' '}
        {Math.max(0, spare)} 席
      </small>
    </div>
  )
}

export function RolePlan({ form, source, update }: Props & { update: (plan: CompetitionRole[]) => void }) {
  const roles = form.role_plan || []
  const { errors } = rolePreview(form, source)
  const add = () => update([...roles, { name: '', target: 1, external_count: 0 }])
  const change = (index: number, fields: Partial<CompetitionRole>) =>
    update(roles.map((r, i) => (index === i ? { ...r, ...fields } : r)))
  const occupied = (role: CompetitionRole) => {
    const r = source?.role_availability?.find((r) => r.id === role.id)
    return r ? r.members - Number(!!r.owner) + r.reserved : 0
  }
  return (
    <div className="stack" id="field-role_plan">
      <label className="inline">
        <input
          type="checkbox"
          checked={!!roles.length}
          disabled={roles.some(occupied)}
          onChange={(e) => (e.target.checked ? add() : update([]))}
        />
        按角色招募
      </label>
      {roles.length > 0 && (
        <>
          <small>计划人数包含已分岗的队长、成员与队外同学。其余空位可选「暂不分岗」。</small>
          {source && !source.role_plan?.length && (
            <p>
              现有 {source.confirmed_count - source.external_count}{' '}
              名队员暂不分岗。请先核对人数，成员转岗须本人同意。
            </p>
          )}
          {roles.map((r, i) => (
            <fieldset key={r.id || i} className="form-grid">
              <legend>岗位 {i + 1}</legend>
              <div className="columns">
                <Field label="角色名" required>
                  <input
                    maxLength={30}
                    value={r.name}
                    onChange={(e) => change(i, { name: e.target.value })}
                  />
                </Field>
                <Field label="计划人数" required>
                  <input
                    type="number"
                    min="1"
                    max="100"
                    value={r.target || ''}
                    onChange={(e) => change(i, { target: Number(e.target.value) })}
                  />
                </Field>
              </div>
              <Field label="技能要求（选填）">
                <input
                  maxLength={200}
                  value={r.skills || ''}
                  onChange={(e) => change(i, { skills: e.target.value })}
                />
              </Field>
              {(form.external_count > 0 || r.external_count > 0) && (
                <Field label="队外已分配人数">
                  <input
                    type="number"
                    min="0"
                    max={form.external_count}
                    value={r.external_count}
                    onChange={(e) => change(i, { external_count: Number(e.target.value) })}
                  />
                </Field>
              )}
              {errors[i] && <small className="field-error">{errors[i]}</small>}
              <div className="inline wrap">
                <label className="inline">
                  <input
                    type="checkbox"
                    checked={!!r.owner}
                    onChange={(e) =>
                      update(roles.map((r, j) => ({ ...r, owner: i === j && e.target.checked })))
                    }
                  />
                  队长担任此角色
                </label>
                {occupied(r) > 0 ? (
                  <small>已有成员或留位，暂不可删除</small>
                ) : (
                  <button
                    type="button"
                    className="link-button danger"
                    onClick={() => update(roles.filter((_, j) => j !== i))}
                  >
                    删除岗位
                  </button>
                )}
              </div>
            </fieldset>
          ))}
          <button type="button" className="button" disabled={roles.length >= 100} onClick={add}>
            添加岗位
          </button>
          <RolePreview form={form} source={source} />
        </>
      )}
    </div>
  )
}
