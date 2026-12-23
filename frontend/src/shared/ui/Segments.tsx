import { type ReactNode } from 'react'

export function Segments({
  disabled,
  options,
  value,
  onChange,
  label,
  className = '',
}: {
  disabled?: boolean
  options: [string, ReactNode][]
  value: string
  onChange: (value: string) => void
  label: string
  className?: string
}) {
  return (
    <div className={'segments ' + className} role="group" aria-label={label}>
      {options.map(([key, caption]) => (
        <button type="button" key={key} data-value={key} disabled={disabled} aria-pressed={value === key} onClick={() => onChange(key)}>
          {caption}
        </button>
      ))}
    </div>
  )
}
