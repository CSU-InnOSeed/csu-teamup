import { useEffect, useRef, useState, type Ref } from 'react'
import { upload } from '../api'
import { useAction } from '../hooks'
import { Failure } from './Feedback'
import { Icon } from './Icon'
import { DefaultAvatar, SecureImage } from './Media'

export function ImageUpload({
  inputRef,
  purpose,
  ids,
  onChange,
  onPendingChange,
  max = 3,
  label,
  disabled,
}: {
  purpose: string
  inputRef?: Ref<HTMLInputElement>
  ids: string[]
  onChange: (ids: string[]) => void
  onPendingChange?: (delta: number) => void
  max?: number
  label: string
  disabled?: boolean
}) {
  const action = useAction()
  const [localFiles, setLocalFiles] = useState<Map<string, File>>(() => new Map())
  const request = useRef<AbortController | null>(null)
  useEffect(() => () => request.current?.abort(), [])

  function add(files: File[]) {
    if (request.current || !files.length) return
    const controller = new AbortController()
    request.current = controller
    onPendingChange?.(1)
    void action.run(async () => {
      const uploaded = [...ids]
      try {
        if (files.length > max - ids.length) {
          throw new Error('还可以添加 ' + (max - ids.length) + ' 张图片，请重新选择。')
        }
        for (const file of files) {
          const { id, prepared } = await upload(file, purpose, controller.signal)
          if (controller.signal.aborted) break
          uploaded.push(id)
          setLocalFiles((previous) => new Map(previous).set(id, prepared))
          onChange([...uploaded])
        }
      } catch (error) {
        if (!controller.signal.aborted) throw error
      } finally {
        request.current = null
        onPendingChange?.(-1)
      }
    })
  }

  return (
    <fieldset className="upload">
      <legend>{label}</legend>
      <div className="upload-grid">
        {ids.map((id, index) => (
          <div className="upload-item" key={id}>
            <SecureImage
              path={'/assets/' + id + '/content'}
              file={localFiles.get(id)}
              alt={'图片 ' + (index + 1)}
              previewable
            />
            <button
              className="upload-remove"
              type="button"
              aria-label={'移除图片 ' + (index + 1)}
              disabled={action.busy || disabled}
              onClick={() => {
                action.clear()
                setLocalFiles((previous) => {
                  const next = new Map(previous)
                  next.delete(id)
                  return next
                })
                onChange(ids.filter((entry) => entry !== id))
              }}
            >
              <Icon name="trash" size={15} />
            </button>
          </div>
        ))}
        {ids.length < max && (
          <label className="file-button">
            {purpose === 'AVATAR' ? <DefaultAvatar size={40} /> : <Icon name="plus" />}
            {action.busy ? '上传中…' : purpose === 'AVATAR' ? '上传头像' : '添加图片'}
            <input
              ref={inputRef}
              type="file"
              aria-label={label}
              accept="image/jpeg,image/png"
              multiple={max - ids.length > 1}
              disabled={action.busy || disabled}
              onChange={(event) => {
                const files = Array.from(event.currentTarget.files || [])
                event.currentTarget.value = ''
                add(files)
              }}
            />
          </label>
        )}
      </div>
      {action.busy && (
        <button type="button" className="link-button" onClick={() => request.current?.abort()}>
          取消上传
        </button>
      )}
      <Failure error={action.error} />
    </fieldset>
  )
}
