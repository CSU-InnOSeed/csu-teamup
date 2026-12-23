# 麓伴 · 组队功能需求与配套版本

2026 年 12 月 16 日 · 学生端、运营后台与服务端

## 本轮组队体验改进

队长扩招时保留原报名，改时间、地点或费用后，申请人有机会重新决定。下列需求与对应的[浏览器用例](../../tests/e2e/README.md)一同存档。涉及同一流程的规则以 12 月 16 日的确认稿为准。

| 优先级 | 需求 | 验收入口 |
| --- | --- | --- |
| P0 | [A1 扩招与关键条件变更](prd-a1-recruitment-changes.md) | [编辑、重确认和通知](../../tests/e2e/a1-changes.spec.mjs) |
| P0 | [A2 接受邀请前确认](prd-a2-informed-invitations.md) | [费用与时间冲突](../../tests/e2e/a2-informed.spec.mjs) |
| P0 | [A3 按场次调整地点](prd-a3-occurrence-location.md) | [集合说明、请假和日历](../../tests/e2e/a3-location.spec.mjs) |
| P1 | [B1 认证后继续搜索](prd-b1-discovery-verification.md) | [跨设备返回](../../tests/e2e/b1-discovery.spec.mjs) |
| P1 | [B2 搜索与订阅](prd-b2-search-subscriptions.md) | [筛选与旧订阅](../../tests/e2e/b2-search.spec.mjs) · [竞赛岗位](../../tests/e2e/b2-role-search.spec.mjs) |
| P1 | [B3 待办分组与截止顺序](prd-b3-action-inbox.md) | [留位、分组与提醒](../../tests/e2e/b3-actions.spec.mjs) |
| P1 | [B4 联系方式](prd-b4-contact-choice.md) | [站内私聊、二维码与转让](../../tests/e2e/b4-contact.spec.mjs) |
| P1 | [B5 竞赛岗位与调剂](prd-b5-competition-roles.md) | [岗位、同意与容量](../../tests/e2e/b5-roles.spec.mjs) |

本地配对后端的完整提交号见 [backend-revision](../../tests/e2e/backend-revision)。新接口及响应字段见配对后端的 `docs/api.md`。历史配对及测试结果仅对应下方注明的日期。

## 2026 年 12 月 15 日开发基线

学生打开分享链接，即使隔天通过校园认证，也能接着申请原来的队伍。队长可以先沟通再审批。多人争取最后一个名额时，只有一人能加入。入队后，每个人都能弄清楚哪天参加、时间是否变化、自己是否已经确认。

本目录将开发时使用的 10 份需求与前端一起版本管理。需求文档中的背景描述以 v0.2.0 为准，原验收框保留为核对清单。各模块的自动化场景和复跑方法见[浏览器验收](../../tests/e2e/README.md)。前后端按 `csu-teamup-frontend` 和 `csu-teamup` 放在同一父目录后，跨仓库源码链接可以直接打开。

## 模块范围

原编号保留，按四阶段开发 10 个模块。第 08 项群聊与队内公告、第 12 项及之后的功能均不在本轮。每份文档第 3 节列用户故事和验收清单，第 6 节列业务规则，第 9 节集中列出标有 `[默认方案]` 的建议值。

| 模块 | 核心功能 | 故事数 | 需求数 |
| --- | --- | ---: | ---: |
| [01 学生找回密码与账号管理](prd-01-account-recovery.md) | 原账号找回、主动改密、退出其他设备 | 6 | 12 |
| [02 申请进度与队长审批](prd-02-applications.md) | 申请卡片、队长先聊再审、待审转候补 | 7 | 15 |
| [03 招募分享与认证后继续加入](prd-03-share-and-resume.md) | 链接、文案、二维码海报及跨设备找回原队 | 6 | 12 |
| [04 邮件提醒与通知偏好](prd-04-email-notifications.md) | 分类开关、合并发送、过期取消、失败处理 | 6 | 13 |
| [05 私聊举报、拉黑与免打扰](prd-05-chat-controls.md) | 陌生人权限、聊天举证、后台处理、黑名单 | 7 | 15 |
| [06 组队名片与定向邀请](prd-06-member-invitations.md) | 名片自愿开放、筛选队友、邀请后直接入队 | 7 | 15 |
| [07 收藏与招募订阅](prd-07-favorites-and-subscriptions.md) | 收藏、搜索无结果时订阅、空位提醒 | 6 | 13 |
| [09 候补与空位确认](prd-09-waitlist.md) | 按顺序补位、队长挑选、超时和并发占位 | 7 | 15 |
| [10 活动日程、出席与请假](prd-10-activity-calendar.md) | 按周重复、冲突、出席、请假、日历导出 | 8 | 15 |
| [11 招募模板与再次发布](prd-11-recruitment-templates.md) | 从历史或模板预填，检查后创建独立队伍 | 6 | 13 |
| **合计** | **每份最后一条均为自动化端到端测试故事** | **66** | **138** |

