import type { AdmissionImpact } from '../../shared/model'
import { Section } from '../../shared/ui/Layout'

export function EditImpact({ impact }: { impact: AdmissionImpact }) {
  const { applications, invitations, waiters, members, priority, available, after, minimum, delta } = impact
  const lost = impact.removed_applications + impact.removed_invitations + impact.removed_waiters
  return (
    <Section title="报名影响" className="stack">
      {after.capacity < minimum && (
        <p role="alert" className="field-error">
          请返回编辑，总人数至少为 {minimum} 人，须保留当前成员、队外人数和有效留位。
        </p>
      )}
      {impact.critical ? (
        <>
          <strong>
            {applications} 人需重新确认申请，{invitations} 封邀请需确认新条件
          </strong>
          <p>
            {waiters} 名候补需重确认意向，旧留位将释放。{members} 名队员将收到变更通知。
          </p>
          <small>学生确认后才能继续审批。原留言、申请顺序和暂时保留标记不变。</small>
        </>
      ) : (
        <strong>
          {delta > 0 ? '新增 ' + delta + ' 个名额，' : delta < 0 ? '减少 ' + -delta + ' 个名额，' : ''}
          保留 {applications} 份申请和 {invitations} 封邀请
        </strong>
      )}
      {lost > 0 && (
        <p>
          资格变化将结束 {impact.removed_applications} 份申请、{impact.removed_invitations} 封邀请和{' '}
          {impact.removed_waiters} 份候补。
        </p>
      )}
      {after.capacity >= minimum && (
        <p className="muted">
          {priority > 0 && '优先分配给候补 ' + priority + ' 席 · '}普通可用 {available} 席
          {after.join_mode === 'APPLICATION' && waiters > 0 && !impact.critical && ' · 可由队长挑选候补'}
        </p>
      )}
      {impact.before.deadline !== after.deadline && (
        <small>邀请和候补留位随招募提前截止，有效期不会延长。</small>
      )}
    </Section>
  )
}
