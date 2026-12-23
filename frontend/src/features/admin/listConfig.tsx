import { categoryNames, statusNames } from '../../shared/model'
import { When } from '../../shared/ui/When'

type BasicRow = Record<string, string | number | boolean | null | undefined>
export type ListRow = BasicRow & { id: string }
export type ListKind =
  | 'verification-requests'
  | 'recruitments'
  | 'users'
  | 'reports'
  | 'feedback'
  | 'appeals'
  | 'school-suggestions'
  | 'audit'
  | 'jobs'
  | 'admins'
export const listConfig: Record<
  ListKind,
  { fields: [string, string][]; statuses?: Record<string, string>; defaultStatus?: string }
> = {
  'verification-requests': {
    fields: [
      ['id', '申请单'],
      ['applicant_nickname', '申请人昵称'],
      ['school_name', '学校'],
      ['campus_name', '校区'],
      ['status', '状态'],
      ['created_at', '提交时间'],
      ['review_by', '处理期限'],
    ],
    statuses: { PENDING: '待审核', APPROVED: '已通过', REJECTED: '已退回', WITHDRAWN: '已撤回', REVOKED: '已撤销' },
    defaultStatus: 'PENDING',
  },
  recruitments: {
    fields: [
      ['title', '招募标题'],
      ['category', '分类'],
      ['school_name', '学校'],
      ['activity_status', '活动状态'],
      ['recruit_status', '招募状态'],
      ['moderation_status', '治理状态'],
    ],
    statuses: {
      '': '全部',
      OPEN: '招募中',
      PAUSED: '已暂停',
      CLOSED: '已关闭',
      HIDDEN: '已下架',
      ENDED: '已结束',
      CANCELLED: '已取消',
    },
  },
  users: {
    fields: [
      ['id', '用户编号'],
      ['username', '用户名'],
      ['pending_username', '申请的新用户名'],
      ['nickname', '昵称'],
      ['email', '脱敏邮箱'],
      ['phone', '脱敏手机号'],
      ['verified', '校园认证'],
      ['status', '账号状态'],
    ],
    statuses: {
      '': '全部',
      ACTIVE: '正常',
      DISABLED: '已禁用',
      DELETION_PENDING: '待注销',
      DELETED: '已注销',
    },
  },
  reports: {
    fields: [
      ['id', '工单编号'],
      ['object_type', '类别'],
      ['object_id', '对象编号'],
      ['reason', '举报理由'],
      ['status', '处理状态'],
      ['created_at', '提交时间'],
    ],
    statuses: { '': '全部', OPEN: '待处理', IN_REVIEW: '处理中', RESOLVED: '已处理', DISMISSED: '不成立' },
  },
  feedback: {
    fields: [
      ['created_at', '提交时间'],
      ['user_id', '用户编号'],
      ['message', '反馈内容'],
      ['image_count', '图片数'],
      ['status', '状态'],
    ],
    statuses: { '': '全部', OPEN: '待处理', RESOLVED: '已回复' },
    defaultStatus: 'OPEN',
  },
  appeals: {
    fields: [
      ['id', '申诉编号'],
      ['object_type', '类别'],
      ['object_id', '对象编号'],
      ['status', '处理状态'],
      ['message', '说明'],
      ['resolution', '处理结论'],
    ],
    statuses: { '': '全部', OPEN: '待处理', RESOLVED: '已处理' },
  },
  'school-suggestions': {
    fields: [
      ['created_at', '申请时间'],
      ['school', '学校'],
      ['campus', '校区'],
      ['city', '城市'],
      ['status', '处理状态'],
      ['resolution', '处理结论'],
    ],
    statuses: { '': '全部', OPEN: '待处理', RESOLVED: '已处理' },
    defaultStatus: 'OPEN',
  },
  audit: {
    fields: [
      ['created_at', '时间'],
      ['admin_id', '操作人'],
      ['action', '动作'],
      ['object_id', '对象'],
      ['reason', '原因'],
    ],
  },
  jobs: {
    fields: [
      ['id', '附件编号'],
      ['purpose', '用途'],
      ['attempts', '失败次数'],
      ['retry_at', '计划重试'],
    ],
  },
  admins: {
    fields: [
      ['id', '管理员编号'],
      ['username', '账号'],
      ['status', '状态'],
      ['must_change_password', '需重设密码'],
    ],
  },
}
const labels: Record<string, string> = {
  HIDDEN: '已下架',
  NORMAL: '正常',
  ACTIVE: '正常',
  DISABLED: '已禁用',
  DELETION_PENDING: '待注销',
  DELETED: '已注销',
  RECRUITMENT: '招募',
  VERIFICATION: '校园认证',
  PHONE_CHANGE: '手机号换绑',
  PHONE_BIND: '手机号绑定',
  USER: '用户',
  CHAT: '私聊消息',
  CONTACT: '联系入口',
  FRAUD: '虚假信息',
  HARASSMENT: '骚扰',
  FEES: '收费争议',
  PRIVACY: '隐私泄露',
  OTHER: '其他',
}

export function cell(key: string, value: BasicRow[string], kind: ListKind) {
  if (kind === 'feedback' && key === 'message') {
    return <span className="feedback-summary">{value || '图片反馈'}</span>
  }
  if (value == null || value === '') return '—'
  if (key.endsWith('_at') || ['review_by'].includes(key)) return <When date={String(value)} />
  if (key === 'category') return categoryNames[String(value)] || value
  if (key.includes('status') || ['object_type', 'reason'].includes(key)) {
    const label =
      kind === 'reports' && value === 'OPEN'
        ? '待处理'
        : key === 'activity_status' && value === 'ACTIVE'
          ? '进行中'
          : listConfig[kind].statuses?.[String(value)] || labels[String(value)] || statusNames[String(value)]
    if (label) return label
  }
  return typeof value === 'boolean' ? (value ? '是' : '否') : value
}
