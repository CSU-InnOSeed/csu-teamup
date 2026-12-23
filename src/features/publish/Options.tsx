import { Field } from '../../shared/ui/Field'

export function Options({
  label,
  options,
  value,
  update,
  disabled,
}: {
  label: string
  options: Record<string, string>
  value: string
  update: (value: string) => void
  disabled?: boolean
}) {
  return (
    <Field label={label}>
      <select value={value} disabled={disabled} onChange={(event) => update(event.target.value)}>
        {Object.entries(options).map(([key, text]) => (
          <option value={key} key={key}>
            {text}
          </option>
        ))}
      </select>
    </Field>
  )
}
