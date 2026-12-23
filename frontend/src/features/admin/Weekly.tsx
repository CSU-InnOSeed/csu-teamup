import { useState } from 'react'
import { admin, query } from '../../shared/api'
import { useResource } from '../../shared/hooks'
import { categoryNames } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Section } from '../../shared/ui/Layout'
import { Table } from './components'

type Measure = { sample: number; success: number; median_seconds?: number }
type Delivery = {
  kind: string
  jobs: number
  attempted: number
  sent: number
  skipped: number
  failed: number
  uncertain: number
  p95_seconds?: number
}
type Report = {
  from: string
  through: string
  today: string
  recovery: Measure
  applications: Measure & {
    pending: number
    resolved: number
    withdrawn: number
    invalidated: number
    p90_seconds?: number
  }
  resumes: Measure & { unavailable: number; ended: number }
  reports: Measure
  invitations: Measure & { withdrawn: number; declined: number; full: number; expired: number }
  with_results: Measure
  empty: Measure
  matches: Measure
  direct: Measure
  approval: Measure
  attendance: Measure
  deliveries: Delivery[]
  skips: { kind: string; reason: string; total: number }[]
  publishing: { category: string; channel: string; sample: number; median_seconds?: number }[]
}
const source: Record<string, string> = {
  HISTORY: '历史复用',
  TEMPLATE: '个人模板',
  BLANK: '空白新建',
  DRAFT: '草稿恢复',
  EXAMPLE: '分类示例',
}
const kind: Record<string, string> = {
  PASSWORD_RESET: '密码找回回执',
  PASSWORD_CHANGED: '修改密码回执',
  APPLICATION_PENDING: '新申请',
  APPLICATION_NUDGE: '申请催办',
  APPLICATION_ACCEPTED: '申请通过',
  APPLICATION_INVALIDATED: '申请失效',
  APPLICATION_REJECTED: '申请拒绝',
  VERIFICATION_APPROVED: '认证通过',
  VERIFICATION_REJECTED: '认证退回',
  JOINED: '直接加入',
  INVITATION_PENDING: '定向邀请',
  INVITATION_JOINED: '应邀入队',
  WAITLIST_OFFER: '候补邀约',
  WAITLIST_JOINED: '候补入队',
  RECRUITMENT_CANCEL: '活动取消',
  ACTIVITY_RESCHEDULED: '活动改期',
  OCCURRENCE_CANCELLED: '场次取消',
  OCCURRENCE_CHANGED: '场次改期',
  ACTIVITY_START: '活动开始',
  CHAT_UNREAD: '未读私聊',
  SUBSCRIPTION_MATCH: '新招募命中',
  FAVORITE_OPEN: '收藏重新开放',
  FAVORITE_LOW: '收藏最后一席',
  FAVORITE_DEADLINE: '收藏临近截止',
}
const reason: Record<string, string> = {
  unsubscribed: '已退订',
  binding_changed: '账号或邮箱变化',
  obsolete: '已不适用',
  superseded: '被新版本替代',
  schedule_changed: '场次或出席变化',
}
function duration(value?: number) {
  if (value == null) return '无样本'
  if (value < 60) return Math.round(value) + ' 秒'
  if (value < 3600) return (value / 60).toFixed(1) + ' 分钟'
  return (value / 3600).toFixed(1) + ' 小时'
}
function rate(n: number, d: number) {
  return d ? ((n * 100) / d).toFixed(1) + '%' : '无样本'
}
function Funnel({ r }: { r: Report }) {
  const a = r.applications
  const i = r.invitations
  const rows: [string, Measure, string][] = [
    ['30 分钟内重设并登录', r.recovery, '按邮件服务接收的独立学生统计'],
    [
      '审核申请 24 小时内答复',
      a,
      '已观察满 24 小时，撤回 ' + a.withdrawn + '，失效 ' + a.invalidated + '，仍待处理 ' + a.pending,
    ],
    [
      '认证后 24 小时内回访',
      r.resumes,
      '目标已结束 ' + r.resumes.ended + '，不可见 ' + r.resumes.unavailable,
    ],
    ['私聊举报生成或归并工单', r.reports, '本周结案中位时长 ' + duration(r.reports.median_seconds)],
    [
      '定向邀请到期前入队',
      i,
      '拒绝 ' + i.declined + '，撤回 ' + i.withdrawn + '，到期 ' + i.expired + '，满员 ' + i.full,
    ],
    ['有结果时保存订阅', r.with_results, '已看到入口的登录学生'],
    ['零结果时保存订阅', r.empty, '已看到入口的登录学生'],
    ['订阅命中 7 天内查看并报名', r.matches, '去重学生数，含直接加入'],
    ['直接型候补补齐', r.direct, '空位至补齐中位时长 ' + duration(r.direct.median_seconds)],
    ['审批型候补补齐', r.approval, '空位至补齐中位时长 ' + duration(r.approval.median_seconds)],
    ['开场前确认或请假', r.attendance, '按开始时的成员人次统计，仅反映回应'],
  ]
  return (
    <>
      <Table headings={['指标', '完成 / 样本', '比例', '说明']}>
        {rows.map(([name, m, note]) => (
          <tr key={name}>
            <td>{name}</td>
            <td>
              {m.success} / {m.sample}
            </td>
            <td>{rate(m.success, m.sample)}</td>
            <td>{note}</td>
          </tr>
        ))}
      </Table>
      <p>
        本周提交且已有决定的申请共 {a.resolved} 条，等待时长中位数为 {duration(a.median_seconds)}，P90 为{' '}
        {duration(a.p90_seconds)}。
      </p>
    </>
  )
}
function Breakdown({ r }: { r: Report }) {
  return (
    <>
      <h3>邮件投递</h3>
      {r.deliveries.length ? (
        <Table
          headings={['类型', '任务', '尝试', '接收', '跳过', '最终失败', '失败率', '待核实', '即时 P95']}
        >
          {r.deliveries.map((j) => (
            <tr key={j.kind}>
              <td>{kind[j.kind] || j.kind}</td>
              <td>{j.jobs}</td>
              <td>{j.attempted}</td>
              <td>{j.sent}</td>
              <td>{j.skipped}</td>
              <td>{j.failed}</td>
              <td>{rate(j.failed, j.attempted)}</td>
              <td>{j.uncertain}</td>
              <td>{duration(j.p95_seconds)}</td>
            </tr>
          ))}
        </Table>
      ) : (
        <p>无样本</p>
      )}
      {r.skips.length > 0 && (
        <small>
          跳过原因 ·{' '}
          {r.skips
            .map(
              (s) =>
                (kind[s.kind] || s.kind) + '（' + (reason[s.reason] || s.reason) + '）' + s.total + ' 条',
            )
            .join('、')}
        </small>
      )}
      <small>
        失败率按已尝试投递的任务计算。即时 P95 只计已接收且未合并、未因免打扰延迟的任务。邮件任务保留 30 天。
      </small>
      <h3>发布耗时</h3>
      {r.publishing.length ? (
        <Table headings={['分类', '入口', '样本', '耗时中位数']}>
          {r.publishing.map((p) => (
            <tr key={p.category + p.channel}>
              <td>{p.category === 'CANCELLED' ? '主动取消' : categoryNames[p.category] || p.category}</td>
              <td>{source[p.channel] || p.channel}</td>
              <td>{p.sample}</td>
              <td>{duration(p.median_seconds)}</td>
            </tr>
          ))}
        </Table>
      ) : (
        <p>无样本</p>
      )}
    </>
  )
}
function CurrentWeek() {
  const [date, setDate] = useState('')
  const report = useResource<Report>(query('/stats/weekly', { date }), admin)
  const r = report.data
  return (
    <div className="stack">
      <div className="inline wrap">
        <label className="inline">
          选择周内日期
          <input
            type="date"
            value={date || r?.from || ''}
            onChange={(e) => setDate(e.target.value)}
            max={r?.today}
          />
        </label>
        <button className="link-button" onClick={() => setDate('')}>
          回到本周
        </button>
        <button className="link-button" onClick={report.reload}>
          刷新周报
        </button>
      </div>
      <Failure error={report.error} retry={report.reload} />
      {report.loading && <Skeleton count={1} />}
      {r && (
        <>
          <strong>
            {r.from} 至 {r.through} · 北京时间
          </strong>
          <small>按周一至周日汇总，最多保留 90 天。尚未走完观察期的回访、邀请和订阅结果仍可能变化。</small>
          <Funnel r={r} />
          <Breakdown r={r} />
        </>
      )}
    </div>
  )
}

export function Weekly() {
  const [open, setOpen] = useState(false)
  return (
    <Section className="stack">
      <div className="spread">
        <h2>组队周报</h2>
        <button className="link-button accent" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? '收起周报' : '查看周报'}
        </button>
      </div>
      {open ? <CurrentWeek /> : <small>账号找回、报名与补位、出席回应、邮件投递和发布耗时</small>}
    </Section>
  )
}
