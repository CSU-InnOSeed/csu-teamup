import { admin } from '../../shared/api'
import { Section } from '../../shared/ui/Layout'
import { SecureImage } from '../../shared/ui/Media'
import { When } from '../../shared/ui/When'

export type FeedbackItem = {
  id: string
  user_id: string
  status: 'OPEN' | 'RESOLVED'
  message: string
  image_count: number
  created_at: string
  resolution?: string
  decided_at?: string
}

export type FeedbackDetail = FeedbackItem & { asset_ids: string[] }

export function FeedbackStatus({ status }: Pick<FeedbackItem, 'status'>) {
  return status === 'OPEN'
    ? <span className="badge orange">待处理</span>
    : <span className="badge green">已回复</span>
}

export function FeedbackContent({ item, review = false }: { item: FeedbackDetail; review?: boolean }) {
  return (
    <>
      <Section className="feedback-content">
        <div className="spread wrap">
          <small><When date={item.created_at} full /></small>
          <FeedbackStatus status={item.status} />
        </div>
        {review && <small>反馈编号 {item.id} · 用户编号 {item.user_id}</small>}
        {item.message && <p className="article">{item.message}</p>}
        {item.asset_ids.length > 0 && (
          <div className="photo-grid">
            {item.asset_ids.map((asset, index) => (
              <SecureImage
                key={asset}
                api={review ? admin : undefined}
                path={review ? '/feedback/' + item.id + '/assets/' + asset : '/assets/' + asset + '/content'}
                alt={'反馈图片 ' + (index + 1)}
                className="asset-photo"
                previewable
              />
            ))}
          </div>
        )}
        {item.image_count > item.asset_ids.length && <small>部分反馈图片已过保留期。</small>}
      </Section>
      {item.resolution && (
        <Section className="feedback-content">
          <div className="spread wrap">
            <h2>管理员回复</h2>
            {item.decided_at && <small><When date={item.decided_at} full /></small>}
          </div>
          <p className="article">{item.resolution}</p>
        </Section>
      )}
    </>
  )
}
