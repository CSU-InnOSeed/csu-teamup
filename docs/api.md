# 后端接口

学生端使用 `/api/v1`，管理端使用 `/admin/api/v1`。正文为 UTF-8 JSON，文件上传使用 multipart。两端使用各自的 `Authorization: Bearer <access_token>`，刷新时提交 refresh token。雪花 ID 一律使用十进制 JSON 字符串，状态、版本和数量使用对应 JSON 类型，时间使用带时区的 RFC3339；后端可能返回 `Z` 或服务器本地偏移（如 `+08:00`），客户端应按绝对时刻解析并按业务时区 `Asia/Shanghai` 展示。成功返回 JSON 或 204，失败返回 `{"code":"...","request_id":"..."}`。429 响应的 `Retry-After` 是秒数。普通列表用 `limit` 和 `offset`，默认 20 条、最多 50 条，发现用 `limit` 和 `cursor`。

## 学生端

### 账号找回与设备管理（PRD 01）

- 邮箱验证码用途新增 `reset`，仅向可找回账号的绑定邮箱发信。前端统一展示发送提示。验证码 5 分钟有效。
- `POST /auth/password-reset` 传 `email, challenge_id, code, new_password`，成功 204，回登录页。
- `POST /auth/password-change` 登录后传 `current_password, new_password`，成功 204。两种变更均执行 8–72 字节校验，所有学生端设备重新登录。
- `POST /auth/logout-others` 登录后调用，返回与登录同格式的新会话，浏览器使用 Cookie 模式。仅当前设备继续使用，无需改密。

### 通知偏好（PRD 04）

`GET /me/notification-preferences` 返回本人的完整偏好。`PUT` 提交同结构，成功 204。默认开启 verification、results、schedule，其他业务项 applications、chat、invitations、offers、favorites、subscriptions、starts 默认关闭。quiet 控制业务邮件免打扰，from、until 为北京时间 HH:mm，允许跨午夜。

配置 website 为学生站点绝对地址，未设置时采用首个 origins。验证码与改密回执独立于业务订阅。维护任务从 mail_tasks 领取到期的邮件，失败记录仅含原因类别。UNCERTAIN 表示邮件服务接收结果不明，需人工核实。log 模式只记录通知主题，SMTP 模式才实际发送。

### 组队名片与邀请（PRD 06）

- `GET /me/card` 读取名片，初始关闭且范围为 `SCHOOL`。`PUT /me/card` 携带 `version,action,scope,categories,project,role,skills,hours,goal,intro,college,grade`。`DRAFT` 私存，`PUBLISH` 开启 30 天，`UPDATE` 更新且不延期，`RENEW` 自操作日起续 30 天，`CLOSE` 关闭。跨校仅允许已选 `CITY` 的同城学生。
- `GET /team-cards` 接受 `category,q,skill,role,college,grade,hours,limit,offset`。`GET /team-cards/:id`、`/avatar` 与 `/options` 每次核对当前认证、可见范围及双向屏蔽。选项中含 `application_id` 的招募需处理原申请。
- `POST /recruitments/:id/invitations` 提交 `user_id,role,message,version`。普通邀请不占名额，到期取 48 小时和招募截止的较早者。`GET /me/invitations` 默认查询收到的邀请，可传 `sent=1`、`focus` 和分页。`POST /invitations/:id/{accept,decline,withdraw}` 返回最终状态。满员时返回 `FULL`，申请审核型接受成功直接写成员，拒绝后同队 7 天内不能重复邀请。

### 招募修改与本人确认（A1、A2）

1. 队长向 `POST /recruitments/:id/preview-edit` 提交完整编辑表单和队伍 `version`。返回 `token`、新旧条件、可用名额及受影响的申请、邀请、候补、成员人数。预览不改动名单。
2. 保存时将同一表单连同 `preview_token` 提交到 `PATCH /recruitments/:id`。影响范围变化时返回 `409 preview_changed` 和最新预览，无法覆盖已占用人数与有效留位时返回 `409 reserved_capacity`。按最新预览再次确认。
3. 单纯扩招保留原记录。时间、地点或费用变化后，原申请及留言保留，申请人从 `GET /me/applications?focus=<申请编号>` 读取 `terms`，向 `POST /applications/:id/reconfirm` 重新确认。本人确认后恢复审批，未确认前不计入队长可审批数。普通邀请的原有效期不延长。
4. 收到邀请的学生从 `GET /me/invitations?focus=<邀请编号>` 核对当前条件。接受邀请和重确认申请都使用当前 `terms.version` 作为 `terms_version`，提交 `review_token` 和相应的 `confirm_terms, confirm_fee, confirm_conflict`。冲突或条件变化后必须重新获取，收费和冲突须明确确认。队长不能读取他人的冲突日程。

### 按场次调整地点（A3）

`POST /occurrences/:id/preview-location` 接收 `version, team_version, scope, location_type, location`。`scope` 取 `ONE` 或每周活动的 `FUTURE`。可补充 `meeting_note`，省略时保留原说明。只改集合说明请提交 `note_only=true` 和 `meeting_note`，各场原有地点、方式和出席回应均保留。

核对 `changes` 后向 `POST /occurrences/:id/location` 提交相同参数和 `preview_token`。旧预览不可直接保存。换场后原请假保留，已确认的成员需再次回应。`sessions` 返回各场实际地点，成员集合说明只出现在获准访问的成员日程中。导出的日历为一次性快照。

