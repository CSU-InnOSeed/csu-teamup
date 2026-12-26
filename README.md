# 麓伴 · 校园组队平台

本仓库维护 Go 服务和 [学生端](frontend/README.md)。自 v3.0.0 起，[运营后台](https://github.com/CSU-InnOSeed/csu-teamup-frontend) 独立构建。学生 API `/api/v1/` 与管理 API `/admin/api/v1/` 继续由同一个 Go 进程提供，业务模块位于 `internal/modules`。首次切换请阅读[双站部署和回退](docs/operations.md)。

| 模块 | 业务范围 |
| --- | --- |
| `account` | 学生账号、邮箱验证注册、用户名/邮箱密码登录、个人资料、邮箱与手机号绑定、令牌会话和管理员 RBAC |
| `campus` | 校园认证与复核、期满回收、学校与分类字典 |
| `recruitment` | 发现、招募与草稿、申请加入、成员、负责人转让和联系方式 |
| `asset` | 上传、附件绑定、受控文件读取和清理 |
| `notification` | 站内通知、未读数和待办 |
| `governance` | 用户反馈与回复、举报、申诉、运营策略、审计与指标 |
| `chat` | 招募一对一站内私聊、消息持久化、已读游标、未读数和 WebSocket 推送 |

模块内部的 `domain` 定义业务模型与规则，`application` 编排用例，`infrastructure` 保存该模块的数据库迁移、查询或外部适配，`interfaces/http` 注册该模块的接口。入口 `cmd/teamup` 调用 `internal/bootstrap` 手工装配，配置、数据库连接、Redis 和通用 HTTP 组件位于 `internal/platform`。

跨模块用例通过调用方定义的小接口协作。招募变更、通知写入、附件绑定和注销清理需要一起提交时，会传入同一个 PostgreSQL 事务。通知待办和运营统计通过同库只读查询生成。

## 组队功能

本轮覆盖账号管理、邮件偏好、私聊治理、申请审批、分享回访、模板复用、组队名片与邀约、候补、收藏订阅、日程与出席。当前数据库迁移至第 24 版。早期功能顺序和验证说明见[版本记录](docs/iteration-2026-12.md)，变更前请阅读[运行与恢复](docs/operations.md)。

## 私聊

双方未拉黑且对方允许陌生人私聊时，学生可在申请前联系队长。关闭后按同队和有效申请关系判断。消息持久化在 PostgreSQL 的 `chat_conversations`、`chat_participants` 和 `chat_messages`，未读数由每个用户自己的已读游标实时计算；同一招募下每对账号只有一条会话，`client_id` 让断线重试保持幂等。实时推送使用一次性的 WebSocket ticket，消息仍以 PostgreSQL 和 REST 同步为准；多实例部署时连接只存在于当前进程，客户端应按 `after_id` 兜底同步。接口、权限、WebSocket 事件以及 Dexie.js + 内存缓存的前端参考实现见 [私聊文档](docs/chat.md)，接口速查见 [后端接口](docs/api.md)。

## Docker Compose 测试环境

在仓库根目录执行以下命令，构建并启动后端、PostgreSQL、Redis、S3 兼容对象存储和测试短信网关。对象存储自动创建 `teamup-private` 私有桶，后端启动时自动迁移数据库。

```bash
docker compose up --build --wait
curl -f http://127.0.0.1:8080/readyz
```

后端默认通过本机 `127.0.0.1:8080` 访问。若端口已被占用，可在 `compose.yaml` 的 `teamup.ports` 中修改宿主机端口。测试学生注册时，Compose 配置使用 `mail.mode: log`，请求注册验证码后运行 `docker compose logs --tail=30 teamup`，按 `challenge_id` 查找 `verification email` 日志中的验证码。注册时设置用户名和密码，之后使用用户名或邮箱加密码登录。绑定和换绑手机号均无需验证码，换绑成功后需要重新登录。测试管理端时，首次启动后执行下列命令，按提示设置管理员密码。

```bash
docker compose exec teamup /usr/local/bin/teamup -config /app/config.yaml -bootstrap-admin admin
```

`docker compose down` 停止环境并保留数据，`docker compose down -v` 同时清除测试数据库、Redis 数据和上传文件。内置凭据和验证码日志仅用于本机测试。

## 本机启动

准备 Go 1.26、PostgreSQL、Redis、私有 MinIO/S3 桶、能接收下列请求的短信网关，以及可发送验证码邮件的 SMTP 账号。创建一个空 PostgreSQL 数据库，再复制配置。

```bash
cp config.example.yaml config.yaml
chmod 600 config.yaml
openssl rand -hex 32
openssl rand -base64 32
```

用上面两条命令生成的值分别填写 `jwt_secret` 和 `data_key`，并在同一文件中填写 `postgres_dsn`、`redis_url`、`sms.token`、`mail` 和 S3 凭据。已有部署应将现有密钥原样迁入 YAML。配置完成后启动服务。

```bash
go run ./cmd/teamup -bootstrap-admin admin
go run ./cmd/teamup
```

保存 JWT 密钥和数据加密密钥以供重启使用。丢失数据密钥后，已保存的认证材料字段、联系值和草稿无法解密。生产环境使用限制访问的配置文件和 TLS，分别配置 H5 和后台的 CORS 源，按实际入口填写可信代理。多实例需为每个实例配置不同的 `snowflake_node`。校园认证默认有效 12 个月，短信和业务时限默认采用 PRD 基线。

引导管理员从终端安全输入初始密码，只在空管理员表时生效。初始账号拥有 `SYSTEM` 角色，首次登录通过 `POST /admin/api/v1/auth/password` 修改密码并重新登录。用后台角色接口给运营账号分别授予 `VERIFIER`、`MODERATOR`、`USER_ADMIN` 等所需角色；`SYSTEM` 自身没有证件或联系方式读取权限。先录入城市，再录入学校和校区。竞赛、运动、游戏、学习、其他五个分类随迁移初始化。竞赛默认展示队伍招人，查询个人求组队帖使用 category=COMPETITION&seeking=true。省略分类时混合展示。

服务启动时自动迁移，可通过 `go run ./cmd/teamup -migrate` 单独迁移。健康检查使用 `/healthz` 和 `/readyz`，后者检查 PostgreSQL 与 Redis。

## 依赖接入

**邮箱**通过 `mail` 配置发送注册验证、绑定换绑和账号安全验证码，也用于密码变更回执及学生订阅的业务通知。请将 `website` 设为学生端对外地址，邮件中的站内链接和日历导出会使用它。生产环境使用 `mode: smtp`，填写 `host`、`port`、`username`、`password`、`from`；465 端口默认隐式 TLS，587 端口默认 STARTTLS，也可用 `tls: ssl|starttls|none` 显式指定。仅在本机开发时可使用 `mode: log`，验证码会写入服务日志，禁止用于生产。

**短信**通过 `sms.url` 指定服务端 HTTP 网关，可直接接入符合此契约的自有网关。使用 HTTPS 和 Bearer 凭据。网关收到请求并成功提交给短信供应商后返回 2xx，失败返回非 2xx。建议网关以 `challenge_id` 去重，并确保日志不收集验证码。当前项目仓库未提供运营短信供应商或模板，因此需部署接收该契约的适配端后发送真实短信。

```http
POST /send
Authorization: Bearer <sms.token>
Content-Type: application/json

{"phone":"+8613800000000","purpose":"deletion","challenge_id":"<challenge>","code":"123456"}
```

**存储**使用私有 S3 桶，服务以 AWS SigV4 签名执行对象的 PUT、GET、DELETE。MinIO 可以用 Docker 单独部署并创建私有桶，配置 path-style 寻址；云 S3 可改为虚拟主机寻址，临时凭据可附带 `s3.session_token`。用于本服务的凭据仅需访问该桶的 `teamup/assets/` 前缀。浏览器使用服务的文件读取接口，证件审核预览会加审核人和时间水印。

**观测**使用结构化 slog 记录请求路由、结果、耗时和 trace ID，关闭敏感请求内容记录。在 YAML 中设置 `trace.enabled: true`、填写完整的 `trace.endpoint`（通常以 `/v1/traces` 结尾）及所需的 `trace.headers` 后可向 Collector 导出请求、外部依赖和后台维护的 trace。后台概览及清理任务接口可查看处理积压、待注销和清理失败。

### 校园认证审核邮件

系统管理员可在「运营配置 → 校园认证审核邮件」即时切换提醒，独立于下方表单保存。数据库迁移 24 初始化为开启。关闭后不再为新申请创建审核邮件，待发送及待重试任务会跳过，已开始投递的邮件可能仍会送达。再次开启只处理新申请。验证码、申请人审核结果和其他通知不受影响。

在后端运行配置的顶层设置 `verification_reviewers`，例如 `verification_reviewers: [reviewer@example.org]`。省略或设为 `[]` 时关闭。真实地址只写入部署配置。确认 `mail.mode` 为 `smtp`。双域名部署将 `admin_website` 设为管理站根地址，例如 `https://ops.example.org`，不要附加 `/admin`。审核链接会自动拼接 `/admin/verification-requests/:id`。省略该项时沿用 `website`。普通通知和日历仍使用学生站。配置在启动时读取，回退到不识别新字段的程序时需同时恢复配置。

每份成功提交的新申请按收件地址分别入队，地址大小写不影响去重。每分钟运行的邮件任务负责投递，临时失败沿用队列重试规则。收件人被移除后，尚未发送的任务会跳过。提醒包含申请编号、北京时间及审核链接，无证件和申请人资料。收件人仍需相应后台权限。可按 `mail_tasks.kind = 'VERIFICATION_REVIEW'` 查看投递状态。

### QQ 群审核提醒

可用现有 QQ 管理群接收校园认证提醒。部署新版本后保留原有邮件设置，系统管理员完成群内测试并核对确认码后才切换。详见[接入、验证与回退步骤](docs/qq-review.md)。

## Docker

需要从 Amazon ECR Public 获取基础镜像时，可在后端仓库根目录使用 [deploy/Dockerfile.prod](deploy/Dockerfile.prod)。该文件优先通过 goproxy.cn 下载 Go 模块，将编译并发限制为 2。运行时仍需单独挂载配置文件。

```bash
docker build --pull=false -f deploy/Dockerfile.prod -t "lumate-api:$(git rev-parse --short HEAD)" .
```

使用默认 Dockerfile 构建和运行：

```bash
docker build -t csu-teamup .
docker run --rm -p 8080:8080 \
  --mount type=bind,source="$PWD/config.yaml",target=/app/config.yaml,readonly csu-teamup
```

镜像只运行应用。挂载的配置文件应允许容器内的 `teamup` 用户读取。容器连接宿主机 PostgreSQL、Redis 和 MinIO 时，应配置容器能够访问的宿主地址，Docker Desktop 可使用 `host.docker.internal`。可在镜像命令末尾传 `-config /app/config.yaml -migrate` 单独迁移，或使用交互终端运行 `-config /app/config.yaml -bootstrap-admin admin`。

## 验证与交付

向 `main` 提交 PR 时，[主仓 CI](.github/workflows/ci.yml) 并行检查 Go、学生端和 API 镜像构建。Go 与学生端通过后，使用独立管理端做快速联调。推送到 `main` 时执行一次完整回归。镜像仅在测试机上构建，不推送镜像或部署服务。

要复核一组指定版本，请从 [Actions 的三端配对验收](https://github.com/CSU-InnOSeed/csu-teamup/actions/workflows/teamup-regression.yml) 手动运行。可以分别选定 Go、学生端和管理端的提交，运行摘要会列出实际使用的三个提交号。详见[验收范围和失败排查](docs/ci.md)。

正式更新请参考[生产环境发布](docs/production-deployment.md)。主仓统一提供计划、审批后预检、按组件发布、版本核验和回滚。日常推送和打标签不会部署。首次接入见[配置说明](docs/production-setup.md)，异常时先看[恢复手册](docs/production-recovery.md)。

```bash
go test ./...
go vet ./...
bash scripts/test-integration.sh
postman collection run postman/collections/teamup-smoke
```

集成脚本需要 PostgreSQL 工具、Redis、Go 和 race detector 所需编译工具链。脚本使用临时数据库与 Redis 套接字，调用真实 Gin 路由，用本地 HTTP 服务模拟短信和 S3，再将 PostgreSQL 备份恢复到另一个空数据库。Postman 冒烟集合默认读取本机 8080 上正在运行的服务。

- [后端接口和请求样例](docs/api.md)
- [备份恢复和上线检查](docs/operations.md)
