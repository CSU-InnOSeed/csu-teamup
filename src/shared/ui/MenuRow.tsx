import { Link } from 'react-router'
import { Icon } from './Icon'

export function MenuRow({
  icon,
  label,
  hint,
  to,
}: {
  icon: string
  label: string
  hint?: string
  to: string
}) {
  return (
    <Link className="menu-row" to={to}>
      <Icon name={icon} size={18} />
      <span>{label}</span>
      <small>{hint}</small>
      <Icon name="chevron" size={16} />
    </Link>
  )
}
