import { useAction } from '../hooks'
import { Failure } from './Feedback'
import { Field } from './Field'
import { Modal } from './Modal'

export function ReasonModal({
  title,
  caption,
  required,
  fieldLabel = '原因',
  maxLength = 300,
  close,
  submit,
}: {
  title: string
  caption: string
  required?: boolean
  fieldLabel?: string | null
  maxLength?: number
  close: () => void
  submit: (reason: string) => Promise<void>
}) {
  const action = useAction()
  return (
    <Modal title={title} onClose={close}>
      <form
        className="form-grid"
        onSubmit={(e) => {
          e.preventDefault()
          const reason = String(new FormData(e.currentTarget).get('reason') || '').trim()
          void action.run(async () => {
            if (required && !reason) throw new Error('请填写' + fieldLabel)
            await submit(reason)
          })
        }}
      >
        {fieldLabel && (
          <Field label={required ? fieldLabel : fieldLabel + '（选填）'} required={required}>
            <textarea name="reason" rows={3} required={required} maxLength={maxLength} />
          </Field>
        )}
        <Failure error={action.error} />
        <button className="button danger" disabled={action.busy}>
          {caption}
        </button>
      </form>
    </Modal>
  )
}
