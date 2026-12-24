import { useNavigate } from 'react-router'
import { useResource } from '../../shared/hooks'
import { categoryNames, type Draft } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Modal } from '../../shared/ui/Modal'
import { When } from '../../shared/ui/When'
import { Icon } from '../../shared/ui/Icon'

export function DraftPicker({ current, close }: { current?: string; close: () => void }) {
  const drafts = useResource<Draft[]>('/me/drafts')
  const navigate = useNavigate()
  return (
    <Modal title="草稿箱" className="draft-picker" onClose={close} onBackdropClick={close}>
      <div className="draft-list">
        <Failure error={drafts.error} retry={drafts.reload} />
        {drafts.loading && <Skeleton />}
        {drafts.data?.length === 0 && <p className="muted">暂无草稿，点击「保存草稿」后可在这里继续编辑。</p>}
        {drafts.data?.map(({ id, payload, updated_at }) => (
          <button
            key={id}
            type="button"
            aria-current={current === id ? 'true' : undefined}
            onClick={() => {
              close()
              if (current !== id) void navigate('/publish?draft=' + encodeURIComponent(id))
            }}
          >
            <span>
              <strong>{payload.title?.trim() || '未命名草稿'}</strong>
              {payload.description && <span>{payload.description}</span>}
              <small>
                {current === id && '正在编辑 · '}
                {payload.seeking ? '个人求组队' : categoryNames[payload.category || ''] || '未选分类'} ·{' '}
                <When date={updated_at} />
              </small>
            </span>
            <Icon name={current === id ? 'check' : 'chevron'} size={17} />
          </button>
        ))}
      </div>
    </Modal>
  )
}