### 继续搜索、订阅与待办（B1–B3）

- `GET /me/discovery-resume` 返回本人保存的一组筛选，无有效记录时返回 `null`。`PUT` 保存当前条件，14 天内有效，`DELETE` 清除。回到搜索时按当前身份和可见范围重新查询。
- 新建订阅使用 `match_version=2`，支持 `fee_type` 与 `evening`。旧订阅保留原匹配规则，编辑时可主动提交 `upgrade=true`。失效的身份和地域条件需要本人更新并传 `confirm_update=true`。刷新或续期本身不会恢复已失效的条件。个人冲突与排序不参与订阅匹配。
- `GET /notifications?filter=pending` 按有效截止、是否留位、产生时间及记录编号排序。同队待审批申请先合并再分页。`pending_total` 按事项计数并与 `GET /me` 一致，`group_total` 是卡片总数，`group_size` 是本卡人数。`filter=responses` 可单独查询须回应的场次。
- `due_at` 和 `server_time` 用于剩余时间，`held` 表示留位。`action_only=true` 的任务没有关联通知，不调用标记已读接口。历史和未读仍按消息时间倒序。候补邮件偏好由 `PUT /me/notification-preferences` 单独保存，邮件失败可单独重试，无需再次登记。

### 联系方式（B4）

发布、接受转让与 `PUT /recruitments/:id/contacts` 均支持 `contact_mode`。默认 `EXTERNAL`，须填写 1 至 3 项合法入口。仅站内联系要显式传 `IN_APP` 与 `contacts: []`。切换或转让成功后原联系方式及队伍二维码访问授权一同失效，切回外部模式需重新填写。编辑时使用打开表单时的队伍版本。已下载的图片无法收回。

### 竞赛分工与调剂（B5）

仅 `COMPETITION` 可提交可选数组 `role_plan`。每行包含唯一的 `name`（1 至 30 字）、正整数 `target`、可选 `skills`（至多 200 字）、该岗位的队外已确认人数 `external_count` 和是否由队长担任的 `owner`。新增岗位省略 `id`，修改时原样保留服务端生成的字符串 ID。编辑时不传数组会保留现有计划，传空数组可关闭尚无其他在岗成员或岗位留位的计划。模板与历史复用只复制岗位名、目标和技能。

启用后，详情、发现、申请、邀请和候补的队伍摘要用 `role_availability` 列出各岗位的目标、在岗成员 `members`、队外人数、有效留位 `reserved` 和缺口 `remaining`。通用席位的 ID 为 `general`，表示本人选择「暂不分岗」。`memberships.role` 仍表示管理权限，`role_id` 独立记录分工。任何录取还须满足团队剩余人数，岗位已齐返回 `409 role_full`，岗位已更改或需重新选择时返回 `409 role_changed`。

| 接口 | 角色计划启用后的约定 |
| --- | --- |
| POST `/recruitments/:id/{applications,join,invitations,waitlist}` | 传 `role_id`。审批型申请可传 `flexible=true` 表示愿意收到提议，允许保留已齐的原意向。普通邀请与提议均不留位。 |
| GET `/recruitments/:id/applications` | 可传 `role_id`、`flexible=1`，等待学生回应的记录按 `status=ROLE_OFFER` 筛选。 |
| POST `/applications/:id/flexibility` | 申请人传布尔值 `flexible`，撤回意愿时同时结束当前提议。 |
| POST `/recruitments/:id/role-offers` | 队长提交队伍 `version`、目标 `to_id`、工作说明 `message`（1 至 300 字），以及 `application_id` 或 `membership_id` 之一。同一学生同时最多一份有效提议。 |
| POST `/role-offers/:id/{accept,decline,withdraw}` | 学生确认时提交 `to_id,terms_version`，申请人另传本人最新 `role_offer.terms` 的 `review_token` 与相应安排、费用、冲突确认。成员转岗保留原成员关系。拒绝仅撤回调剂意愿，队长可撤回提议。返回 `FULL` 时未录取，原申请保留。 |
| POST `/applications/:id/reconfirm` | 需重选岗位时连同新条件确认一并提交 `role_id`。岗位名称或技能调整仅影响相关申请、邀请、候补和提议。 |
| POST `/waitlist/:id/{offer,reconfirm,accept}` | 队长可明确指定补位 `role_id`，若与意向不同，记录另返回 `proposed_id`。学生重新确认时须选择岗位，接受时传本次实际补位的 `role_id` 和原有版本、操作标识。直接加入型仅按顺序给匹配岗位的候补留位。 |

### 候补及空位（PRD 09）

- `POST /recruitments/:id/waitlist` 提交 `version,role?,skills?,convert_id?`，仅在仍可招募且已满时开放。转候补要求明确传本人待审申请 ID。队长可 `POST /applications/:id/ask-waitlist`，申请人可 `POST /applications/:id/decline-waitlist` 保留原申请。
- `GET /me/waitlist` 支持分页、记录 `focus` 或当次 `action`。现任队长使用 `GET /recruitments/:id/waitlist`，直接型匿名展示顺位，审批型额外展示本人同意填写的技能与角色。
- `POST /waitlist/:id/{offer,accept,withdraw,reconfirm}` 提交候补记录 `version`，确认、放弃邀约或重新确认时同时提交当次 `action_id`。窗口为 30 分钟与剩余招募时间的较小者，到期即无效。`reserved_count` 为保留席位，`remaining_count` 已扣除在队人数、平台外人数和有效保留。直接型优先顺延，审批型由队长选择后才保留。

