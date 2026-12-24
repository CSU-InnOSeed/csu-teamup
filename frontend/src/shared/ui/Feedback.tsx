import { type ReactNode } from 'react'
import { ApiError } from '../api'
import { Icon } from './Icon'

export function Failure({ error, retry }: { error?: Error; retry?: () => void }) {
  if (!error) return null
  return (
    <div className="failure" role="alert">
      <div>
        {error.message}
        {error instanceof ApiError && error.requestId && (
          <details>
            <summary>查看请求编号</summary>
            <code>{error.requestId}</code>
          </details>
        )}
      </div>
      {retry && (
        <button type="button" onClick={retry}>
          重试
        </button>
      )}
    </div>
  )
}
export function Empty({ title, text, action, icon = 'inbox' }: { title: string; text?: string; action?: ReactNode; icon?: string }) {
  return (
    <div className="empty">
      <span className="empty-icon">
        <Icon name={icon} size={25} />
      </span>
      <h2>{title}</h2>
      {text && <p>{text}</p>}
      {action}
    </div>
  )
}
export function Skeleton({ count = 3 }: { count?: number }) {
  return (
    <div className="stack" role="status" aria-label="加载中">
      {Array.from({ length: count }, (_, index) => (
        <div className="panel skeleton" key={index}>
          <i />
          <i />
          <i />
        </div>
      ))}
    </div>
  )
}
