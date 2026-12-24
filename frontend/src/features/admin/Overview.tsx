import { Link } from 'react-router'
import { admin } from '../../shared/api'
import { useResource } from '../../shared/hooks'
import { categoryNames } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Section } from '../../shared/ui/Layout'
import { AdminTitle, Table } from './components'
import {Weekly} from './Weekly'

const metrics: Record<string, string> = {
  pending_verifications: '待审认证',
  overdue_verifications: '超时待审',
  open_reports: '待处理举报',
  open_feedback: '待处理反馈',
  deletion_requests: '待注销账号',
  active_recruitments: '可加入招募',
  asset_cleanup_failures: '附件清理失败',
}
type Stats = {
  category?: {
    category: string
    published: number
    eligible_7d: number
    grouped_7d: number
    cancelled: number
    no_response: number
    voluntary_exits: number
  }[]
  first_response?: Distribution
  application_wait?: Distribution
  pending_applications?: { count: number; oldest_seconds?: number }
  verification_wait?: { count: number; oldest_seconds?: number }
  verification_decisions?: { reviewed: number; rejected: number }
  contact_usage_7d?: { eligible: number; used: number }
  application_acceptance_7d?: { eligible: number; accepted: number }
  organizer_reuse_30d?: { eligible: number; reused: number }
}
type Distribution = { sample: number; median_seconds?: number; p90_seconds?: number }
export function Overview() {
  const counts = useResource<Record<string, number>>('/overview', admin, 30000)
  const stats = useResource<Stats>('/stats', admin)
  return (
    <>
      <AdminTitle title="工作概览" />
      <Failure error={counts.error} retry={counts.reload} />
      {counts.loading && <Skeleton />}
      {counts.data && (
        <div className="admin-metrics">
          {Object.entries(metrics).map(([key, label]) => key === 'open_feedback' ? (
            <Link key={key} to="/admin/feedback" className="panel feedback-metric">
              <small>{label} ›</small>
              <strong>{counts.data?.[key] ?? '—'}</strong>
            </Link>
          ) : (
            <Section key={key}>
              <small>{label}</small>
              <strong>{counts.data?.[key] ?? '—'}</strong>
            </Section>
          ))}
        </div>
      )}
      <Weekly/>
      <Failure error={stats.error} retry={stats.reload} />
      {stats.data && (
        <>
          <Section title="各类别招募数据">
            <Table headings={['分类', '发布', '7 日成队 / 样本', '取消', '未获响应', '主动退出']}>
              {stats.data.category?.map((item) => (
                <tr key={item.category}>
                  <td>{categoryNames[item.category] || item.category}</td>
                  <td>{item.published}</td>
                  <td>
                    {item.grouped_7d} / {item.eligible_7d}
                  </td>
                  <td>{item.cancelled}</td>
                  <td>{item.no_response}</td>
                  <td>{item.voluntary_exits}</td>
                </tr>
              ))}
            </Table>
          </Section>
          <Section title="转化与处理时长">
            <Table headings={['指标', '结果']}>
              <tr>
                <td>7 日内查看或复制联系方式</td>
                <td>
                  {stats.data.contact_usage_7d?.used} / {stats.data.contact_usage_7d?.eligible}
                </td>
              </tr>
              <tr>
                <td>7 日申请通过</td>
                <td>
                  {stats.data.application_acceptance_7d?.accepted} /{' '}
                  {stats.data.application_acceptance_7d?.eligible}
                </td>
              </tr>
              <tr>
                <td>30 日内再次发起</td>
                <td>
                  {stats.data.organizer_reuse_30d?.reused} / {stats.data.organizer_reuse_30d?.eligible}
                </td>
              </tr>
              <tr>
                <td>认证退回 / 处理总数</td>
                <td>
                  {stats.data.verification_decisions?.rejected} /{' '}
                  {stats.data.verification_decisions?.reviewed}
                </td>
              </tr>
              {(
                [
                  ['首次响应', stats.data.first_response],
                  ['申请等待', stats.data.application_wait],
                ] as [string, Distribution | undefined][]
              ).map(([label, data]) => (
                <tr key={label}>
                  <td>{label}</td>
                  <td>
                    中位数 {duration(data?.median_seconds)} / P90 {duration(data?.p90_seconds)} /{' '}
                    {data?.sample || 0} 个样本
                  </td>
                </tr>
              ))}
              <tr>
                <td>待处理加入申请</td>
                <td>
                  {stats.data.pending_applications?.count || 0} 条，最长{' '}
                  {duration(stats.data.pending_applications?.oldest_seconds)}
                </td>
              </tr>
              <tr>
                <td>待处理校园认证</td>
                <td>
                  {stats.data.verification_wait?.count || 0} 条，最长{' '}
                  {duration(stats.data.verification_wait?.oldest_seconds)}
                </td>
              </tr>
            </Table>
          </Section>
        </>
      )}
    </>
  )
}
function duration(seconds?: number) {
  return seconds == null
    ? '—'
    : seconds >= 3600
      ? (seconds / 3600).toFixed(1) + ' 小时'
      : Math.round(seconds / 60) + ' 分钟'
}
