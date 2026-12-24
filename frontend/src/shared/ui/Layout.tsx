import { type ReactNode } from 'react'
import { useNavigate } from 'react-router'
import { navigateBack } from '../navigation'
import { Icon } from './Icon'

export function Header({
  title,
  back,
  onBack,
  right,
  subtitle,
}: {
  title: string
  back?: string
  onBack?: () => void
  right?: ReactNode
  subtitle?: ReactNode
}) {
  const navigate = useNavigate()
  const handleBack = onBack ?? (back ? () => navigateBack(navigate, back) : undefined)
  return (
    <header className="page-header">
      <div className="heading">
        <div className="title-group">
          {handleBack && (
            <button type="button" className="icon-button" onClick={handleBack} aria-label="返回">
              <Icon name="back" />
            </button>
          )}
          <h1>{title}</h1>
        </div>
        {right}
      </div>
      {subtitle}
    </header>
  )
}
export function Section({
  title,
  children,
  className = '',
  id,
}: {
  title?: string
  children: ReactNode
  className?: string
  id?: string
}) {
  return (
    <section id={id} className={'panel ' + className}>
      {title && <h2>{title}</h2>}
      {children}
    </section>
  )
}
