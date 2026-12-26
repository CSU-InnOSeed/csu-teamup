"""Durable, single-writer release transaction. All snapshots are outside the public roots."""

import contextlib
import json
import os
import shutil
import time

from host import (
    COMPOSE,
    LOCK,
    STATE,
    check_image,
    config_for,
    database,
    system_checks,
    update_api,
)
from policy import (
    PARTS,
    RELEASE,
    Stop,
    changes,
    matches,
    record,
    require,
    schema,
    validate,
    verify,
)
from sites import (
    SITES,
    atomic,
    checksum,
    prepare_switch,
    switch_site,
    tree_hash,
    undo_site,
)


@contextlib.contextmanager
def lock(path=LOCK):
    import fcntl

    # Use the very same inode as the WebShell handbook, even for the SSH service user.
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    try:
        try:
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise Stop("release_busy") from None
        yield
    finally:
        os.close(fd)


def write_json(path, obj):
    atomic(path, (json.dumps(obj, sort_keys=True) + "\n").encode())


def brief(row):
    return record({"id": row["id"], "versions": row["versions"]})


def result(outcome, history):
    return {"result": outcome, "history": [brief(row) for row in history]}


def verify_snapshot(source, expected):
    require(tree_hash(source) == expected, "corrupt_restore_point")


