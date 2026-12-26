"""Offline with respect to production. Read only public Git data and verified Actions receipts."""

import html
import io
import json
import os
import subprocess
import urllib.error
import urllib.parse
import urllib.request
import zipfile
from pathlib import Path

from policy import (
    MODES,
    PARTS,
    PROJECT,
    RELEASE,
    REPOS,
    Stop,
    changes,
    matches,
    record,
    require,
    resolve,
    validate,
    verify,
)

WORKFLOWS = {f".github/workflows/production-{op}.yml" for op in ("deploy", "rollback", "status")}
LABELS = {"api": "Go API", "student": "学生端", "admin": "管理端"}


def summary(text):
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as f:
        print(text, file=f)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def api(path, archive=False):
    request = urllib.request.Request(
        f"https://api.github.com/repos/{PROJECT}/{path}",
        headers={
            "Accept": "application/vnd.github+json",
            "Authorization": "Bearer " + os.environ["GH_TOKEN"],
            "X-GitHub-Api-Version": "2022-11-28",
        },
    )
    # Never forward the Actions token to the temporary blob-storage URL.
    try:
        with urllib.request.build_opener(NoRedirect).open(request, timeout=25) as result:
            return json.load(result)
    except urllib.error.HTTPError as err:
        if not archive or err.code != 302:
            raise Stop("github_metadata_unavailable") from None
        location = err.headers["Location"]
    require(urllib.parse.urlsplit(location).scheme == "https", "invalid_artifact_url")
    with urllib.request.urlopen(location, timeout=25) as response:
        raw = response.read(65537)
    require(len(raw) <= 65536, "receipt_too_large")
    with zipfile.ZipFile(io.BytesIO(raw)) as data:
        require(
            data.namelist() == ["receipt.json"] and data.getinfo("receipt.json").file_size <= 16384,
            "invalid_receipt_archive",
        )
        return json.loads(data.read("receipt.json"))


def trusted_history():
    items = api("actions/artifacts?name=lumate-verified&per_page=100")["artifacts"]
    for item in sorted(items, key=lambda x: x["created_at"], reverse=True):
        source = item.get("workflow_run") or {}
        if (
            item["expired"]
            or source.get("head_branch") != "main"
            or source.get("head_repository_id") != int(os.environ["GITHUB_REPOSITORY_ID"])
        ):
            continue
        run = api(f"actions/runs/{source['id']}")
        if (
            run["path"] not in WORKFLOWS
            or run["event"] != "workflow_dispatch"
            or run["conclusion"] != "success"
            or run["head_branch"] != "main"
            or run["head_repository"]["full_name"] != PROJECT
        ):
            continue
        receipt = api(f"actions/artifacts/{item['id']}/zip", archive=True)
        history = receipt["history"]
        require(1 <= len(history) <= 5, "invalid_history")
        return [record(row) for row in history]
    # A first installation can seed a verified triple. The server still checks the
    # complete record, live image, database and both receipts before any switch.
    seed = os.environ.get("INITIAL_VERSIONS", "").split(",")
    require(len(seed) == 3, "verify_initial_state_or_run_status")
    return [record({"id": "initial", "versions": dict(zip(PARTS, seed, strict=True))})]


def git(part, *args):
    repo = "admin" if part == "admin" else "backend"
    result = subprocess.run(["git", "-C", repo, *args], capture_output=True, check=False, timeout=45)
    require(result.returncode == 0, "unresolved_revision_or_non_fast_forward")
    return result.stdout.decode("utf-8").rstrip("\n")


def make_request(mode, run_id, history, tags, restore="", scope="", lookup=git):
    require(mode in MODES, "invalid_mode")
    req = {"mode": mode, "id": "r" + run_id}
    if mode == "status":
        return validate(req)
    base = record(history[0])
    target = base["versions"].copy()
    if mode == "rollback":
        require(matches(RELEASE, restore), "invalid_release_id")
        selection = scope.split("+")
        require(set(selection) <= set(PARTS) and len(set(selection)) == len(selection), "invalid_scope")
        source = [r for r in history if r["id"] == restore]
        require(len(source) == 1, "rollback_not_in_retained_history")
        for part in selection:
            target[part] = source[0]["versions"][part]
    else:
        for part, tag in tags.items():
            target[part] = resolve(lookup, part, tag)
    req.update(base=base, target=target, tags=tags, restore=restore)
    return validate(req)


def describe(req):
    if req["mode"] == "status":
        summary("## 只读核验\n审批后核对运行镜像、两站文件、数据库版本和外部访问。")
        return
    lines = [
        f"## {req['mode']} · {req['id']}",
        "",
        f"上次核验记录 `{req['base']['id']}`，审批后再次对照实际运行内容。",
        "",
        "| 组件 | 上次核验 | 目标提交 | 来源 |",
        "|---|---|---|---|",
    ]
    for p in PARTS:
        before, after = req["base"]["versions"][p], req["target"][p]
        link = f"https://github.com/{REPOS[p]}"
        label = req["tags"].get(p) or req["restore"]
        origin = f"[{label}]({link}/compare/{before}...{after})" if before != after else "保留"
        lines.append(
            f"| {LABELS[p]} | [{before[:10]}]({link}/commit/{before}) | "
            f"[{after}]({link}/commit/{after}) | {origin} |"
        )
    lines += [
        "",
        "涉及 API 切换，可能短暂中断和重新连接。" if "api" in changes(req) else "无需重启 API。",
        "发布前须通过此组合的全量回归和 API 镜像构建。",
    ]
    if not changes(req):
        lines.append("目标与记录相同，跳过切换。")
    if req["mode"] == "plan":
        lines.append("只在 GitHub 验收，不申请生产权限。")
    if req["mode"] == "preflight":
        lines.append("审批后只做部署前检查，不切换业务版本。")
    note = os.environ.get("NOTE", "").strip()
    if note:
        require(len(note) <= 240, "note_too_long")
        lines.append("\n<pre>" + html.escape(note) + "</pre>")
    summary("\n".join(lines))


def main():
    e = os.environ
    require(
        e["GITHUB_REPOSITORY"] == PROJECT
        and e["GITHUB_REF"] == "refs/heads/main"
        and e["GITHUB_EVENT_NAME"] == "workflow_dispatch",
        "main_dispatch_only",
    )
    mode = e["MODE"]
    history = [] if mode == "status" else trusted_history()
    tags = {p: e[p.upper()] for p in PARTS if e.get(p.upper())}
    req = make_request(mode, e["GITHUB_RUN_ID"], history, tags, e.get("RESTORE", ""), e.get("SCOPE", ""))
    describe(req)
    if mode != "status":
        version = verify(req, git)
        summary(f"\n数据库迁移检查通过，预计结构版本 {version}。")
    outputs = {
        **req.get("target", {}),
        "request": json.dumps(req, separators=(",", ":")),
        "execute": str(mode != "plan" and (mode in ("status", "preflight") or bool(changes(req)))).lower(),
    }
    with Path(e["GITHUB_OUTPUT"]).open("a", encoding="utf-8") as f:
        for k, v in outputs.items():
            print(f"{k}={v}", file=f)


if __name__ == "__main__":
    try:
        main()
    except Stop as exc:
        summary(f"\n⛔ 已阻止发布 · {exc}。涉及数据库变更时请单独核对备份、迁移及旧版兼容性。")
        raise SystemExit(str(exc)) from None
