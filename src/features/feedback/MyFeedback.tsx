import { Link, useParams, useSearchParams } from 'react-router'
import { query, student } from '../../shared/api'
import { useResource } from '../../shared/hooks'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Header } from '../../shared/ui/Layout'
import { Pager } from '../../shared/ui/Pager'
import { When } from '../../shared/ui/When'
import { FeedbackContent, FeedbackStatus, type FeedbackDetail, type FeedbackItem } from './FeedbackContent'
import { FeedbackEntry } from './FeedbackEntry'

export default function MyFeedback() {
  const { id } = useParams()
  const [params, setParams] = useSearchParams()
  const start = Number(params.get('offset'))
  const offset = Number.isSafeInteger(start) && start > 0 && start % 20 === 0 ? start : 0
  const list = useResource<FeedbackItem[]>(id ? null : query('/me/feedback', { offset, limit: 21 }), student, 30000)
  const detail = useResource<FeedbackDetail>(id ? '/me/feedback/' + id : null, student, 30000)
  const state = id ? detail : list
  const page = offset ? '?offset=' + offset : ''
  return (
    <>
      <Header
        title={id ? '反馈详情' : '我的反馈'}
        back={id ? '/me/feedback' + page : '/me/help'}
        right={!id && <FeedbackEntry />}
      />
      <main className="page stack">
        <Failure error={state.error} retry={state.reload} />
        {state.loading && <Skeleton />}
        {detail.data && <FeedbackContent item={detail.data} />}
        {list.data && (
          <>
            {!list.data.length && <Empty title={offset ? '本页暂无反馈' : '还没有提交过反馈'} icon="message" />}
            {list.data.slice(0, 20).map((item) => (
              <Link key={item.id} to={'/me/feedback/' + item.id + page} className="panel feedback-row">
                <div className="spread wrap">
                  <small><When date={item.created_at} /></small>
                  <FeedbackStatus status={item.status} />
                </div>
                <p>{item.message || '图片反馈'}</p>
                {item.image_count > 0 && <small>{item.image_count} 张图片</small>}
              </Link>
            ))}
            <Pager offset={offset} count={list.data.length} hasNext={list.data.length > 20}
              setOffset={(next) => setParams(next ? { offset: String(next) } : {}, { replace: true })} />
          </>
        )}
      </main>
    </>
  )
}