class Releases:
    def __init__(self, server, root=STATE, config=COMPOSE):
        self.server, self.root, self.config = server, root, config
        self.file = root / "state.json"

    def state(self):
        state = json.loads(self.file.read_text())
        require(1 <= len(state["history"]) <= 5, "missing_history")
        for row in state["history"]:
            brief(row)
        return state

    def verified(self, expected=None):
        live = self.server.inspect()
        if expected is not None:
            require(all(live[k] == expected[k] for k in live), "production_drift")
        self.server.online()
        return live

    def capture(self, release_id, current):
        require(matches(RELEASE, release_id), "invalid_snapshot_id")
        snap = self.root / "snapshots" / release_id
        snap.mkdir(mode=0o700, parents=True)
        for part, site in self.server.sites.items():
            shutil.copytree(site / "dist", snap / part)
            verify_snapshot(snap / part, current["hashes"][part])
        return dict(current, id=release_id)

    def adopt(self, versions, *, after_repair=False):
        """Local administrator only, never an accepted wire operation."""
        prior = self.state() if self.file.exists() else {"history": [], "pending": None}
        require(bool(prior["pending"]) == after_repair, "check_recovery_state")
        live = self.verified()
        require(versions == live["versions"], "unexpected_manual_versions")
        for part in PARTS:
            self.server.git(part, "merge-base", "--is-ancestor", versions[part], "refs/remotes/origin/main")
        require(schema(self.server.git, versions["api"]) == live["schema"], "schema_drift")
        if (
            prior["history"]
            and not after_repair
            and all(prior["history"][0][k] == v for k, v in live.items())
        ):
            return result("verified", prior["history"])
        release_id = "manual-" + str(int(time.time())) if prior["history"] else "initial"
        row = self.capture(release_id, live)
        history = [row, *prior["history"][:4]]
        write_json(self.file, {"history": history, "pending": None})
        return result("verified", history)

    def process(self, req):
        validate(req)
        require(req["mode"] != "plan", "plan_is_offline")
        state = self.state()
        history = state["history"]
        require(not state["pending"], "interrupted_manual_recovery")
        old = history[0]
        if req["mode"] == "status":
            self.verified(old)
            return result("verified", history)
        require(req["base"] == brief(old), "replan_required")
        before = self.verified(old)
        self.server.sources(fetch=True)
        require(verify(req, self.server.git) == before["schema"], "schema_drift")
        changed = changes(req)
        source = None
        if req["mode"] == "rollback":
            source = next((r for r in history if r["id"] == req["restore"]), None)
            require(
                source is not None and all(req["target"][p] == source["versions"][p] for p in changed),
                "unverified_rollback",
            )
            require(source["schema"] == before["schema"], "rollback_schema_mismatch")
        if req["mode"] == "preflight" or not changed:
            return result("preflight" if req["mode"] == "preflight" else "unchanged", history)
        op = self.root / "operations" / req["id"]
        require(not op.exists(), "duplicate_run")
        op.mkdir(mode=0o700, parents=True)
        write_json(op / "request.json", req)
        try:
            return self.execute(req, state, op, before, changed, source)
        finally:
            if not self.state()["pending"] and (op / "work").is_dir():
                shutil.rmtree(op / "work")

    def execute(self, req, state, op, before, changed, source):
        work = op / "work"
        work.mkdir(0o700)
        image = before["image"]
        hashes = before["hashes"].copy()
        if "api" in changed:
            if source:
                image = source["image"]
                check_image(image)
            else:
                image = self.server.build_api(req["target"]["api"])
        for p in changed:
            if p not in SITES:
                continue
            if source:
                archived = self.root / "snapshots" / source["id"] / p
                verify_snapshot(archived, source["hashes"][p])
                shutil.copytree(archived, work / p)
            else:
                self.server.build_site(p, req["target"][p], work / p)
            hashes[p] = tree_hash(work / p)
        # Long builds must not silently accept a different tag, schema or live version.
        system_checks()
        require(verify(req, self.server.git) == before["schema"], "schema_drift")
        self.verified(before)
        old_config = self.config.read_bytes()
        require(checksum(old_config) == before["config"], "compose_changed")
        target_config = config_for(old_config, before["image"]["ref"], image["ref"])
        expected = dict(
            before, image=image, versions=req["target"], hashes=hashes, config=checksum(target_config)
        )
        staged = {}
        try:
            for p in changed:
                if p in SITES:
                    staged[p] = prepare_switch(self.server.sites[p], work / p, req["target"][p])
            atomic(op / "compose.before", old_config)
            journal = {
                "id": req["id"],
                "before": before,
                "expected": expected,
                "sites": {
                    p: {"save": str(s["save"]), "prior": s["marker"].decode().strip()}
                    for p, s in staged.items()
                },
            }
            write_json(op / "transaction.json", journal)
            write_json(self.file, dict(state, pending=req["id"]))
            try:
                if "api" in changed:
                    self.verified(before)
                    update_api(before["image"], image, before["config"])
                for item in staged.values():
                    switch_site(item)
                after = self.verified(expected)
                row = self.capture(req["id"], after)
                history = [row, *state["history"][:4]]
                write_json(self.file, {"history": history, "pending": None})
            except Exception as error:  # noqa: BLE001 - any switch failure needs compensation
                if self.state()["history"][0]["id"] == req["id"]:
                    raise Stop("check_committed_state") from None
                self.recover(before, expected, staged, state, op, error)
        finally:
            # Keep the manual handbook's previous/ backup for every committed switch.
            if not self.state()["pending"]:
                for item in staged.values():
                    if not item["swapped"]:
                        shutil.rmtree(item["save"])
        return result("restored" if source else "deployed", history)

    def recover(self, before, expected, staged, state, op, error):
        # The pending marker remains if anything is uncertain. No SQL writes or down migrations.
        try:
            require(database() == before["schema"], "schema_changed")
            for item in reversed(list(staged.values())):
                undo_site(item)
            if expected["image"] != before["image"]:
                current = checksum(self.config.read_bytes())
                if current == expected["config"]:
                    update_api(expected["image"], before["image"], current)
                else:
                    require(current == before["config"], "unexpected_compose_during_recovery")
            self.verified(before)
            write_json(op / "failure.json", {"result": "reverted", "type": type(error).__name__})
            write_json(self.file, state)
        except Exception:  # noqa: BLE001 - preserve the journal for manual intervention
            raise Stop("manual_recovery_required") from None
        raise Stop("failed_previous_verified") from None
