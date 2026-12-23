const messages: Record<string, string> = {
  role_plan_invalid: '请检查角色名称、计划人数和技能要求，同一岗位只能填写一次。',
  role_capacity: '岗位计划超过了总人数，或队外分配超过了已确认人数，请核对。',
  role_changed: '角色计划已更新，请核对新的岗位和技能要求后重新选择。',
  role_occupied: '岗位仍有在岗成员或有效留位，请先处理原分工。',
  role_full: '目标岗位已齐。请核对最新缺口，系统会保留原意向。',
  role_offer_pending: '已有一份调剂提议等本人回应，请先处理或撤回提议。',
  authentication_required: '当前没有有效的登录信息，请重新登录后再继续。',
  unauthorized: '登录已失效，请重新登录后再继续。',
  forbidden: '当前账号没有执行此操作的权限，请确认登录的账号和所需身份。',
  not_accessible: '内容可能已被删除、下架或调整了可见范围。请返回列表查看最新状态。',
  campus_verification_required: '这项操作需要有效的校园认证。请在「我的」中完成认证或续期。',
  invalid_campus: '所选校区已不可用，或不属于当前学校。请重新选择学校和校区。',
  verification_pending: '已有一份校园认证申请正在审核。请在「校园认证」中查看进度，如需修改，请先撤回申请。',
  student_number_unavailable: '该校的学号当前无法用于认证。请核对学校和学号，如信息无误，请联系管理员核实。',
  review_timed_out: '这份申请已超过审核期限，请刷新审核列表查看最新状态。',
  suggestion_entry_disabled: '学校、城市或校区已停用。请先在「学校与分类」中核实状态，再处理补录。',
  suggestion_city_conflict: '该校区已归属其他城市。请在「学校与分类」中核对，当前申请仍待处理。',
  city_change_confirmation_required: '校区所属城市发生了变化，请先查看影响范围，再确认修改。',
  invalid_asset: '附件可能已过期或无法用于当前表单，请移除对应图片后重新上传。',
  image_too_large_after_processing: '图片处理后仍超过大小限制，请降低分辨率或压缩后重新上传。',
  image_too_large: '上传文件过大，请重新选择图片或裁去无关区域。',
  image_too_many_pixels: '上传图片超过 2400 万像素，请降低分辨率后重试。',
  invalid_image: '无法读取图片，请选择完整的 JPG 或 PNG 文件。',
  invalid_sms_code: '短信验证码不正确或已失效。请核对手机号并使用最新收到的验证码。',
  invalid_email_code: '邮箱验证码不正确或已失效。请核对邮箱地址，并使用最新邮件中的验证码。',
  invalid_code: '验证码不正确或已失效，请重新获取并输入最新的验证码。',
  invalid_credentials: '账号或密码不正确。请核对用户名或邮箱，并检查密码大小写。',
  invalid_username: '用户名需为 3–20 位，以字母开头，只能包含字母、数字和下划线。',
  invalid_password: '密码长度须为 8–72 字节，中文和特殊符号可能占用多个字节。',
  current_password_invalid: '当前密码不正确，请核对后重试。',
  invalid_quiet_hours: '请设置不同的免打扰开始和结束时间。',
  password_change_required: '首次登录需要修改临时密码，请设置新密码后重新登录。',
  email_already_registered: '该邮箱已注册，请直接使用邮箱登录。',
  username_unavailable: '该用户名已被使用，请换一个用户名。',
  username_request_conflict: '申请状态已变化或与当前用户名相同，请刷新后检查。',
  nickname_week_limit: '本周已修改过昵称，北京时间下周一零点后可再次修改。登录时可留空。',
  invalid_nickname: '昵称须为 2–20 个字符，不能使用手机号。',
  already_exists: '已有相同记录，请核对填写的内容，避免重复提交。',
  sms_send_failed: '短信发送失败，请核对手机号，稍后重新获取验证码。',
  email_send_failed: '验证码邮件发送失败，请核对邮箱地址，稍后重新获取。',
  phone_already_bound: '当前账号已绑定手机号。如需更换，请使用换绑功能。',
  email_already_bound: '当前账号已绑定邮箱。如需更换，请使用换绑功能。',
  email_unavailable: '该邮箱当前无法绑定，请核对地址或使用其他邮箱。',
  phone_unavailable: '该手机号当前无法绑定，请核对号码或使用其他手机号。',
  account_restricted: '账号当前受限，请通过账号申诉查询处理进度或提交说明。',
  cannot_remove_own_system_role: '不能撤销自己的系统管理员角色，请由其他有权限的管理员操作。',
  invalid_end_at: '活动结束时间已到，请选择晚于当前时间的结束时间。',
  schedule_conflict: '日程有新的冲突，请刷新后检查并选择是否继续。',
  application_review_changed: '申请条件已更新，请等学生确认后再处理。',
  review_changed: '安排或日程冲突已更新，请重新阅读并确认。',
  preview_changed: '报名情况已变化，请核对最新人数后再次确认。',
  weekly_start_past: '请选择未来的首次活动时间。',
  weekly_same_day: '每周活动须在同一天内结束。',
  weekly_limit: '每周重复最多安排 26 场。',
  series_overlap: '新时段与前后场次重叠或顺序颠倒，请调整。',
  invalid_repeat_until: '重复截止日期不能早于第一次活动。',
  weekly_day_mismatch: '首次日期与所选星期不符。',
  activity_started: '该场次已开始或已取消，不能再修改。',
  use_occurrence_location: '已有排期，请从队伍日程选择场次更换地点。',
  location_unchanged: '地点与集合说明均未改变。',
  place_preview_stale: '成员或出席情况已变化。请重新预览后再确认。',
  invalid_deadline: '招募截止时间须晚于当前时间，且不能超过发布后 90 天。固定时段的招募也不能晚于活动结束。',
  recruitment_full: '队伍名额已满，请稍后查看是否有空位，或选择其他招募。',
  recruitment_paused: '发起人已暂停招募，恢复后才能加入。',
  recruitment_closed: '该队伍已关闭招募，当前不再接受新成员。',
  recruitment_expired: '已过招募截止时间，暂时无法加入。请返回发现页查看其他招募。',
  recruitment_ended: '活动已经结束，无法再加入该队伍。',
  recruitment_cancelled: '活动已被取消，请返回发现页查看其他招募。',
  recruitment_hidden: '招募已下架，当前无法加入或查看详情。',
  template_limit: '最多保留 20 个个人模板，请先移除不再使用的模板。',
  template_name_taken: '已有同名模板，请更换名称或刷新后选择覆盖。',
  category_unavailable: '招募分类已停用，请选择当前开放的分类。',
  resume_limit: '已有 10 条待继续的招募，请先移除不需要的记录。',
  nudge_unavailable: '当前申请暂时无法提醒，请刷新查看最新状态。',
  invalid_card: '请核对字数，名片中不要填写联系方式或学号。',
  incomplete_card: '请至少选择一个分类，并填写项目或角色。',
  invite_unavailable: '暂时无法邀请这位同学。对方拒绝后，7 天内不能重复发邀。',
  invitation_pending: '已有待处理的邀请，请先在消息中处理。',
  application_pending: '有待处理的申请，请先处理原申请。',
  reserved_capacity: '不能减少到低于正式成员、平台外人数和候补保留的总数。',
  already_waiting: '这位同学正在候补，请到候补列表处理。',
  wait_unavailable: '当前无法加入候补，请刷新确认队伍状态和加入条件。',
  subscription_needs_update: '条件需更新，请检查校园认证和所选地区、校区或分类。',
  invalid_subscription_name: '请填写 1 至 40 字的订阅名称。',
  no_subscription_filters: '请至少设置一项筛选条件。',
  wait_confirm_application: '待审申请已变化，请先刷新，再确认是否转为候补。',
  application_rejected: '你之前的申请未通过，该招募不再接受你的重复申请。',
  member_removed: '你已被移出该队伍，无法重新加入本次招募。',
  active_recruitments_owned: '你还有未结束的招募。请先在「我发起的」中结束、取消或转让这些招募。',
  transfer_candidate_ineligible: '请选择队伍中其他已认证的成员，接收人的学校和城市须与招募一致。',
  transfer_pending: '已有一份待确认的转让邀请。请等待对方处理，或先撤回原邀请。',
  confirmation_required: '本次修改会影响招募条件或可见范围，请核对变更并确认后再提交。',
  draft_limit_reached: '草稿箱已满，请先删除不再需要的草稿，再保存当前内容。',
  appeal_pending: '已有待处理的申诉，请在申诉记录中查看进度，无需重复提交。',
  chat_unavailable: '暂时无法私聊',
  contact_choice_required: '请填写 1–3 个完整的外部联系入口，或选择仅站内联系。',
  cannot_message_self: '这是你自己发起的招募，无法与自己私聊。',
  version_conflict: '这条记录已被修改。请先保留刚填写的内容，再刷新页面核对最新版本。',
  state_conflict: '记录状态已变化，当前操作无法继续。请刷新页面，查看是否已处理或已失效。',
  idempotency_conflict: '本次提交与之前的请求内容不一致，请核对上次提交结果，再重新操作。',
  idempotency_key_required: '本次提交缺少请求标识，请先保留填写内容，再刷新页面重试。',
  method_not_allowed: '当前接口不支持此操作，请刷新页面后重试。如仍失败，请联系管理员。',
}