### 收藏与新招募订阅（PRD 07）

- `GET /me/favorites` 支持分页和 `open=1`，无权查看时仅保留自己的收藏记录。`PUT /me/favorites/:id` 收藏，`DELETE` 取消，`PATCH` 提交 `version,deadline_enabled,low_enabled,open_enabled`。收藏默认开启三类站内提醒。可分配席位变化在北京时间同一天、同一队伍最多提醒一次。截止提醒安排在截止前 24 小时。
- `GET /me/subscriptions` 接受分页与 `focus`，`POST` 创建，`PATCH /me/subscriptions/:id` 修改名字、暂停或修改条件，`DELETE` 提交当前 `version`。筛选参数为 `school_id,campus_id,city_id,category,q,time,location_type,join_mode,include_full`，另含 `name,paused,version`。相同条件返回已有记录并标记 `existing`，不可用条件标记 `needs_update`。自动定位排序和分页游标不参与匹配。
- 仅发布时匹配当前有效订阅。命中多个条件只产生一次 `SUBSCRIPTION_MATCH`，发送邮件前再次核对订阅、可见性和成员关系。

### 活动日程与出席（PRD 10）

所有时间戳使用带时区的 RFC 3339，日期和每周规则按北京时间解释。旧 `RECURRING` 与 `FLEXIBLE` 仍显示文字说明。`FIXED` 产生一场并允许跨日。`WEEKLY` 传首次 `start_at`、同日 `end_at`、`weekday`（周一为 1）和 `repeat_until`（含当天，YYYY-MM-DD），每周一次，最多 26 场。招募截止不得超过最后一场结束和发布后 90 天。每周队伍的 `sessions` 返回尚未结束的有效场次，实际时间以场次为准。

| 接口 | 行为 |
| --- | --- |
| GET `/me/calendar?team_id=&date=` | 当前成员的 `items` 和未指定日期时的 `undated`。日期过滤包括跨入当天的场次。招募关闭不移除日程 |
| GET `/occurrences/:id` | 校验当前成员关系，提供本人出席状态、是否可操作和排期版本。仅现任队长可见 `roster` 及 `external_count` |
| POST `/occurrences/:id/attendance` | 传场次 `version` 和 `response`，可选 `GOING`、`LEAVE`、`PENDING`。开始或取消后只读，请假不释放席位 |
| POST `/occurrences/:id/{reschedule,cancel}` | 队长传 `version, team_version, confirm=true, scope=ONE` 或 `FUTURE`。改期另传 `start_at, end_at`。调整系列须重新评估未决申请、邀请和候补。全部剩余周次取消时停止招募，单次指定活动取消沿用原活动取消流程 |
| GET `/recruitments/:id/conflicts` | 仅本人可读。申请、直接加入、接受邀请和确认候补前检查冲突，未传 `confirm_conflict=true` 且有冲突时返回 409。审批入队时仍有冲突则单独通知申请人 |
| GET、PUT `/me/calendar-preferences` | 学生的站内提醒开关 `day`（24 小时）、`short`（2 小时）及 `version`。两项默认开启，业务邮件另需订阅 `starts` |
| GET `/occurrences/:id/export` | 下载单场日历快照。每周活动可加 `?remaining=1` 导出尚未结束的有效场次。取消、待定和已离队不能导出 |

### 学生端接口一览