用户故事和功能需求在模块内分别编号。反馈时可写「09 / US-005」或「10 / FR-3」。同一需求的前端、后端和测试可通过下方两仓库的配对提交追溯。

## 已确认的产品决定

| 事项 | 决定 |
| --- | --- |
| 名片范围 | 默认关闭。主动开启时默认本校已认证学生可见，可选同城已认证学生。 |
| 队长定向邀请 | 队长发出即表示同意。学生接受时重新核实资格及名额，满足条件直接入队，审批型队伍也无需二次审批。 |
| 业务邮件 | 认证结果、入队结果、活动取消或改期默认开启。其他业务邮件按需订阅。 |
| 候补规则 | 直接加入型按登记顺序限时确认。审批型由队长挑选，再由被选的学生确认。 |
| 周期活动 | 支持按周重复。只有文字的历史时间保留原说明，列为待定，队长补全后才安排提醒。 |

## 未单独指定的默认值

开发采用以下默认值。完整细节见各模块末节。

| 涉及模块 | 建议值 | 影响 |
| --- | --- | --- |
| 01、02 | 改密后所有学生设备重登。审核型申请留言必填，满 24 小时可提醒一次 | 保留现有服务端留言要求，统一前端提示 |
| 03、04 | 待继续招募保留 14 天，最多 10 条。新申请合并 15 分钟，未读私聊等 30 分钟 | 学生等待审核期间可换设备继续，减少重复邮件 |
| 05 | 单次举报最多选 10 条消息，独立证据在结案 30 天后清理 | 影响运营复核范围和证据保留 |
| 06、09 | 名片 30 天，普通邀请最长 48 小时且不保留名额。候补邀约最多保留 30 分钟。两类邀约都不晚于招募截止 | 普通邀请有可能在本人确认前满员 |
| 07 | 收藏默认开站内提醒，截止前 24 小时提示，同队名额变化一天最多一次 | 邮件仍需主动订阅 |
| 10 | 每周一次，最多 26 场。开始前 24 小时与 2 小时站内提醒。请假只影响单场 | 请一次假不会丢掉后续场次的名额 |
| 11 | 每人最多 20 个模板。再发默认本校，平台外人数归零，联系方式和日期重新填写 | 原成员、图片和私聊不会带入新队伍 |

## 操作入口与实现

各行按开发顺序排列。点击左栏查看自动化用例。路径中的 `:id` 代表有权访问的招募、会话或工单编号。