const fieldHints: Record<string, string> = {
  '/me': '请核对昵称（2–20 字，不能使用手机号）和简介（最多 200 字）。兴趣和技能各限 5 项，每项最多 15 字。',
  '/auth/email-challenges': '请检查邮箱地址是否完整，例如 name@example.com，并确认当前验证方式。',
  '/auth/sms-challenges': '请检查手机号，输入 11 位大陆手机号码，可使用 +86 前缀。',
  '/auth/password': '请检查新密码长度，管理员密码须为 12–72 字节，中文等字符会占用多个字节。',
  '/admins': '请检查管理员用户名和临时密码，临时密码须为 12–72 字节。',
  '/verification-requests': '请核对学校、校区、姓名和学号，上传 1–3 张身份证明，并确认已同意材料使用说明。',
  '/school-suggestions': '请填写学校全名和所在城市。校区名称可留空，各项最多 100 字。',
  '/reports': '请核对举报对象和理由，说明需为 10–500 字，证据图片最多 3 张。',
  '/assets': '上传内容不完整或格式不受支持，请重新选择 JPG 或 PNG 图片。',
}

function fieldHint(path: string) {
  if (Object.hasOwn(fieldHints, path)) return fieldHints[path]
  if (/^\/recruitments(\/\d+)?$/.test(path))
    return '请核对招募标题（最多 40 字）、活动说明（最多 2000 字）、起止时间、队伍人数和联系入口。'
  if (/^\/recruitments\/\d+\/applications$/.test(path))
    return '申请留言不能为空，请输入 1–300 字，去掉首尾空格后再提交。'
  if (/^\/school-suggestions\/\d+\/resolve$/.test(path))
    return '补录时请填全学校、校区和城市。仅回复时，请填写 1–300 字的处理结论。'
  if (/^\/verification-requests\/\d+\/(approve|reject)$/.test(path))
    return '请核对认证有效期和处理说明，退回申请时须填写原因。'
  return '提交内容未通过校验，请检查必填项、文字长度和所选选项。'
}