| 方法与相对路径 | 请求与用途 |
| --- | --- |
| POST `/auth/email-challenges` | `email, purpose`，支持 `register`、`bind`、`change_old`、`change_new`、`deletion`、`appeal`；注册时邮箱已设置密码返回 409，绑定、换绑和注销发码需要登录。返回 `challenge_id, expires_in, resend_after` |
| POST `/auth/register` | `email, challenge_id, code, username, password, agreement_version, return_to?`，校验注册邮箱验证码并创建账号，返回与登录相同的令牌对。用户名 3–20 位，以字母开头，可含字母、数字和下划线且不区分大小写；密码 8–72 位 |
| POST `/auth/login` | `account, password, return_to?`，`account` 为用户名或邮箱，返回 `access_token, refresh_token, expires_in, return_to?` |
| GET `/auth/username-availability?username=` | 注册前检查用户名是否可用，返回 `{"available": bool}`；用户名格式非法返回 422 |
| POST `/auth/sms-challenges` | `phone, purpose`。仅支持 `deletion`，需要登录 |
| POST `/auth/refresh` | `refresh_token`，返回新令牌对，旧 refresh token 随即失效 |
| POST `/auth/logout` | 撤销当前令牌家族 |
| GET `/help` | 公开的审核时段和申诉说明 |
| GET `/me` / PATCH `/me` | 本人资料、认证及待办；`account` 含 `username`，可修改 `nickname, avatar_id, bio, interests, skills`。头像 ID 用 `"0"` 清除 |
| POST `/me/email-bind` | `email, challenge_id, code`，为存量手机号账号绑定邮箱，需先请求 `purpose=bind` 的邮箱验证码；已绑定返回 409 |
| POST `/me/phone-bind` | `phone`，登录后直接绑定手机号，无需验证码，已绑定或号码被占用返回 409 |
| POST `/me/phone-change` | `phone`，直接提交新手机号，无需验证码，成功后重新登录 |
| POST `/me/email-change` | `old, new` 各为 `{email, challenge_id, code}`，需先请求 `purpose=change_old` / `change_new` 的邮箱验证码，成功后重新登录 |
| POST `/me/deletion-request` | `email` 或 `phone` 二选一，另传 `challenge_id, code, confirmed`，立即冻结账号并进入清理流程 |
| GET `/cities`、`/schools?q=`、`/schools/:id/campuses`、`/categories` | 公共字典 |
| POST `/school-suggestions` | `school, campus?, city` |
| GET `/school-suggestions/:id` | 仅申请人可查。通知 `SCHOOL_SUGGESTION_RESOLVED` 的 `reference_id` 对应申请 ID，返回原申请、状态和 `resolution`。 |
| GET `/me/verification` | 本人当前身份、审核状态和历史轮次 |
| POST `/verification-requests` | `school_id, campus_id, name, student_no, asset_ids, consent_version, note?, card_expires_at?`。证件到期时间为 RFC 3339，按北京时间当日 23:59:59 提交，未注明可省略。已到期返回 422 `verification_card_expired`。 |
| GET `/verification-requests/:id` | 仅本人，包含提交的结构化资料与受控图片 ID |
| POST `/verification-requests/:id/withdraw` | `version` |
| POST `/assets?purpose=VERIFICATION` | multipart 的首个字段为 `file`。目的还可选 `AVATAR, RECRUITMENT, CONTACT, REPORT, FEEDBACK`。浏览器可选 20 MiB 以内原图，按需处理后逐张发送。接口接收 JPG、PNG，头像上限 5 MiB，其余 10 MiB，最多 2400 万像素。服务端去除元数据，优先保留认证和二维码细节，重编码超限时逐步调整质量和尺寸。422 区分 `image_too_large`、`image_too_many_pixels`、`invalid_image`、`image_too_large_after_processing`。 |
| GET `/assets/:id/content?context=` | 根据上传目的检查当前访问权限；读取他人的头像时传招募上下文 ID。已绑定头像和招募图片支持私有缓存，每次重新鉴权后按 `If-None-Match` 返回 304 或图片内容，其余图片保持 `no-store`。 |
| GET `/me/drafts` / POST `/me/drafts` | 本人草稿列表／新建。请求为 `{"payload":{...}}`，支持不完整招募字段 |
| PATCH / DELETE `/me/drafts/:id` | PATCH 传 `version, payload`，DELETE 传 `version` |
| GET `/recruitments` | 发现，见下方筛选参数 |
| GET `/recruitments/:id` | 按当前账号可见性返回详情 |
| GET `/recruitments/:id/reuse` | 现任队长可读取未下架的历史招募复用字段，不含联系人、图片、旧日期、成员和队伍状态 |
| GET / POST `/me/templates`，PATCH / DELETE `/me/templates/:id` | 本人模板列表及创建、更新和删除。名称 1 至 30 字，每人最多 20 份，更新与删除必须携带 `version` |
| POST `/me/recruitment-preview` | 按发布输入校验校园身份、分类、时间、容量与联系方式，返回招募摘要，不产生队伍 |
| POST `/recruitments` | 发布，必带 `Idempotency-Key`，可传 `draft_id, draft_version` 成功后移除对应草稿 |
| PATCH `/recruitments/:id` | 提交完整表单、`version` 和上文的 `preview_token`。关键字段和范围变更须传 `confirm_changes: true`。省略 `asset_ids` 保留图片，空数组移除图片 |
| POST `/recruitments/:id/{pause,resume,close,end,cancel}` | `version?`、`reason?`；取消必填原因 |
| GET / POST `/recruitments/:id/applications` | 队长按 `status, role, held=1, sort=newest, focus` 筛选，申请提交 `version, message, intended_role`，留言 1 至 300 字，角色选填最多 30 字 |
| POST `/applications/:id/{hold,release,nudge,conversation}` | 当前队长保留、取消保留，申请人满 24 小时后提醒一次，或当前队长与有效申请人建立私聊。保留不占位 |
| POST `/applications/:id/{withdraw,accept,reject}` | 撤回、通过或拒绝；拒绝可传 `reason`。审批失去资格的申请会返回实际结果 `INVALIDATED` |
| POST `/recruitments/:id/join` | 直接加入，提交 `version, message?` |
| GET `/recruitments/:id/members` | 当前成员读取名单 |
| POST `/recruitments/:id/leave` | 可传 `reason` |
| POST `/recruitments/:id/members/:user_id/remove` | 发起人移除，必须传 `reason` |
| POST `/recruitments/:id/transfers` | 发起转让，提交目标 `user_id` 及招募 `version` |
| GET `/transfers/:id` | 转让双方读取当前状态 |
| POST `/transfers/:id/{accept,reject,withdraw}` | 提交转让单 `version`，接受同时提交新的 `contacts` |
| GET / PUT `/recruitments/:id/contacts` | 有效认证的当前成员读取；发起人修改提交 `version, contacts` |
| GET `/me/recruitments` | `relation=owned\|joined`，owned 的 `status=ACTIVE\|ENDED\|CANCELLED`，joined 的 `status=current\|history` |
| GET `/recruitments/:id/share` | 公开招募只返回可转发字段。可读的本校、同城招募仅给通用文案与路径，未授权与不可用返回 404 |
| GET `/me/resumes`，PUT / DELETE `/me/resumes/:id` | 本人选择的待继续记录，最多 10 条，保留 14 天。写入不判断目标是否存在，读取按当前权限补充摘要，完成投递或入队后移除 |
| GET `/me/applications` | 个人申请支持 `status,focus`，返回当前成员关系、可见招募摘要和可执行动作 |
| GET `/notifications` / `/notifications/unread-count` | 消息列表支持 `filter=all\|unread\|pending\|responses`，待处理与已读独立 |
| POST `/notifications/:id/read` / `/notifications/read-all` | 标记已读，204 |
| GET / PUT `/me/chat-settings` | 陌生人私聊开关 `allow_strangers`，默认开启，关闭后同一招募的有效申请双方或当前同队成员可以沟通 |
| GET `/me/blocked-users`，PUT / DELETE `/me/blocked-users/:id` | 本人黑名单、拉黑或解除。双向限制，仍保留历史与成员关系 |
| PUT `/conversations/:id/mute` | `muted` 仅改变本人的汇总角标和未读邮件，不影响此会话内的未读数 |
| POST `/reports` 的 `CHAT` 类型 | `object_id` 是会话编号，`message_ids` 选 1 至 10 条对方的消息。加密副本在结案 30 天后清理。后台 GET `/admin/api/v1/reports/:id/evidence` 要求 `report:manage` 并记录查阅审计 |
| POST `/recruitments/:id/conversations` | 发起或复用与招募发起人的私聊；首次 201，已有 200 |
| GET `/me/conversations` | 私聊会话列表，`limit/offset`，按最后活动倒序 |
| GET `/me/conversations/unread-count` | 未读消息数和未读会话数 |
| GET `/conversations/:id` | 参与者读取会话和对方资料 |
| GET `/conversations/:id/messages` | 历史消息，`before_id` 向旧翻页、`after_id` 增量同步；`limit` 默认 30、最大 100 |
| POST `/conversations/:id/messages` | `body, client_id?`；正文 1–2000 字符，相同 `client_id` 重试幂等 |
| POST `/conversations/:id/read` | 可选 `message_id`，空表示读到最新；只前进不后退，204 |
| POST `/chat/ws-ticket` | 换取 60 秒一次性 WebSocket ticket，返回 `ticket, expires_in` |
| GET `/users/:id/profile?context=` | 传可访问的招募 ID，按作者、成员或申请上下文授权 |
| POST `/reports` | `object_type=RECRUITMENT\|USER\|CONTACT, object_id, context_id?, reason, description, asset_ids?`。理由为 `FRAUD, HARASSMENT, FEES, PRIVACY, OTHER` |
| GET `/me/reports`、`/me/reports/:id` | 本人举报及处理结果 |
| POST `/feedback` | 登录即可提交，无需校园认证。`message` 与 `asset_ids` 至少提供一项。文字去除首尾空白后最多 1000 字，最多绑定 3 张本人上传的 `FEEDBACK` 图片（JPG 或 PNG，每张不超过 10 MB）。每个账号每小时最多 10 次。成功返回 201 和反馈记录。 |
| GET `/me/feedback`、`/me/feedback/:id` | 仅本人可查。列表按新到旧分页，可按 `status=OPEN` 或 `RESOLVED` 筛选。详情含有效的 `asset_ids`，已回复时提供 `resolution` 和 `decided_at`。图片通过 `/assets/:id/content` 读取。 |
| POST `/appeals` / GET `/me/appeals` | `object_type=RECRUITMENT\|VERIFICATION\|PHONE_CHANGE, object_id, message`；查看本人申诉 |
| POST `/auth/account-appeals`、`/auth/account-appeals/:id/status` | 禁用账号用 `appeal` 用途的邮箱证明（`email, challenge_id, code`）提交和查看自己的申诉；创建时须传 `message`，每次请求消费一份证明 |
| POST `/events/batch` | `events` 最多 20 条，每条为 `id`（UUID）、`type`、`reference_id`、`channel?`。支持 discovery_view、recruitment_view、notification_opened、contact_opened、contact_copied、subscription_view、subscription_saved、editor_published、editor_cancelled。后两种需要 elapsed_seconds |

