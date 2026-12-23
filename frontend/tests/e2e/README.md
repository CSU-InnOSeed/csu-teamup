# 麓伴浏览器回归

Playwright 启动前端生产预览，逐例启动 Go 测试二进制。测试要求两个仓库位于同一父目录，或由 `TEAMUP_BACKEND_DIR` 指向对应后端目录。请使用支持项目版本的 Node.js、Go、Chrome 或 Chromium，以及独立的本地 PostgreSQL 与 Redis。测试只接受回环地址，数据库角色需要在这台测试实例上创建和删除临时数据库的权限。

## 运行方法

在前端目录执行以下命令，连接信息用本机测试实例的值替换。已安装 Chromium 时也可以把 `TEAMUP_CHROME` 设置为浏览器可执行文件的绝对路径。

```powershell
npm ci
npx playwright install chromium
npm run build
$env:TEAMUP_E2E_POSTGRES = 'postgresql://test_user:test_password@127.0.0.1:5432/postgres?sslmode=disable'
$env:TEAMUP_E2E_REDIS = 'redis://127.0.0.1:6379/15'
npm run test:e2e -- 02-applications
npm run test:e2e -- --repeat-each=2
```

默认预览端口为 25931，API 端口为 28910。需调整时设置 `TEAMUP_E2E_PORT` 和 `TEAMUP_E2E_API_PORT`。默认结果目录为 `test-results`，可用 `TEAMUP_E2E_OUTPUT` 指向独立测试目录。该目录仅用于本次 Playwright 输出，每次执行会自动重建。

每次用例由夹具创建随机名称的 `teamup_e2e_` 数据库并执行实际迁移。Redis 读写带有相同随机前缀。文件和邮件只保存在测试进程内。浏览器与 API 关闭后，夹具删除当次创建的数据库和缓存键。失败时保留本地截图和跟踪文件。跟踪文件含测试账号的登录请求和响应，勿公开发布。

## 配对与整体验收

[backend-revision](backend-revision) 记录配套后端完整的 Git 提交号。使用该版之前，在前端根目录执行以下命令核对本地检出的后端。在同级目录以外时，把命令中的路径换为 `TEAMUP_BACKEND_DIR` 的值。

```powershell
Get-Content -LiteralPath tests/e2e/backend-revision
git -C ../csu-teamup rev-parse HEAD
npm test
npm run lint
npm run build
npm run test:e2e:ci
```

`test:e2e:ci` 先按文件独立运行各模块和跨模块周报，再将整组测试连续执行两次。测试运行时使用同一个预览端口，单进程串行，失败即返回非零退出码，未配置自动重试。`npm run test:e2e` 只跑一次全量。可设置 `TEAMUP_E2E_SCREENS` 将关键步骤截图保存到独立目录，用于核对桌面和手机视口，建议与失败跟踪目录分开。测试数据为本地生成的虚拟账号和队伍。

[配对工作流](../../.github/workflows/teamup-regression.yml) 仅手动触发。先确认配套后端提交可在远端读取。默认从版本文件读取，临时核对其他版本可传 40 位小写十六进制的 `backend_sha`。私有跨仓库检出需要将只读凭据配置到 `TEAMUP_BACKEND_READ_TOKEN`。工作流在独立 PostgreSQL 和 Redis 服务上运行，不连接开发数据库，也不创建标签或部署。

## 用例索引

单独复跑本轮 P0、P1 功能时，先完成上面的本地构建与环境配置。以下命令使用相同的隔离夹具。

```powershell
npm run test:e2e -- a1-changes a2-informed a3-location b1-discovery b2-search b2-role-search b3-actions b4-contact b5-roles
```

| 后缀为 `.spec.mjs` | 覆盖场景 |
| --- | --- |
| [A1](a1-changes.spec.mjs) | 扩招、改费、旧预览、拉黑与申请、成员差异通知 |
| [A2](a2-informed.spec.mjs) | 条件与冲突确认、并发接受、末席争用、权限失效 |
| [A3](a3-location.spec.mjs) | 单场和后续换馆、请假、批量集合说明、提醒与导出 |
| [B1](b1-discovery.spec.mjs) | 认证示意、保留条件、跨设备继续搜索 |
| [B2](b2-search.spec.mjs) · [竞赛搜索](b2-role-search.spec.mjs) | 多词、跨场次、标签与冲突筛选、时间待定分组、三页排序、旧版订阅、失效条件和结构化角色 |
| [B3](b3-actions.spec.mjs) | 截止顺序、21 人分页、已读独立、邮件重试、到期与跨设备处理 |
| [B4](b4-contact.spec.mjs) | 发布默认值、仅站内、旧二维码、转让、私聊与跨设备更新 |
| [B5](b5-roles.spec.mjs) | 角色缺口、审批和候补竞争、调剂同意、角色变更、注销和历史数据清理 |
| [01-accounts](01-accounts.spec.mjs) | 从原队找回、双设备、改密、过期验证码 |
| [04-mail](04-mail.spec.mjs) | 订阅、合并、撤回、临时故障、换绑、免打扰与私聊未读 |
| [05-chat](05-chat.spec.mjs) | 静音、选择证据、权限、结案清理、双向拉黑、联网后权限复核、离线发件箱与部分失败 |
| [02-applications](02-applications.spec.mjs) | 保留与催办、审批竞争、移交后的私聊和申请隔离 |
| [03-share](03-share.spec.mjs) | 解析实际海报、认证跨设备回访、下架和过期 |
| [11-templates](11-templates.spec.mjs) | 字段清理、历史与模板、草稿、幂等、分类停用和版本冲突 |
| [06-invitations](06-invitations.spec.mjs) | 可见范围、直接入队、末席、关闭、撤回与过期 |
| [09-waitlist](09-waitlist.spec.mjs) | 顺序补位、挑选、保留竞争、转让与取消 |
| [07-following](07-following.spec.mjs) | 零结果、订阅去重、跨设备、暂停、失效与发送前复核 |
| [10-calendar](10-calendar.spec.mjs) | 周次、跨时区、冲突、出席、请假、改期和日历文件 |
| [weekly](weekly.spec.mjs) | 周界、零样本、空位口径、数据隔离、统计写入延迟与整页跳转 |

两条重连用例同时检查网页、IndexedDB 中的待发数、发出的请求和数据库记录。对方在离线期间拉黑时，恢复联网应禁用输入并移除待发项，解除后也不能补发。对方仍可联系时，测试主动中断第一次权限查询，只有后续查询成功后才应发送原消息，刷新页面后仍只有一条记录。
