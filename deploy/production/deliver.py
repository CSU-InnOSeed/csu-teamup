"""Only executed in the protected environment. Emit just verified revision IDs, never SSH output."""

import ipaddress
import json
import os
import subprocess
import tempfile
import time
from pathlib import Path

from plan import api, summary
from policy import PARTS, PROJECT, Stop, matches, record, require, validate

RESULTS = {"status": "verified", "preflight": "preflight", "deploy": "deployed", "rollback": "restored"}
HINTS = {
    "release_busy": "有其他手动或自动发布正在运行。",
    "replan_required": "当前发布记录已变化，请重新规划和验收。",
    "production_drift": "实际版本与已确认记录不同，请在控制台核查。",
    "schema_drift": "数据库版本发生变化，请单独评审迁移。",
    "failed_previous_verified": "切换失败，已恢复并复核原版。",
    "manual_recovery_required": "自动恢复未完成，已阻止后续发布，请查看控制台记录。",
    "interrupted_manual_recovery": "上次事务未完成，须从控制台核实。",
    "transport_unknown": "未收到可信回执，请先运行生产状态核验，勿直接重试。",
    "connection_failed": "未能建立受信任的 SSH 连接，请核实网络、主机指纹与受限账号。",
}


def check_approval(run_id):
    e = os.environ
    require(
        e["GITHUB_REPOSITORY"] == PROJECT
        and e["GITHUB_REF"] == "refs/heads/main"
        and e["GITHUB_EVENT_NAME"] == "workflow_dispatch"
        and e["GITHUB_RUN_ATTEMPT"] == "1",
        "main_dispatch_only",
    )
    require(e.get("REVIEWER_ID", "").isdigit(), "missing_reviewer")
    for _ in range(3):
        reviews = api(f"actions/runs/{run_id}/approvals")
        if any(
            r["state"] == "approved"
            and str(r["user"]["id"]) == e["REVIEWER_ID"]
            and any(env["name"] == "production" for env in r["environments"])
            for r in reviews
        ):
            break
        time.sleep(2)
    else:
        raise Stop("approval_missing")
    require(api("commits/main")["sha"] == e["GITHUB_SHA"], "workflow_changed_replan")


def transmit(req):
    e = os.environ
    addr = str(ipaddress.IPv4Address(e["DEPLOY_HOST"]))
    port = int(e["DEPLOY_PORT"])
    require(1 <= port <= 65535 and e["DEPLOY_USER"] == "lumate-deploy", "invalid_endpoint")
    with tempfile.TemporaryDirectory() as tmp:
        key = Path(tmp) / "id"
        known = Path(tmp) / "known_hosts"
        key.write_text(e["DEPLOY_SSH_KEY"].strip() + "\n")
        key.chmod(0o600)
        known.write_text(e["DEPLOY_KNOWN_HOSTS"].strip() + "\n")
        args = [
            "ssh",
            "-F",
            "/dev/null",
            "-T",
            "-i",
            str(key),
            "-p",
            str(port),
            "-oBatchMode=yes",
            "-oIdentitiesOnly=yes",
            "-oConnectTimeout=18",
            "-oStrictHostKeyChecking=yes",
            "-oHostKeyAlgorithms=ssh-ed25519",
            "-oGlobalKnownHostsFile=/dev/null",
            "-oUserKnownHostsFile=" + str(known),
            "-oHostKeyAlias=lumate-production",
            "-oUpdateHostKeys=no",
            "-oClearAllForwardings=yes",
            "-oForwardAgent=no",
            "-oServerAliveInterval=20",
            "-oServerAliveCountMax=6",
            "lumate-deploy@" + addr,
            "lumate-v1",
        ]
        try:
            proc = subprocess.run(
                args,
                input=(json.dumps(req) + "\n").encode(),
                check=False,
                capture_output=True,
                env={"PATH": "/usr/bin:/bin"},
                timeout=3400,
            )
        except subprocess.TimeoutExpired:
            raise Stop("transport_unknown") from None
    if not proc.stdout and any(
        m in proc.stderr for m in (b"connect to host", b"Permission denied", b"Host key verification failed")
    ):
        raise Stop("connection_failed")
    require(0 < len(proc.stdout) < 16384, "transport_unknown")
    reply = json.loads(proc.stdout)
    if proc.returncode:
        error = reply.get("error")
        raise Stop(error if matches("[a-z_]{2,64}", error) else "transport_unknown")
    return reply


def receipt(req, reply):
    require(
        set(reply) == {"result", "history"} and reply["result"] == RESULTS[req["mode"]], "transport_unknown"
    )
    history = reply["history"]
    require(isinstance(history, list) and 1 <= len(history) <= 5, "invalid_history")
    for row in history:
        record(row)
    if req["mode"] in ("deploy", "rollback"):
        require(history[0] == {"id": req["id"], "versions": req["target"]}, "receipt_mismatch")
    if req["mode"] == "preflight":
        require(history[0] == req["base"], "receipt_mismatch")
    return history


def main():
    os.umask(0o077)
    req = validate(json.loads(os.environ["REQUEST"]))
    run = os.environ["GITHUB_RUN_ID"]
    require(req["id"] == "r" + run and req["mode"] in RESULTS, "wrong_request")
    check_approval(run)
    reply = transmit(req)
    history = receipt(req, reply)
    path = Path(os.environ["RUNNER_TEMP"]) / "receipt.json"
    path.write_text(json.dumps(reply) + "\n")
    summary(
        f"## ✅ {reply['result']} · 已验证 {history[0]['id']}\n\n"
        "运行镜像与配置、数据库及 Redis、双站入口和 JS/CSS、管理端深层链接、两站 API 鉴权均通过。"
        "\n\n| 可恢复记录（首行为当前） | API | 学生端 | 管理端 |\n|---|---|---|---|"
    )
    for row in history:
        summary("| " + row["id"] + " | " + " | ".join(row["versions"][p] for p in PARTS) + " |")


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:  # noqa: BLE001 - prevent arbitrary server content in public logs
        # No raw subprocess output, connection details, environment or API URLs in public logs.
        reason = str(exc) if isinstance(exc, Stop) else "transport_unknown"
        summary(f"## ⛔ {reason}\n\n" + HINTS.get(reason, "发布未获确认，请核实状态和服务器端日志。"))
        raise SystemExit(reason) from None
