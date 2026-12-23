import { useEffect, useState, type ReactNode } from 'react'
import { student, type Api } from '../api'
import { useSession } from '../hooks'
import { type Profile } from '../model'
import { Modal } from './Modal'

export function SecureImage({
  path,
  alt,
  api = student,
  file,
  previewable = false,
  className,
  fallback,
}: {
  path: string
  alt: string
  file?: File
  previewable?: boolean
  api?: Api
  className?: string
  fallback?: ReactNode
}) {
  const session = useSession(api)
  const [preview, setPreview] = useState(false)
  const [result, setResult] = useState<{ path: string; signedIn: boolean; url?: string }>()
  const signedIn = Boolean(session)
  useEffect(() => {
    let disposed = false
    let url: string | undefined
    const source = file ? Promise.resolve(file) : api.blob(path)
    void source
      .then((blob) => {
        if (disposed) return
        url = URL.createObjectURL(blob)
        setResult({ path, signedIn, url })
      })
      .catch(() => {
        if (!disposed) setResult({ path, signedIn })
      })
    return () => {
      disposed = true
      if (url) URL.revokeObjectURL(url)
    }
  }, [api, path, signedIn, file])
  if (result?.path !== path || result.signedIn !== signedIn)
    return fallback ?? (
      <span className="muted" role="status">
        图片加载中
      </span>
    )
  if (!result.url) return fallback ?? <span className="muted">图片无法读取</span>
  const image = (
    <img
      className={className}
      src={result.url}
      alt={alt}
      onError={() => setResult((current) => current === result ? { path, signedIn } : current)}
    />
  )
  if (!previewable) return image
  return (
    <>
      <button type="button" className="upload-preview" aria-label={'预览' + alt} onClick={() => setPreview(true)}>
        {image}
      </button>
      {preview && (
        <Modal title="图片预览" className="image-preview-dialog" onClose={() => setPreview(false)}>
          <img src={result.url} alt={alt} />
        </Modal>
      )}
    </>
  )
}

export function DefaultAvatar({ size = '100%' }: { size?: number | string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true">
      <circle cx="32" cy="32" r="32" fill="#dcece5" />
      <g fill="#548476">
        <circle cx="32" cy="23" r="11.5" />
        <path d="M8.5 53.7C11.6 44.9 20.3 39 32 39s20.4 5.9 23.5 14.7a32 32 0 0 1-47 0Z" />
      </g>
    </svg>
  )
}

export function Avatar({
  person,
  context,
  className = '',
}: {
  person: Profile
  context?: string
  className?: string
}) {
  return (
    <span className={'avatar ' + className} aria-hidden="true">
      {person.avatar_id && person.avatar_id !== '0' ? (
        <SecureImage
          path={'/assets/' + person.avatar_id + '/content' + (context ? '?context=' + context : '')}
          alt=""
          fallback={<DefaultAvatar />}
        />
      ) : (
        <DefaultAvatar />
      )}
    </span>
  )
}