加入、审批、转让等写操作支持 `Idempotency-Key`。相同操作、对象、用户和键若对应不同请求体会返回 409。响应超时后以原请求体和原键重试，也可先查我的申请或成员状态。

### 私聊与 WebSocket

从招募详情发起私聊要求可读，不能给自己发起会话。队长也可从有效申请进入与该申请人的会话。会话按 `recruitment_id + 双方账号` 唯一。非参与人无法读取历史，转让队伍不会转交私聊。每次发送都会重新检查账号、拉黑和陌生人设置。收到 `403 chat_unavailable` 应停止重试，解除限制后只能发送新消息。

消息正文 1–2000 字符。`client_id` 由客户端生成（建议 UUID），同一发送者在同一会话内重复提交相同 `client_id` 只落一条，用于网络超时后的安全重试。`GET /conversations/:id/messages` 默认返回最新 30 条，`before_id` 取更早一页，`after_id` 取指定 ID 之后的新消息，两者不能同时传；返回 `{"items":[...],"has_more":bool}`，消息按 ID 升序。发送成功会推进发送者自己的已读游标；未读数由收件人自己的已读游标实时计算。

WebSocket 只做推送，消息仍先落 PostgreSQL。浏览器不能给握手设置 `Authorization`，所以先 `POST /chat/ws-ticket` 获取 60 秒有效、使用一次即失效的 ticket，再连接 `wss://<host>/api/v1/chat/ws?ticket=<ticket>`。连接后依次可能收到 `connected`、`message.created`、`conversation.created`、`conversation.read` 事件。断线、切换标签页或切换到其他实例后必须用 `after_id` 补齐，不能把 WebSocket 当作可靠投递。多实例部署时连接只存在于当前进程，收到通知的实例不一定是写库实例；建议连接建立后立即同步，并每 30–60 秒兜底同步。完整字段、缓存与 Dexie.js 前端参考实现见 [私聊与前端缓存](chat.md)。