const statusHints: Record<number, string> = {
  400: '请求内容不完整，请检查输入后重新提交。',
  401: messages.authentication_required,
  403: messages.forbidden,
  404: messages.not_accessible,
  408: '等待服务器响应超时，请先确认操作结果，避免重复提交。',
  409: messages.state_conflict,
  413: '上传内容过大，请压缩图片或减少一次提交的文件数量。',
  415: '文件格式不受支持，请转换为 JPG 或 PNG 后重新上传。',
  500: '服务器处理请求时出错，请稍后重试。如果问题持续，请提供请求编号以便排查。',
  502: '暂时无法连接后端服务，请稍后重试。',
  503: '服务暂时不可用，请稍后重试。如果刚提交过内容，请先确认是否已保存。',
  504: '服务器响应超时，请先查看操作结果，避免重复提交。',
}

export function errorMessage(status: number, code: string, path: string, admin: boolean, retryAfter: number) {
  if (admin && status === 401 && path === '/auth/login')
    return '管理员登录失败，请核对管理员账号和密码，并确认账号仍处于启用状态。'
  if (admin && status === 401 && path === '/auth/password')
    return '无法验证当前密码或登录状态，请核对原密码，必要时重新登录。'
  if (status === 429) {
    const reason = code === 'application_rate_limited'
      ? '同一招募的申请需间隔 1 分钟，24 小时内最多申请 3 次。'
      : code === 'report_rate_limited' ? '今天的举报次数已达上限。' : '操作过于频繁。'
    if (!Number.isFinite(retryAfter) || retryAfter <= 0) return reason + '请稍后再试。'
    const next = new Date(Date.now() + retryAfter * 1000)
    const time = next.toLocaleString('zh-CN', {
      month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false,
    })
    return reason + '请在 ' + time + ' 后重试。'
  }
  if (code === 'invalid_fields' || code === 'invalid_input')
    return fieldHint(path)
  if (Object.hasOwn(messages, code)) return messages[code]
  if (status === 422) return fieldHint(path)
  return statusHints[status] || '请求未能完成，请检查网络后重试。如果已提交过内容，请先查看处理结果。'
}

const invalidationReasons: Record<string, string> = {
  account_restricted: '申请人的账号状态发生变化，原申请已失效。',
  deadline_passed: '招募已截止，未处理的申请自动失效。',
  unconfirmed_deadline: '截止前未确认，申请已结束。',
  recruitment_changed: '发起人修改了招募条件，原申请已失效。请先核对最新要求。',
  visibility_changed: '招募的可见范围已调整，原申请已失效。',
  recruitment_hidden: '招募已下架，原申请已失效。',
  recruitment_unavailable: '该招募已无法继续处理申请。',
  eligibility_changed: '申请人的加入资格发生变化，原申请已失效。',
  close: '发起人已关闭招募，原申请已失效。',
  end: '活动已结束，原申请已失效。',
  cancel: '活动已取消，原申请已失效。',
}

export function applicationReason(status: string, reason: string) {
  if (status === 'WITHDRAWN' && reason === 'converted_to_waitlist') return '已转候补'
  if (status === 'WITHDRAWN' && reason === 'account_deletion') return '账号进入注销流程，申请已自动撤回。'
  return status === 'INVALIDATED' && Object.hasOwn(invalidationReasons, reason)
    ? invalidationReasons[reason]
    : reason
}

export function verificationReason(reason: string) {
  return reason === 'review_timed_out' ? '申请超过审核期限，系统已自动退回。可重新提交认证材料。' : reason
}
