import { useDeadlines } from '../../shared/useDeadlines'
import { student, query } from '../../shared/api'
import { useResource } from '../../shared/hooks'
import { dateLabel, clockLabel, type Notification } from '../../shared/model'
import type { Resume } from '../recruitment/Resume'

const noticeNames: Record<string, string> = {
  ROLE_OFFER: '队长邀请你调整角色',
  ROLE_ACCEPTED: '角色调整已确认',
  ROLE_DECLINED: '角色调整已拒绝',
  ROLE_WITHDRAWN: '队长已撤回调剂',
  ROLE_FULL: '调剂角色已满',
  ROLE_INVALIDATED: '这次调剂已失效',
  OCCURRENCE_RESPONSE: '请回应出席安排',
  FAVORITE_DEADLINE: '收藏的招募即将截止',
  FAVORITE_LOW: '收藏的队伍只剩一席',
  FAVORITE_OPEN: '收藏的队伍重新开放了',
  SUBSCRIPTION_MATCH: '发现符合订阅的新招募',
  WAITLIST_OFFER: '候补名额待确认',
  WAITLIST_CHOOSE: '有空位可以挑选候补',
  WAITLIST_ASK: '队长询问你是否愿意转候补',
  WAITLIST_RECONFIRM: '招募条件已变化，请重新确认候补意向',
  WAITLIST_JOINED: '候补已确认，你已加入队伍',
  WAITLIST_ACCEPTED: '候补同学已加入队伍',
  INVITATION_SENT: '已发出组队邀请',
  INVITATION_PENDING: '收到组队邀请',
  INVITATION_CHANGED: '邀请条件已更新，请核对最新安排',
  INVITATION_JOINED: '已接受邀请并入队',
  INVITATION_ACCEPTED: '受邀同学已加入队伍',
  INVITATION_DECLINED: '对方已拒绝组队邀请',
  INVITATION_FULL: '名额已满，邀请已结束',
  INVITATION_WITHDRAWN: '队长已撤回邀请',
  PASSWORD_RESET: '已通过邮箱重设密码',
  PASSWORD_CHANGED: '账号密码已修改',
  APPLICATION_PENDING: '收到新的加入申请',
  APPLICATION_RECONFIRM: '招募条件有变化，等你确认',
  APPLICATION_FEE_CHANGED: '费用有变化，等你确认',
  APPLICATION_NUDGE: '申请人提醒你处理加入申请',
  APPLICATION_ACCEPTED: '你的申请已通过',
  APPLICATION_REJECTED: '你的申请未通过',
  APPLICATION_INVALIDATED: '你的申请已失效',
  APPLICATION_WITHDRAWN: '加入申请已撤回',
  DIRECT_JOIN: '有新成员加入',
  JOINED: '已成功加入队伍',
  ACTIVITY_RESCHEDULED: '活动时间已变更',
  ACTIVITY_START: '活动即将开始，请查看日程',
  OCCURRENCE_CHANGED: '场次已改期，请重新确认并更新日历',
  OCCURRENCE_MOVED: '场次地点已调整，请核对最新安排',
  OCCURRENCE_NOTE: '本场集合说明已更新',
  OCCURRENCE_CANCELLED: '队长取消了活动场次',
  SCHEDULE_CONFLICT: '入队成功，日程存在时间冲突',
  VERIFICATION_APPROVED: '校园身份已审核通过',
  VERIFICATION_REJECTED: '校园认证未通过',
  VERIFICATION_REVOKED: '校园认证已撤销',
  VERIFICATION_EXPIRED: '校园认证已到期',
  RECRUITMENT_CHANGED: '招募条件有更新',
  RECRUITMENT_PAUSE: '招募已暂停',
  RECRUITMENT_RESUME: '招募已恢复',
  RECRUITMENT_CLOSE: '招募已关闭',
  RECRUITMENT_END: '活动已结束',
  RECRUITMENT_CANCEL: '活动已取消',
  RECRUITMENT_HIDDEN: '招募已下架',
  RECRUITMENT_RESTORED: '招募内容已恢复',
  MEMBER_REMOVED_BY_ADMIN: '成员关系已更新',
  MEMBER_REMOVED: '你已被移出队伍',
  MEMBER_LEFT: '有成员退出队伍',
  TRANSFER_PENDING: '收到负责人转让邀请',
  TRANSFER_ACCEPTED: '负责人转让成功',
  TRANSFER_REJECTED: '负责人转让被拒绝',
  TRANSFER_WITHDRAWN: '负责人转让已撤回',
  CONTACTS_CHANGED: '队伍联系入口已更新',
  REPORT_RESOLVED: '举报已有处理结果',
  FEEDBACK_RESOLVED: '管理员回复了你的反馈',
  APPEAL_RESOLVED: '申诉已有处理结果',
  SCHOOL_SUGGESTION_RESOLVED: '学校补录已有处理结果',
}
export function sentInvitation(kind: string) {
  return ['INVITATION_SENT', 'INVITATION_ACCEPTED', 'INVITATION_DECLINED', 'INVITATION_FULL'].includes(kind)
}