### 发现页定位与筛选

1. 首次进入默认发现页时先请求 `GET /api/v1/recruitments?scope=all`。在安全上下文且城市边界文件可用时，前端在后台调用 `navigator.geolocation.getCurrentPosition()` 并设置超时。
2. 定位成功后，在本地根据城市边界查找城市名称，并与 `GET /api/v1/cities` 的城市字典匹配。匹配成功且用户仍停留在未筛选的列表顶部时请求 `GET /api/v1/recruitments?scope=all&preferred_city_id=<城市 ID>`。同城招募优先，其余可见招募随后显示，每组按发布时间和 ID 倒序。发现接口只接收城市 ID。
3. 用户拒绝定位、定位不可用或未能匹配城市时，保留初始列表，按发布时间和 ID 倒序展示全部可见招募。省略 `scope` 时也默认全部。翻页时保留原来的筛选及 `preferred_city_id`，并传 `next_cursor` 对应的 `cursor`。位置或筛选改变时从第一页请求。

`scope=school|city|all` 决定地域筛选。切换到「本市」时传 `scope=city&city_id=<城市 ID>`，其中 `city_id` 用于筛选，`preferred_city_id` 用于排序。「本校」默认使用有效校园认证的学校。游客和未认证用户仅可浏览 `PUBLIC` 招募，`SCHOOL` 招募需要有效的同校认证，`CITY` 招募需要有效的同市校园认证。地域筛选和定位排序沿用这些权限。

其他筛选参数包括 `school_id, campus_id, city_id, category, q, location_type, join_mode, fee_type, include_full=true`。`time` 支持 `today, tomorrow, week, weekend, recurring, undated` 或指定日期 `YYYY-MM-DD`。`evening=true` 选取北京时间 18 点及以后开始的场次，与 `undated` 互斥。`sort=start` 按最近开始排序，`hide_conflicts=true` 按本人日程隐藏冲突。日期、地点和冲突均按同一个实际场次匹配。

关键词 `q` 最多 50 字，多个词可分别命中标题、说明、参与要求、公开地点、标签及可见分类信息。启用岗位计划后只搜索计划中的岗位名和技能，忽略已隐藏的旧岗位文字。`match_reasons` 说明命中依据。翻页传原样的 `next_cursor`，不要把它解析成队伍编号。

发布示例，适用于 `POST /api/v1/recruitments`。具体时段改用 `FIXED` 与 `start_at, end_at`，周期活动使用 `RECURRING`、`time_note` 和可选首次 `start_at`。范围为 `SCHOOL/CITY/PUBLIC`，加入方式为 `APPLICATION/DIRECT`。联系类型含 `WECHAT, QQ, QQ_GROUP, WECHAT_QR, QQ_QR`；二维码用 `asset_id` 替代 `value`。费用类别为 `FREE, AA, OTHER`，后两种须填 `fee_note`。

```json
{
  "category": "SPORT",
  "title": "周末球场约球",
  "description": "周末到学校运动场一起踢足球。",
  "time_type": "FLEXIBLE",
  "time_note": "周末等大家到齐后协调开场时间",
  "location_type": "OFFLINE",
  "location": "学校运动场",
  "visibility": "SCHOOL",
  "join_mode": "APPLICATION",
  "capacity": 8,
  "external_count": 2,
  "fee_type": "FREE",
  "tags": ["欢迎新手"],
  "extra": {"sport": "足球"},
  "contacts": [{"type": "QQ_GROUP", "value": "123456"}]
}
```

## 管理端

