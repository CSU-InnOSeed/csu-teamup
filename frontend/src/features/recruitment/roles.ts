import type { CompetitionRole, RecruitInput, Recruitment, RoleSeat, TeamSummary } from '../../shared/model'

export const roleText = (role: RoleSeat) => {
  const reserved = role.reserved ? role.name + ' ' + role.reserved + ' 席待确认' : ''
  if (role.id === 'general' && role.remaining)
    return ['暂不分岗 · 余 ' + role.remaining + ' 席', reserved].filter(Boolean).join('，')
  if (role.remaining) return [role.name + '缺 ' + role.remaining, reserved].filter(Boolean).join('，')
  return reserved || role.name + '已齐'
}

export const offeredRoles = (team: TeamSummary) =>
  team.role_availability?.filter(
    (r) => r.id !== 'general' || r.target > r.external_count + Number(!!r.owner),
  ) ?? []

export const isFull = (team: TeamSummary, id?: string) =>
  !!team.role_availability?.length && !team.role_availability.some((r) => r.id === id && r.remaining > 0)

export const rolePlanNames = (roles?: CompetitionRole[]) =>
  roles
    ?.map((r) =>
      [
        r.name + ' ' + r.target + ' 人',
        r.skills,
        r.owner && '含队长',
        r.external_count && '队外 ' + r.external_count + ' 人',
      ]
        .filter(Boolean)
        .join(' · '),
    )
    .join('、') || '未启用'

export function rolePreview(form: RecruitInput, source?: Recruitment) {
  const roles = form.role_plan || []
  const current = source?.role_availability || []
  const owner = roles.find((r) => r.owner)
  const otherMembers = (source ? source.confirmed_count - source.external_count : 1) - 1
  const assigned = current
    .filter((r) => r.id !== 'general')
    .reduce((n, r) => n + r.members - Number(!!r.owner), 0)
  const held = current.find((r) => r.id === 'general')?.reserved || 0
  const external = form.external_count - roles.reduce((n, r) => n + r.external_count, 0)
  const general = form.capacity - roles.reduce((n, r) => n + r.target, 0)
  const unassigned = otherMembers - assigned + Number(!owner) + external
  const spare = general - unassigned - held
  const errors = roles.map((role) => {
    const occupied = current.find((r) => r.id === role.id)
    const name = role.name.trim().toLowerCase()
    if (!name || name === '暂不分岗') return '请填写具体角色名称'
    if (roles.filter((r) => r.name.trim().toLowerCase() === name).length > 1)
      return '角色名重复，请换一个名称'
    if (!Number.isInteger(role.target) || role.target <= 0) return '计划人数须为正整数'
    if (!Number.isInteger(role.external_count) || role.external_count < 0 || external < 0)
      return '请核对队外已确认人数与分配'
    const atWork = occupied ? occupied.members - Number(!!occupied.owner) + occupied.reserved : 0
    if (atWork + role.external_count + Number(!!role.owner) > role.target)
      return '计划少于已分配人数或留位，请先处理原分工'
    if (spare < 0) return '计划超出队伍总人数 ' + -spare + ' 人，请减少目标或核对分工'
    return ''
  })
  return { errors, external, spare, owner, unassigned }
}
