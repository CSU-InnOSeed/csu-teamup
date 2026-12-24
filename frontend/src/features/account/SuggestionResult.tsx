import { Link, useParams } from 'react-router'
import { useResource } from '../../shared/hooks'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Header, Section } from '../../shared/ui/Layout'
import { When } from '../../shared/ui/When'

type Suggestion = {
  school: string
  campus: string
  city: string
  created_at: string
  status: string
  resolution: string
}

export function SuggestionResult() {
  const { id } = useParams()
  const result = useResource<Suggestion>('/school-suggestions/' + id)
  const item = result.data
  return (
    <>
      <Header title="学校补录申请" back="/messages" />
      <main className="page stack">
        <Failure error={result.error} retry={result.reload} />
        {result.loading && <Skeleton count={1} />}
        {item && !result.error && (
          <>
            <Section title={item.status === 'RESOLVED' ? '处理结果' : '等待处理'}>
              <p className="article">{item.resolution || '处理完成后，你会收到站内通知。'}</p>
            </Section>
            <Section title="申请内容">
              <p>学校：{item.school}</p>
              <p>校区：{item.campus || '未填写'}</p>
              <p>城市：{item.city}</p>
              <p>
                <small>
                  提交于 <When date={item.created_at} full />
                </small>
              </p>
            </Section>
            <Link className="button primary" to="/me/verification">
              前往校园认证
            </Link>
          </>
        )}
      </main>
    </>
  )
}