| 方法与相对路径 | 权限与用途 |
| --- | --- |
| POST `/auth/login` | `username, password`，进入独立身份域 |
| POST `/auth/password`、`/auth/refresh`、`/auth/logout` | 修改密码传 `current_password, new_password`；刷新传 `refresh_token` |
| GET `/overview`、`/stats` | 工作概览和基础业务指标，`/overview` 的 `open_feedback` 为待处理反馈数 |
| GET `/stats/users` | `overview:read`，返回当前用户数、注册趋势和同期对比。详见[用户增长](#用户增长) |
| GET `/stats/weekly?date=YYYY-MM-DD` | `overview:read`，返回日期所在周的聚合统计，省略日期取本周。详见[组队周报](#组队周报) |
| GET `/verification-requests` | `VERIFIER`，审核队列，可按 `status` 筛选（`PENDING`、`APPROVED`、`REJECTED`、`WITHDRAWN`、`REVOKED`），不传状态时查询全部。列表每行和审核详情顶层返回 `applicant_nickname`、`school_name`、`campus_name`，列表不返回证件姓名和学号 |
| GET `/verification-requests/:id`、`/verification-requests/:id/assets/:asset_id` | `VERIFIER`，详情及带水印的材料读取 |
| POST `/verification-requests/:id/{approve,reject}` | `VERIFIER`，审核传 `version, reason?, valid_until?`。退回必填原因。通过时可同时更正证件到期日期，见下文。 |
| POST `/users/:id/revoke-verification` | `VERIFIER`，须传 `reason` |
| GET `/recruitments`、`/recruitments/:id`、`/recruitments/:id/assets/:asset_id` | `MODERATOR`，按类别、学校、城市、状态查询和巡检 |
| POST `/recruitments/:id/{hide,restore}` | `MODERATOR`，下架传 `reason` |
| GET `/users` | `USER_ADMIN`，脱敏账号列表，可传 `status`。`status=CURRENT` 按看板当前用户总数的口径筛选 |
| POST `/users/:id/{disable,restore,revoke-sessions,complete-deletion}` | `USER_ADMIN`，禁用须传 `reason` |
| GET `/reports`、`/reports/:id`、`/reports/:id/assets/:asset_id` | `MODERATOR`，举报与证据。列表传 `status=UNRESOLVED` 合并查询待处理和处理中的工单 |
| POST `/reports/:id/decision` | `MODERATOR`，`status=IN_REVIEW\|RESOLVED\|DISMISSED, resolution?`，结案必填结论 |
| GET `/reports/:id/contact`、`/reports/:id/contact/assets/:asset_id` | `CONTACT_REVIEWER`，限未完结的联系举报工单，读取留审计 |
| GET `/feedback`、`/feedback/:id`、`/feedback/:id/assets/:asset_id` | `feedback:manage`（`SYSTEM` 或 `MODERATOR`）。列表支持 `status=OPEN` 或 `RESOLVED`、`limit` 和 `offset`，不传状态时查询全部。图片须属于对应反馈，读取留审计。 |
| POST `/feedback/:id/resolve` | 同反馈权限。提交 `resolution`（1–500 字），成功返回 204。状态改为 `RESOLVED`，图片保留至回复后 90 天。回复、审计和 `FEEDBACK_RESOLVED` 通知在同一事务内写入，通知的 `reference_id` 为反馈 ID。重复处理返回 409。 |
| GET `/appeals`、POST `/appeals/:id/resolve` | `USER_ADMIN`，查询和处理申诉，处理须填 `resolution` |
| GET/POST `/cities`、`/schools`，GET `/schools/:id/campuses`，POST `/campuses` | `MODERATOR` 或 `SYSTEM`，写入传 `name, enabled`，校区额外传 `school_id, city_id` |
| PATCH `/{cities,schools,campuses}/:id`，GET `/campuses/:id/impact` | 同字典权限，城市纠错先读影响再传 `confirm_city_change: true` |
| GET `/categories`、PATCH `/categories/:code` | 同字典权限，写入传 `name, enabled` |
| GET `/school-suggestions`、POST `/school-suggestions/:id/resolve` | 同字典权限，列表可按 `status=OPEN` 或 `RESOLVED` 筛选。处理时仅回复传 `resolution`（1–300 字），核实补录传 `mapping: {school, campus, city}`（各 1–100 字），二选一。复用同名记录，新增并启用缺失项，停用项或同校区城市冲突返回 409。字典更新、结案、审计与通知同事务提交，不授予校园认证。 |
| GET `/audit`、`/audit/mine` | 全局审计需 `SYSTEM`，其他管理员可查本人记录 |
| GET `/jobs/assets`、POST `/jobs/assets/:id/retry` | `SYSTEM`，失败的对象清理及手动重试 |
| GET/PUT `/policy` | `SYSTEM`，提交完整设置和当前 `version`，认证期限、超时和容量的改动只用于新记录 |
| GET/PUT `/policy/verification-mail` | 需 `rbac:manage`。返回邮件开关 `enabled`、去重后的 `recipient_count` 和渠道版本 `version`，附带 `qq_configured`、`qq_enabled`、`qq_state`、可选的 `qq_expires_at` 和 `qq_delivery`。PUT 传布尔值 `enabled` 和当前 `version`，过期返回 409。PUT 解除群绑定或取消未完成的绑定，切回邮件或关闭提醒，已关闭期间的申请不补发。 |
| POST `/policy/verification-qq/bind` | 需 `rbac:manage`。传 `version`，返回 202 及新版本、一次性 `command` 和 `expires_at`。轮询上方 GET，`waiting` 时在目标群 @ 机器人并发送指令。匹配成功后自动发送一条无业务数据的测试消息。 |
| POST `/policy/verification-qq/activate` | 需 `rbac:manage`。在 `confirm` 状态提交当前 `version` 和群内收到的 6 位 `code`。返回更新后的渠道配置。确认码错误或过期返回 422。详情见[群提醒说明](qq-review.md)。 |
| GET/POST `/admins`、PATCH `/admins/:id` | `SYSTEM`，查询、创建或停用管理员；创建传 `username, password`，状态修改传 `enabled` |
| GET `/admins/:id/roles`、PUT/DELETE `/admins/:id/roles/:role` | `SYSTEM`，查看权限定义、授予或撤销角色 |

站内通知和业务在同一 PostgreSQL 事务落库，前端轮询即可读取。私聊消息同样先写 PostgreSQL，WebSocket 只推送增量。Redis 只缓存公共分类字典、限流窗口和短时私聊 ticket，队伍访问、联系人读取和校园认证资格始终查询业务库。

### 审核时更正证件到期日期

审核详情中的 `verification.card_expires_at` 是当前证件到期时间，未填写时省略。只有 `POST /admin/api/v1/verification-requests/:id/approve` 支持在通过的同时更正。

- 默认保留原值。更正时传 `corrected_card_expires_at`（RFC 3339，北京时间到期日 23:59:59）。核对证件确未注明到期日后，传 `clear_card_expiry: true` 清空原值。两种操作互斥，传 `null` 不会清空日期。
- 更正或清空时应同时提交当前 `version` 和 `reason`（去除首尾空白后 1–300 字）。按北京时间比较日期，未改变时返回 422 `unchanged_card_expiry`。审核人、申请单号、原日期、新日期及原因记录在 `verification_card_expiry_corrected` 审计事件中。日期、审核状态、认证身份、审计及通知在同一事务提交，失败时全部回滚。
- 认证期限取申请时保存的系统期限、更正后的证件到期时间、审核人选填的 `valid_until` 中最早的有效上限。证件已过期时返回 422 `verification_card_expired`，单独延后 `valid_until` 无法通过。审核截止时间和版本检查仍然生效。

### 用户增长

`GET /admin/api/v1/stats/users` 只返回学生账号的汇总数据，排除标记为 `is_test` 的账号。统计时刻 `as_of` 和每日边界均按北京时间计算。管理员存放在独立账号表中。

- `total` 为当前用户总数，包含正常、禁用和待注销账号，排除已注销账号。`verified` 为其中账号正常且校园认证仍有效的用户数。
- `today`、`last_7d` 和 `last_30d` 的 `count` 分别为今天、近 7 天、近 30 天的新增人数，包含今天，按注册时间计算，后续注销不扣减。各自的 `previous` 将整个统计区间向前移动 1、7 或 30 天。例如，周三 10 点的近 7 天截至周三 10 点，对比期截至上周三 10 点。
- `daily` 按日期升序返回含今天在内的 30 项，每项含 `date`（YYYY-MM-DD）和 `count`，无注册的日期填 0。

### 组队周报

工作概览读取 `GET /admin/api/v1/stats/weekly`，按北京时间取周一零点至下周一零点的半开区间。`date` 取这一周中的任一天，省略时取本周。未来日期、无效日期以及周一起点距当前超过 90 天的请求返回 422。`from` 和 `through` 为展示用的周一和周日，`today` 为北京时间今天。每次读取在同一个只读事务快照中进行。

| 字段 | 样本及口径 |
| --- | --- |
| `recovery` | 找回验证码邮件获接收的独立学生中，30 分钟内重置并登录的学生。排除标记 `is_test` 的账号 |
| `applications` | 提交满 24 小时的审核型申请中，24 小时内批准或拒绝的数量。另列所有已决申请的中位数和 P90、撤回、失效及待审数 |
| `resumes` | 认证通过时还有有效意向的独立学生中，24 小时内再次打开对应招募的人数。已结束、不可见按目标计数 |
| `deliveries`、`skips` | 按任务创建时间和事件类型汇总，失败率分母为尝试过的任务。即时 P95 排除合并和免打扰延迟。按原因列跳过数，投递历史仅保留近 30 天 |
| `reports` | 有效私聊举报中创建或归并工单的次数，幂等重放不增加样本。处理时间另按本周结案统计 |
| `invitations` | 按发出时间统计普通邀请及有效期内应邀入队数，另列拒绝、撤回、到期和满员 |
| `with_results`、`empty`、`matches` | 按登录学生去重，前两项区分看到入口时是否有结果。后者在通知后 7 天内核对查看与报名先后顺序 |
| `direct`、`approval` | 按同一队伍实际空位计数，依次邀约多人仍算一个空位，待补齐到确认按秒统计 |
| `attendance` | 按场次开始时的成员区间和有效场次版本，统计已确认或请假的人次，不含平台外人数 |
| `publishing` | 每种编辑入口及分类的样本数和编辑耗时中位数。取消、草稿恢复分别列示，同一次发布的重复上报去重 |

比率指标返回 `sample` 与 `success`，分母为零时页面显示「无样本」。耗时为秒，缺少分位值表示没有符合条件的样本。回访、新申请、邀请和订阅等观察期未结束时，数据还会变化。周报不返回姓名、邮箱、证据正文、私聊、招募详情或学生编号。

`POST /api/v1/events/batch` 的学生端新增事件只允许以下组合。订阅入口的 `channel` 为 `EMPTY` 或 `RESULTS`，`subscription_view` 引用为零，`subscription_saved` 引用本人的订阅。`editor_published` 引用 10 分钟内由本人发布的招募，`editor_cancelled` 引用为零。编辑入口为 `BLANK`、`HISTORY`、`TEMPLATE`、`DRAFT` 或 `EXAMPLE`，`elapsed_seconds` 为 0 至 604800 的整数。找回、认证意向和举报观察由后端记录。