| 测试 | 入口 | 学生端或后台 | Go 服务 |
| --- | --- | --- | --- |
| [01](../../tests/e2e/01-accounts.spec.mjs) | 登录页与 `/me/settings` | [账号找回](../../src/features/account/PasswordDialog.tsx) | [账号安全](../../../csu-teamup/internal/modules/account/application/password.go) |
| [04](../../tests/e2e/04-mail.spec.mjs) | `/me/settings` 的通知偏好 | [邮件设置](../../src/features/account/NotificationSettings.tsx) | [合并与投递](../../../csu-teamup/internal/modules/notification/application/mail.go) |
| [05](../../tests/e2e/05-chat.spec.mjs) | `/messages/:id` 和 `/admin/reports/:id` | [会话操作](../../src/features/chat/ChatActions.tsx) | [可联系范围](../../../csu-teamup/internal/modules/chat/application/controls.go) · [证据](../../../csu-teamup/internal/modules/governance/application/evidence.go) |
| [02](../../tests/e2e/02-applications.spec.mjs) | `/me/applications` 和 `/recruitments/:id/applications` | [队长审批](../../src/features/recruitment/ReviewApplications.tsx) | [申请进度](../../../csu-teamup/internal/modules/recruitment/application/application_progress.go) · [成员](../../../csu-teamup/internal/modules/recruitment/application/members.go) |
| [03](../../tests/e2e/03-share.spec.mjs) | 招募详情的分享入口与 `/me/verification` | [分享面板](../../src/features/recruitment/SharePanel.tsx) | [分享权限与意向](../../../csu-teamup/internal/modules/recruitment/application/share.go) |
| [11](../../tests/e2e/11-templates.spec.mjs) | `/me/owned` 再次发布及 `/me/templates` | [个人模板](../../src/features/publish/Templates.tsx) | [字段复用](../../../csu-teamup/internal/modules/recruitment/application/templates.go) |
| [06](../../tests/e2e/06-invitations.spec.mjs) | `/me/card`、发现页的找队友和 `/me/invitations` | [名片和邀请](../../src/features/cards) | [名片](../../../csu-teamup/internal/modules/recruitment/application/cards.go) · [邀请](../../../csu-teamup/internal/modules/recruitment/application/invitations.go) |
| [09](../../tests/e2e/09-waitlist.spec.mjs) | `/me/applications?tab=waitlist` 和 `/recruitments/:id/waitlist` | [候补操作](../../src/features/waitlist/Waitlist.tsx) | [候补登记](../../../csu-teamup/internal/modules/recruitment/application/waitlist.go) · [补位](../../../csu-teamup/internal/modules/recruitment/application/waitlist_queue.go) |
| [07](../../tests/e2e/07-following.spec.mjs) | 发现页、`/me/favorites` 与 `/me/subscriptions` | [收藏与订阅](../../src/features/following) | [空位提醒](../../../csu-teamup/internal/modules/recruitment/application/favorites.go) · [匹配](../../../csu-teamup/internal/modules/recruitment/application/subscriptions.go) |
| [10](../../tests/e2e/10-calendar.spec.mjs) | `/me/calendar`、活动详情及发布页 | [日程和冲突](../../src/features/calendar) | [场次](../../../csu-teamup/internal/modules/recruitment/application/calendar.go) · [提醒](../../../csu-teamup/internal/modules/recruitment/application/calendar_reminders.go) |
| [周报](../../tests/e2e/weekly.spec.mjs) | `/admin` 的工作概览 | [周报](../../src/features/admin/Weekly.tsx) | [统计周期](../../../csu-teamup/internal/modules/governance/application/weekly.go) · [口径](../../../csu-teamup/internal/modules/governance/application/weekly_queries.go) |

## 跨模块验收

以下场景用于发现单独验收某一模块时容易遗漏的行为。时间均按北京时间计算。

| 场景 | 应看到的结果 | 相关模块 |
| --- | --- | --- |
| 从本校海报进入，隔天在另一台设备完成认证 | 认证前隐藏受限详情。认证通过后找到原招募，学生自行确认报名 | 01、03、04 |
| 队长保留一条申请，随后学生同意转候补 | 保留不占名额。转候补后原申请不再计入待办，候补登记仅一条 | 02、09 |
| 队长转让队伍后打开旧的审批链接 | 原队长无法再审批，新队长可处理未决申请，前任的私聊不交给新队长，旧邀请失效 | 02、05、06、09 |
| 学生从旧邀请进入确认页时，已通过其他途径入队 | 普通邀请不预留，确认时读取真实可分配人数。若已是成员，返回原结果，不重复入队 | 02、06、09 |
| 满员队伍退出一人，席位正由候补者确认 | 审批、普通邀请和直接加入均不能占用该席。收藏者不会误收重新开放提醒 | 02、06、07、09 |
| 队内两人之间发生拉黑后，队长取消了明天的活动 | 新私聊及主动邀约停止，队伍关系保留，取消通知仍按业务偏好送达 | 04、05、10 |
| 周三自习只请假一次，下周又改期 | 本周不发开场提醒、不释放名额。下周作废旧提醒，成员按新时间重新确认 | 04、09、10 |
| 从旧球局再次发布 | 旧队伍、旧成员和日程保持原样。新招募可命中订阅，不沿用原队伍的联系人 | 03、07、10、11 |

**统一的名额计算**为队伍总容量减去平台内成员人数（含队长）、平台外已确认人数和有效的候补保留数。所有入队操作以服务端最终判定为准。已读代表看过消息，只有实际处理或过期才结束待办。

## 开发次序与版本

1. 先完成 01、04、05 的账号管理、邮件偏好和私聊限制，给后续提醒和沟通提供共同规则。
2. 完成 02、03、11 的申请、分享回访和重复发布。先验收普通报名，留出候补与日程接入点。
3. 一起验收 06、09 的普通邀请与候补保留，再让 07 的空位提醒读取同一名额口径。
4. 完成 10 的每周日程，让 02、06、09 在确认前提示时间冲突，更新 07 的时间筛选，再逐一验证跨模块场景。

后端从 `83978da` 起，前端从 `2418f81` 起，两端均以 `v0.2.0` 为基线。每行给出对应的累计提交。可使用 `git show <提交号>` 查看本模块变更。不要把产品版本号与数据库迁移版本混用。

