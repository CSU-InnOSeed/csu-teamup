# 麓伴生产核验和恢复

## 先确定实际状态

1. 停止提交新的发布。中途失去 SSH 连接、Actions 取消或制品上传失败，都不能证明服务器执行失败。正在切换时不要强制终止进程或清除文件锁。
2. 从主仓 `main` 运行[生产环境版本核验](https://github.com/CSU-InnOSeed/csu-teamup/actions/workflows/production-status.yml)，批准只读检查。若 GitHub 不可用，在腾讯云 WebShell 使用 `ubuntu` 执行下面的受限查询。
3. 核对提交、运行容器镜像 ID、两站文件和数据库结构版本。服务仍在启动时等待现有进程结束。不要只凭网站 HTTP 200 判断版本。

```bash
printf '%s\n' '{"mode":"status","id":"r1"}' |
  sudo -u lumate-deploy -- sudo -n /usr/local/sbin/lumate-release
sudo docker compose -p lumate -f /var/www/lumate/deploy/compose.yaml ps
sudo docker inspect -f '{{.Config.Image}} {{.Image}} {{.State.Status}}' lumate-api
sudo python3 -I -c 'import json; s=json.load(open("/var/lib/lumate-release/state.json")); print("pending",s["pending"]); print([(r["id"],r["versions"]) for r in s["history"]])'
```

## 已成功上线，业务需要回退

从核验报告找到最近五条成功记录中的目标编号。进入[生产环境回滚](https://github.com/CSU-InnOSeed/csu-teamup/actions/workflows/production-rollback.yml)，填写编号并选择组件。重新检查三端组合和镜像构建，确认审批后再执行。恢复过程只使用服务器已保存的镜像和通过哈希校验的静态文件，不从旧代码重建被恢复的产物。成功的恢复也会形成新记录。

如果 API 不兼容、数据库结构改变或恢复点损坏，停止普通回滚。按[数据恢复规范](operations.md)准备单独维护方案，核对备份、私有对象、注销记录、加密密钥以及恢复点后的新写入。不要自动降级或覆盖数据库。

## 异常分流

| 报告 | 处理 |
| --- | --- |
| release_busy | 手动更新与自动更新共用 ubuntu 的发布锁，等待执行者完成，再查询状态 |
| replan_required / production_drift | 比较最后核验记录与现场文件，查清是否有人手动更新。未确认前不采纳新基准 |
| manual_migration_review / schema_drift | 暂停普通上线，检查迁移和兼容性 |
| site_build_* / api_build / insufficient_* | 尚未切换。检查依赖来源、系统资源和镜像构建。修复原因后重新选择版本 |
| failed_previous_verified | 原网站和镜像已恢复并通过核验，任务保持失败。排查新版本 |
| transport_unknown / receipt_mismatch | 先重新核验。观察服务器最后一次已成功记录和 pending，不重复发起写操作 |
| interrupted_manual_recovery / manual_recovery_required | 自动流程已封锁后续切换，由管理员按下面步骤处理 |

## 人工恢复

事务目录为 `/var/lib/lumate-release/operations/<记录编号>`。保持控制台访问，先看 `request.json` 与 `transaction.json`。后者保存切换前和目标状态，以及两站备份目录和原始回执路径。确认实际镜像 ID、Compose 摘要、数据库版本、站点哈希和页面响应。禁止公开粘贴配置、用户资料或完整日志。

- 若 API 需要恢复，先确认旧程序能使用当前数据库和配置。核对 `compose.before` 与当前 Compose 的差异，只允许恢复已确认的 API 镜像行，禁止覆盖其他人工变更。仅对 api 使用 `up -d --no-deps --no-build --pull never api`，禁止 down、重建数据容器或清空卷。复查 `/healthz` 和 `/readyz`。
- 若前端需要恢复，先查交易记录指向的 `.publish.XXXXXXXX/previous`、原回执和 `snapshots/<记录编号>`。原子交换前后 previous 存放的内容不同，务必根据完整目录哈希识别。保留当前文件，在同一个站点目录准备原版，核对 HTML、JS、CSS、路由和原始发布记录。没有可信回执时先人工确认，切勿伪造。
- 人工修复或应急更新必须与自动流程串行。使用同一把 `/home/ubuntu/.lumate-publish.lock`。完成手工操作后释放锁，固定入口会自行重新获取。不能删除锁文件来解除占用。
- 管理员复核三个**实际**完整提交号和外部访问无误后，才可采纳现场版本。平时的手工更新使用 `adopt`。只有 pending 未清且已完成独立人工恢复时才使用 `reconcile`。两者都仅能在主机管理控制台运行。接下来重新运行 GitHub 生产核验刷新回执。未经核对不得直接删除或改写 state.json。

```bash
(
  set -euo pipefail
  : "${API_SHA:?}" "${STUDENT_SHA:?}" "${ADMIN_SHA:?}" "${RECOVERY_ACTION:?}"
  case "$RECOVERY_ACTION" in adopt|reconcile) ;; *) exit 1 ;; esac
  sudo /usr/bin/python3 -I -B /usr/local/lib/lumate-release/gateway.py \
    "$RECOVERY_ACTION" "$API_SHA" "$STUDENT_SHA" "$ADMIN_SHA"
)
```

完成后记录维护原因、操作人和回执编号。若服务器状态与 GitHub 报告不一致，以核实过的现场内容为准，查明差异后重新验收。
