"""Rules shared by the offline planner and the independently installed server gate."""

import re

PARTS = ("api", "student", "admin")
PROJECT = "CSU-InnOSeed/csu-teamup"
REPOS = {part: PROJECT + ("-frontend" if part == "admin" else "") for part in PARTS}
SHA = r"[a-f0-9]{40}"
TAG = r"v?[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}"
RELEASE = r"(?:initial|r[1-9][0-9]{0,19}|manual-[1-9][0-9]{9})"
MODES = ("status", "plan", "preflight", "deploy", "rollback")
MIGRATION = "internal/bootstrap/migrate.go"


class Stop(Exception):
    """Only constant, non-sensitive diagnostics may cross the SSH boundary."""


def require(ok, reason):
    if not ok:
        raise Stop(reason)


def matches(pattern, value):
    return isinstance(value, str) and re.fullmatch(pattern, value) is not None


def revisions(data):
    require(
        type(data) is dict and set(data) == set(PARTS) and all(matches(SHA, s) for s in data.values()),
        "invalid_revisions",
    )
    return data


def record(data):
    require(
        type(data) is dict and set(data) == {"id", "versions"} and matches(RELEASE, data["id"]),
        "invalid_record",
    )
    revisions(data["versions"])
    return data


def validate(req):
    require(
        type(req) is dict and req.get("mode") in MODES and matches(r"r[1-9][0-9]{0,19}", req.get("id")),
        "invalid_request",
    )
    if req["mode"] == "status":
        require(set(req) == {"mode", "id"}, "unexpected_status_input")
        return req
    require(set(req) == {"id", "mode", "base", "target", "tags", "restore"}, "unexpected_fields")
    base = record(req["base"])["versions"]
    target, tags = revisions(req["target"]), req["tags"]
    require(
        type(tags) is dict and set(tags) <= set(PARTS) and all(matches(TAG, tag) for tag in tags.values()),
        "invalid_tags",
    )
    if req["mode"] == "rollback":
        require(matches(RELEASE, req["restore"]) and not tags, "missing_recovery_record")
    else:
        require(req["restore"] == "" and tags, "select_version")
        require(all(p in tags or base[p] == target[p] for p in PARTS), "undeclared_change")
    return req


def changes(req):
    return [p for p in PARTS if req["base"]["versions"][p] != req["target"][p]]


def schema(git, rev):
    text = git("api", "show", f"{rev}:{MIGRATION}")
    gates = re.findall(r"if version >= (\d+) \{\s+return nil\s+\}", text)
    require(len(gates) == 1, "unknown_migration_guard")
    return int(gates[0])


def resolve(git, part, tag):
    require(part in PARTS and matches(TAG, tag), "invalid_tag")
    value = git(part, "rev-parse", "--verify", f"refs/tags/{tag}^{{commit}}")
    require(matches(SHA, value), "invalid_commit")
    return value


def verify(req, git):
    """git(part, *args) must raise on ANY nonzero exit, including is-ancestor."""
    validate(req)
    old, new = req["base"]["versions"], req["target"]
    for part in PARTS:
        git(part, "merge-base", "--is-ancestor", new[part], "refs/remotes/origin/main")
        if part in req["tags"]:
            require(resolve(git, part, req["tags"][part]) == new[part], "tag_moved")
        if req["mode"] != "rollback" and new[part] != old[part]:
            git(part, "merge-base", "--is-ancestor", old[part], new[part])
    expected = schema(git, old["api"])
    if old["api"] != new["api"]:
        paths = git("api", "diff", "--no-renames", "--name-only", "-z", old["api"], new["api"])
        sensitive = [
            p
            for p in paths.split("\0")
            if p
            and (
                p == "cmd/teamup/main.go"
                or p.endswith(".sql")
                or (p.startswith("internal/") and re.search("schema|migrat", p, re.IGNORECASE))
            )
        ]
        require(not sensitive and schema(git, new["api"]) == expected, "manual_migration_review")
    return expected
