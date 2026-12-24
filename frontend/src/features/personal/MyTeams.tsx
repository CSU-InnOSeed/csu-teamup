import { useState } from 'react'
import { Link } from 'react-router'
import { query, student } from '../../shared/api'
import { useResource } from '../../shared/hooks'
import { statusNames, type Recruitment } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Header, Section } from '../../shared/ui/Layout'
import { Pager } from '../../shared/ui/Pager'
import { Segments } from '../../shared/ui/Segments'
import { When } from '../../shared/ui/When'
import { TeamCard } from '../recruitment/TeamCard'
import { HistoryActions } from '../publish/TemplateTools'

type History = {
  id: string
  status: string
  recruitment?: Recruitment
  reason?: string
  pending_count?: number
  membership?: { id: string; joined_at: string; left_at?: string; exit_reason?: string; removed?: boolean }
}
export function MyTeams({ relation }: { relation: 'owned' | 'joined' }) {
  const owned = relation === 'owned'
  const options: [string, string][] = owned
    ? [
        ['ACTIVE', '进行中'],
        ['ENDED', '已结束'],
        ['CANCELLED', '已取消'],
      ]
    : [
        ['current', '当前队伍'],
        ['history', '历史记录'],
      ]
  const [status, setStatus] = useState(options[0][0])
  const [offset, setOffset] = useState(0)
  const data = useResource<History[]>(
    query('/me/recruitments', { relation, status, limit: 20, offset }),
    student,
    30000,
  )
  return (
    <>
      <Header
        title={owned ? '我发起的' : '我参与的'}
        back="/me"
        right={
          owned && (
            <Link className="button" to="/publish">
              发布招募
            </Link>
          )
        }
      />
      <main className="page stack">
        <Segments
          options={options}
          value={status}
          onChange={(value) => {
            setStatus(value)
            setOffset(0)
          }}
          label="队伍状态"
        />
        <Failure error={data.error} retry={data.reload} />
        {data.loading && <Skeleton />}
        {data.data && !data.data.length && <Empty title="暂无队伍记录" />}
        {data.data?.map((item) => (
          <div className="stack" key={item.membership?.id || item.id}>
            {item.recruitment ? (
              <TeamCard team={item.recruitment} />
            ) : (
              <Section title={'队伍 · ' + (statusNames[item.status] || item.status)}>
                <p>{item.reason || '此招募当前无法访问。'}</p>
                {owned && item.status === 'HIDDEN' && (
                  <Link
                    className="button"
                    to={query('/me/appeals', { object_type: 'RECRUITMENT', object_id: item.id })}
                  >
                    提交下架申诉
                  </Link>
                )}
              </Section>
            )}
            {owned && item.recruitment && !item.recruitment.seeking && item.status !== 'HIDDEN' && <HistoryActions id={item.id} />}
            {status === 'history' && item.membership && (
              <Section title="我的成员记录">
                <p>
                  加入时间 <When date={item.membership.joined_at} full />
                </p>
                {item.membership.left_at ? (
                  <p>
                    {item.membership.removed ? '已移除' : '已退出'} ·{' '}
                    <When date={item.membership.left_at} full />
                  </p>
                ) : (
                  item.recruitment && (
                    <Link className="button" to={'/recruitments/' + item.id + '/members'}>
                      查看历史成员名单
                    </Link>
                  )
                )}
                {item.membership.exit_reason && <p>{item.membership.exit_reason}</p>}
              </Section>
            )}
            {owned && item.recruitment && !item.recruitment.seeking && ['ENDED', 'CANCELLED'].includes(item.status) && (
              <Link className="button" to={'/recruitments/' + item.id + '/members'}>
                查看历史成员名单
              </Link>
            )}
            {!!item.pending_count && (
              <Link className="banner" to={'/recruitments/' + item.id + '/applications?filter=PENDING'}>
                {item.pending_count} 条申请待处理 ›
              </Link>
            )}
          </div>
        ))}
        <Pager offset={offset} count={data.data?.length || 0} setOffset={setOffset} />
      </main>
    </>
  )
}
