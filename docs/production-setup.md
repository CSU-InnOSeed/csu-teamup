# 生产发布首次接入

这份清单供拥有主仓管理权限和主机控制台权限的维护者使用。发布工作流不会安装服务器程序。接入期间保留原来的控制台和紧急恢复通道。

## 1. 只读盘点

核对站点证书、原有 SSH 通道及主机公钥指纹。检查 Ubuntu、Python 3.12 或更高、systemd、Docker Compose v2、Node 22.12 或更高、npm、Git、sudo 和 Linux 目录交换能力。保留生产 Compose 项目 `lumate`，不要套用仓库根目录的测试配置。

以 `ubuntu` 身份确认以下事实，输出只在可信控制台查看。

```bash
cd /var/www/lumate
sudo docker compose -p lumate -f deploy/compose.yaml ps
sudo docker inspect -f '{{.Config.Image}} {{.Image}}' lumate-api
git -C backend status -sb
git -C admin-source status -sb
node --version
npm --version
df -h /var/www/lumate /var/lib/docker
free -h
sudo ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
```

- API 的运行镜像标签须为 `lumate-api:<7 至 40 位提交号>`，其镜像 ID 应与本机对应镜像相同。用 `git -C backend rev-parse --verify` 解析实际运行提交。
- `frontend` 与 `admin-frontend` 各自的 `.lumate-last` 须指向站点内的 `.publish.XXXXXXXX`。核实 `revision`、`entry.sha256` 及公网文件。缺少证据时先重建可信记录，不根据仓库 HEAD 推断线上版本。
- 确认 `/home/ubuntu/.lumate-publish.lock` 是原 WebShell 的普通锁文件。Git 由 ubuntu 使用服务器已有的只读仓库密钥访问。将首次核实的 API、学生端、管理端完整提交号依次记下。
- 检查数据库实际结构版本、恢复演练记录、数据和私有对象备份。普通发布不允许迁移文件、启动入口或 schema 变化。存在站点私有环境文件时先评审配置，流水线会阻止覆盖。

## 2. 主仓 Settings 配置

在 [Environments](https://github.com/CSU-InnOSeed/csu-teamup/settings/environments) 创建 `production`。设置 Required reviewers 为发布负责人，部署分支显式选择 `main`，不允许标签或其他分支，关闭管理员绕过。单人维护时允许发起人审批。需要双人确认时先配置另一名可用审核人再禁止自审，同时更新允许的审核人 ID。

| 位置 | 名称 | 内容 |
| --- | --- | --- |
| Repository variable | LUMATE_INITIAL_VERSIONS | 已核验的三个完整 SHA，顺序为 API、学生端、管理端，用英文逗号分隔，无空格 |
| Repository variable | LUMATE_PRODUCTION_ENABLED | 接入核验结束前留空，结束后设为小写 true。设为 false 可阻止新生产操作 |
| Environment variable | LUMATE_REVIEWER_ID | 允许审批的 GitHub 用户数字 ID，须与环境审核人一致 |
| Environment secrets | DEPLOY_HOST、DEPLOY_PORT | 已核实的 IPv4 和现有 SSH 端口 |
| Environment secret | DEPLOY_USER | 固定为 lumate-deploy |
| Environment secret | DEPLOY_SSH_KEY | 单独生成的 OpenSSH Ed25519 私钥。不要复用个人密钥 |
| Environment secret | DEPLOY_KNOWN_HOSTS | 一行，依次为 lumate-production、ssh-ed25519、已核实的服务器公钥内容，以空格分隔 |

私钥只能出现在受保护的生产环境中，不写入仓库或公开日志。GitHub 环境审批和分支规则请参照[部署环境保护规则](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments)。密钥 API 使用 [GitHub 环境公钥加密](https://docs.github.com/en/rest/guides/encrypting-secrets-for-the-rest-api)。服务器拉取 GitHub 代码用的密钥独立保留。

## 3. 安装受限发布程序

先审查完整提交中的 `deploy/production`，确认 CI 和 Linux 离线测试已通过。只从已核实的完整提交导出安装目录。核实每个脚本的哈希与已审核版本一致。务必在可信控制台操作，不要在 GitHub 任务中自动更新特权程序。

将独立公钥文件送至服务器，核实指纹。按实际配置预先设置以下 Bash 变量，再从已审核的导出目录执行。两个 URL 为 HTTPS 站点根地址，管理端地址不带 `/admin`。注册表使用主机已有可信的 HTTPS npm 源。

```bash
(
  set -euo pipefail
  : "${STUDENT_URL:?}" "${ADMIN_URL:?}" "${NPM_REGISTRY:?}" "${DEPLOY_PUB:?}"
  : "${API_SHA:?}" "${STUDENT_SHA:?}" "${ADMIN_SHA:?}"
  sudo /usr/bin/python3 -I -B deploy/production/install.py \
    --student-url "$STUDENT_URL" --admin-url "$ADMIN_URL" --registry "$NPM_REGISTRY" \
    --public-key "$DEPLOY_PUB" --versions "$API_SHA" "$STUDENT_SHA" "$ADMIN_SHA"
)
```

安装程序拒绝覆盖已有账户、规则和目录。它先核验线上版本并创建 initial 快照，再创建系统账号。专用公钥采用 [OpenSSH restrict 和强制命令](https://man.openbsd.org/sshd)，sudoers 仅允许无参数执行固定入口。账号无 Docker 组权限。配置和运行程序分别放在 `/etc/lumate-release` 和 `/usr/local/lib/lumate-release`。运行状态在仅 root 可读的 `/var/lib/lumate-release`。

不修改 Nginx、SSH 监听端口、云安全组、用户登录密钥或数据库配置。不要为 GitHub 托管运行器放宽 SSH 公网访问。网络受限时先由维护者安排已授权的固定出口或私网通道。

## 4. 启用前验收

1. 重新检查 `sudo visudo -cq`、`sudo -l -U lumate-deploy`、账号组和公钥限制。确认受限账号既没有通用 sudo 也不能写入授权公钥或运行程序。
2. 在控制台用下列只读请求测试固定入口。输出应为 verified 和已核实的三个提交。不得将部署或回滚请求从控制台直接注入入口。
3. 对照生产原镜像 ID、站点哈希和服务状态，确认接入没有改变线上版本。核验审批规则后再启用仓库开关。从 [日常发布](production-deployment.md) 进入，先测试 plan，首次正式切换需实际审批。
4. 后续控制程序升级由控制台管理员单独审查，保留旧版本，持有同一把发布锁进行更新。单独变更代码仓库中的控制程序不会替换服务器端副本。

```bash
printf '%s\n' '{"mode":"status","id":"r1"}' |
  sudo -u lumate-deploy -- sudo -n /usr/local/sbin/lumate-release
```

紧急停用时先把开关设为 false，取消尚未批准的请求，确认无进行中事务后在服务器撤销专用公钥，再轮换 GitHub 环境密钥。不要删除原站点、历史发布记录、数据卷或原有管理账号。