export function noticeTarget(item: Notification, resumes?: Resume[]): { path: string; caption: string } {
  if (
    [
      'OCCURRENCE_RESPONSE',
      'ACTIVITY_START',
      'OCCURRENCE_CANCELLED',
      'OCCURRENCE_CHANGED',
      'OCCURRENCE_MOVED',
      'OCCURRENCE_NOTE',
    ].includes(item.type)
  )
    return { path: query('/me/calendar', { focus: item.reference_id }), caption: '查看场次' }
  if (item.type === 'SCHEDULE_CONFLICT')
    return { path: query('/me/applications', { focus: item.reference_id }), caption: '查看冲突' }
  if (item.type.startsWith('INVITATION_'))
    return {
      path: query('/me/invitations', {
        focus: item.reference_id,
        sent: sentInvitation(item.type) ? 1 : undefined,
      }),
      caption: '查看邀请',
    }
  if (item.type === 'VERIFICATION_APPROVED' && resumes?.length)
    return {
      path:
        resumes.length === 1 ? '/recruitments/' + resumes[0].recruitment_id : '/me/verification?continue=1',
      caption: '继续查看招募',
    }
  const team =
    item.recruitment_id && item.recruitment_id !== '0' ? '/recruitments/' + item.recruitment_id : ''
  if (team && item.type.startsWith('ROLE_')) return { path: team, caption: '查看角色' }
  if (team && item.type === 'APPLICATION_PENDING' && (item.group_size || 0) > 1)
    return { path: team + '/applications?filter=PENDING', caption: '查看全部' }
  if (['WAITLIST_ASK', 'APPLICATION_RECONFIRM', 'APPLICATION_FEE_CHANGED'].includes(item.type))
    return { path: query('/me/applications', { focus: item.reference_id }), caption: '查看申请' }
  if (item.type === 'WAITLIST_CHOOSE' && team) return { path: team + '/waitlist', caption: '挑选候补' }
  if (['WAITLIST_OFFER', 'WAITLIST_RECONFIRM'].includes(item.type))
    return {
      path: query('/me/applications', { tab: 'waitlist', action: item.reference_id }),
      caption: '查看候补',
    }
  if (item.type.startsWith('PASSWORD_')) return { path: '/me/help', caption: '查看账号帮助' }
  if ((item.type === 'APPLICATION_PENDING' || item.type === 'APPLICATION_NUDGE') && team)
    return { path: query(team + '/applications', { focus: item.reference_id }), caption: '查看申请' }
  if (item.type === 'APPLICATION_ACCEPTED' && team)
    return { path: team + '?show=contacts', caption: '查看队伍状态' }
  if (item.type.startsWith('TRANSFER_'))
    return { path: '/transfers/' + item.reference_id, caption: '查看转让' }
  if (item.type === 'SCHOOL_SUGGESTION_RESOLVED')
    return { path: '/me/school-suggestions/' + item.reference_id, caption: '查看补录结果' }
  if (item.type.startsWith('VERIFICATION_')) return { path: '/me/verification', caption: '查看认证' }
  if (item.type === 'FEEDBACK_RESOLVED')
    return { path: '/me/feedback/' + item.reference_id, caption: '查看回复' }
  if (item.type.startsWith('REPORT_'))
    return { path: '/me/reports/' + item.reference_id, caption: '查看举报' }
  if (item.type.startsWith('APPEAL_')) return { path: '/me/appeals', caption: '查看申诉' }
  if (item.type.startsWith('APPLICATION_'))
    return { path: query('/me/applications', { focus: item.reference_id }), caption: '查看申请状态' }
  return { path: team || '/me/help', caption: team ? '查看招募' : '查看详情' }
}

export function noticeName(item: Notification) {
  if (item.type === 'APPLICATION_PENDING' && item.group_size) return item.group_size + ' 人申请'
  return noticeNames[item.type] || '收到一条站内通知'
}

export function deadlineLabel(item: Notification, ms: number) {
  if (!item.due_at) return '无固定截止'
  if (ms <= 0) return '已截止，正在核对最新状态'
  const minutes = Math.ceil(ms / 60000)
  const hours = Math.floor(minutes / 60)
  const remaining =
    ms < 60000
      ? '不足 1 分钟'
      : '还剩 ' +
        [hours && hours + ' 小时', minutes % 60 && (minutes % 60) + ' 分钟'].filter(Boolean).join(' ')
  const prefix = item.held ? '已留位 · ' : item.type === 'INVITATION_PENDING' ? '普通邀请 · 不留位 · ' : ''
  const due = ms >= 86400000 ? dateLabel(item.due_at) : clockLabel(item.due_at)
  return prefix + remaining + ' · ' + due + ' 截止'
}

export function useInbox(path: string | null) {
  const resource = useResource<Notification[]>(path, student, 30000)
  const remaining = useDeadlines(resource.data, resource)
  return { ...resource, remaining }
}