| 阶段 | 模块 | 后端提交 | 前端提交 | 数据库版本 |
| --- | --- | --- | --- | --- |
| 一 | 01 账号找回与安全 | `45d63d2` | `07a5e7e` | 4 |
| 一 | 04 邮件偏好与提醒 | `f2e04f1` | `c5720c3` | 5 |
| 一 | 05 私聊与举报 | `4a28b3c` | `ce1d8b6` | 6 |
| 二 | 02 申请进度与审批 | `5895a7e` | `9f86056` | 7 |
| 验收 | 首批流程与浏览器夹具 | `ec44bdd` | `03688ac` | 7 |
| 二 | 03 分享与认证后回访 | `d2615ed` | `4a36ad9` | 8 |
| 二 | 11 招募模板与再次发布 | `2d1def5` | `df0dbc3` | 9 |
| 三 | 06 组队名片与定向邀请 | `eff1940` | `d1a4832` | 10 |
| 三 | 09 候补与限时确认 | `54c58c3` | `1a73193` | 11 |
| 三 | 07 收藏与招募订阅 | `ccc2424` | `0753e16` | 12 |
| 四 | 10 每周日程与出席 | `f692ac9` | `97e2b54` | 13 |
| 配套 | 组队周报、交互修复和跨模块回归 | `cd09585` | `4afc41c` | 14 |
| 复核 | 快速离页统计与私聊断网保护 | `cd09585` | `a29b698` | 14 |
| 复核 | 私聊重连权限复核与离线发件箱 | `cd09585` | `8c09507` | 14 |
| 验收 | 双设备同时审批最后一席（仅测试） | `cd09585` | `3fe6c53` | 14 |

## 版本核对

- 前端功能提交为 `8c095071d10a4cf95b06a9eff85a5dd8a52b0b90`。配套后端提交为 `cd0958520e258dd99f49b7efad8a36feafda2374`。前端 `3fe6c53d19a2e2fb974b8710a79b71b273dff2ea` 只加强了审批测试，后续纯文档提交沿用这组配对。
- [backend-revision](../../tests/e2e/backend-revision) 提供完整后端提交号。配对工作流默认读取此文件，后端实现有变化时应同时核对它。
- [前端功能目录](../../src/features) · [后端模块目录](../../../csu-teamup/internal/modules) · [迁移与恢复](../../../csu-teamup/docs/operations.md) · [接口与统计](../../../csu-teamup/docs/api.md)
- 真实服务联调、Git 远端发布、生产数据迁移和手机真机验收均单独记录。浏览器测试仅使用独立的测试服务。

## 配对验收结果

2026 年 12 月 15 日在隔离环境验收了上表最后一组配对提交。

| 检查 | 结果 |
| --- | --- |
| 需求基线 | 逐份对照 10 份原始评审稿，66 个故事标题和 138 条功能需求均与原稿一致。保留未单独指定的默认值清单 |
| 版本顺序 | 逐一从 Git 导出 15 个前端提交并按各自锁文件构建，全部通过。功能提交与仅加强审批测试的后续提交各有 57 个生产文件，SHA-256 逐项相同 |
| 数据库 | 从第 4 版备份开始，按 12 个后端提交执行迁移至第 14 版。各步核对 8 类业务记录的数量和主键，另做直接升级、重复迁移及备份恢复 |
| 单元与集成 | 前端 8 项、TypeScript、ESLint 和 Vite 构建通过。Go 38 项通过，另打乱顺序执行 3 次。Go 静态检查、模块校验及学生和管理端联调通过 |
| 浏览器 | [配对回归](../../tests/e2e/README.md)覆盖 36 个用例。按文件独立运行 36 次，整组连续运行 72 次，108 / 108 通过。没有自动重试 |
| 末席审批 | 双设备加载同一批申请后同时放行审批请求，另复跑 5 次。每次仅一人成功、另一人收到满员提示，有效成员和结果通知都只增加一条 |
| 私聊重连 | 模拟离线期间被拉黑和首次恢复联网时查询失败，两种情况分别复跑 5 次。禁止发送时删除待发项，仍可发送时原消息只入库一次 |

前端采用本机 Chrome 桌面和手机视口，服务端连接独立的 PostgreSQL 和 Redis。短信、邮件和对象存储使用测试服务。浏览器预览中的 WebSocket 代理记录了断连日志。核对了连接的上下文及测试结果，最终配对提交上未出现失败用例。真实网关、手机真机和目标环境的数据迁移尚未验收。此次只运行本地检查，未触发远端工作流或部署。
