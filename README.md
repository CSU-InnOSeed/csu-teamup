# 校园找队友后端

后端以一个 Go 进程部署，业务模块位于 `internal/modules`。

| 模块 | 业务范围 |
| --- | --- |
| `account` | 学生账号、个人资料、短信登录、令牌会话和管理员 RBAC |
| `campus` | 校园认证与复核、期满回收、学校与分类字典 |
| `recruitment` | 发现、招募与草稿、申请加入、成员、负责人转让和联系方式 |
| `asset` | 上传、附件绑定、受控文件读取和清理 |
| `notification` | 站内通知、未读数和待办 |
| `governance` | 举报、申诉、运营策略、审计与指标 |

模块内部的 `domain` 定义业务模型与规则，`application` 编排用例，`infrastructure` 保存该模块的数据库迁移、查询或外部适配，`interfaces/http` 注册该模块的接口。入口 `cmd/teamup` 调用 `internal/bootstrap` 手工装配，配置、数据库连接、Redis 和通用 HTTP 组件位于 `internal/platform`。

跨模块用例通过调用方定义的小接口协作。招募变更、通知写入、附件绑定和注销清理需要一起提交时，会传入同一个 PostgreSQL 事务。通知待办和运营统计通过同库只读查询生成。

## 本机启动

准备 Go 1.26、PostgreSQL、Redis、私有 MinIO/S3 桶，以及能接收下列请求的短信网关。创建一个空 PostgreSQL 数据库，再复制配置。

```bash
cp config.example.yaml config.yaml
export TEAMUP_POSTGRES_DSN='postgres://teamup:YOUR_PASSWORD@localhost:5432/teamup?sslmode=disable'
export TEAMUP_REDIS_URL='redis://localhost:6379/0'
export TEAMUP_JWT_SECRET="$(openssl rand -hex 32)"
export TEAMUP_DATA_KEY="$(openssl rand -base64 32)"
export TEAMUP_SMS_TOKEN='YOUR_SMS_GATEWAY_TOKEN'
export TEAMUP_S3_ACCESS_KEY='YOUR_S3_ACCESS_KEY'
export TEAMUP_S3_SECRET_KEY='YOUR_S3_SECRET_KEY'
go run ./cmd/teamup -bootstrap-admin admin
go run ./cmd/teamup
```

保存 JWT 密钥和数据加密密钥以供重启使用。丢失数据密钥后，已保存的认证材料字段、联系值和草稿无法解密。生产环境通过秘密管理系统注入这些环境变量，使用 TLS，分别配置 H5 和后台的 CORS 源，按实际入口填写可信代理。多实例需为每个实例配置不同的 `snowflake_node`。校园认证默认有效 12 个月，短信和业务时限默认采用 PRD 基线。

引导管理员从终端安全输入初始密码，只在空管理员表时生效。初始账号拥有 `SYSTEM` 角色，首次登录通过 `POST /admin/api/v1/auth/password` 修改密码并重新登录。用后台角色接口给运营账号分别授予 `VERIFIER`、`MODERATOR`、`USER_ADMIN` 等所需角色；`SYSTEM` 自身没有证件或联系方式读取权限。先录入城市，再录入学校和校区。六个分类随迁移初始化。

服务启动时自动迁移，可通过 `go run ./cmd/teamup -migrate` 单独迁移。健康检查使用 `/healthz` 和 `/readyz`，后者检查 PostgreSQL 与 Redis。

## 依赖接入

**短信**通过 `sms.url` 指定服务端 HTTP 网关，可直接接入符合此契约的自有网关。使用 HTTPS 和 Bearer 凭据。网关收到请求并成功提交给短信供应商后返回 2xx，失败返回非 2xx。建议网关以 `challenge_id` 去重，并确保日志不收集验证码。当前项目仓库未提供运营短信供应商或模板，因此需部署接收该契约的适配端后发送真实短信。

```http
POST /send
Authorization: Bearer <TEAMUP_SMS_TOKEN>
Content-Type: application/json

{"phone":"+8613800000000","purpose":"login","challenge_id":"<challenge>","code":"123456"}
```

**存储**使用私有 S3 桶，服务以 AWS SigV4 签名执行对象的 PUT、GET、DELETE。MinIO 可以用 Docker 单独部署并创建私有桶，配置 path-style 寻址；云 S3 可改为虚拟主机寻址，临时凭据可附带 `TEAMUP_S3_SESSION_TOKEN`。用于本服务的凭据仅需访问该桶的 `teamup/assets/` 前缀。浏览器使用服务的文件读取接口，证件审核预览会加审核人和时间水印。

**观测**使用结构化 slog 记录请求路由、结果、耗时和 trace ID，关闭敏感请求内容记录。启用 YAML 的 `trace` 并配置 OTLP HTTP 环境变量后可向 Collector 导出请求、外部依赖和后台维护的 trace。后台概览及清理任务接口可查看处理积压、待注销和清理失败。

## Docker

```bash
docker build -t csu-teamup .
docker run --rm -p 8080:8080 --env-file /secure/teamup.env \
  --mount type=bind,source="$PWD/config.yaml",target=/app/config.yaml,readonly csu-teamup
```

镜像只运行应用。容器连接宿主机 PostgreSQL、Redis 和 MinIO 时，应配置容器能够访问的宿主地址，Docker Desktop 可使用 `host.docker.internal`。可在镜像命令末尾传 `-config /app/config.yaml -migrate` 单独迁移，或使用交互终端运行 `-config /app/config.yaml -bootstrap-admin admin`。

## 验证与交付

```bash
go test ./...
go vet ./...
bash scripts/test-integration.sh
postman collection run postman/collections/teamup-smoke
```

集成脚本需要 PostgreSQL 工具、Redis、Go 和 race detector 所需编译工具链。脚本使用临时数据库与 Redis 套接字，调用真实 Gin 路由，用本地 HTTP 服务模拟短信和 S3，再将 PostgreSQL 备份恢复到另一个空数据库。Postman 冒烟集合默认读取本机 8080 上正在运行的服务。

- [后端接口和请求样例](docs/api.md)
- [备份恢复和上线检查](docs/operations.md)
