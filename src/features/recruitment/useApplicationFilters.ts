import { useSearchParams } from 'react-router'

export function useApplicationFilters() {
  const [params, setParams] = useSearchParams()
  const focus = params.get('focus') || ''
  const filter = params.get('filter') || ''
  const offset = Math.max(0, Number(params.get('offset')) || 0)
  const role = params.get('role') || ''
  const roleID = params.get('role_id') || ''
  const flexible = params.get('flexible') === '1'
  const held = params.get('held') === '1'
  const sort = params.get('sort') || 'oldest'
  function update(values: Record<string, string>) {
    const next = new URLSearchParams(params)
    next.delete('focus')
    next.delete('offset')
    for (const [key, value] of Object.entries(values)) {
      if (value) next.set(key, value)
      else next.delete(key)
    }
    setParams(next, { replace: true })
  }
  function setOffset(value: number) {
    update({ offset: String(value) })
  }
  return { focus, filter, offset, role, roleID, flexible, held, sort, update, setOffset }
}
