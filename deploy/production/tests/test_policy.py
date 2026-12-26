import copy
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import deliver
import plan
import policy
from policy import PARTS, Stop, changes, validate, verify

OLD = dict.fromkeys(PARTS, "a" * 40)
BASE = {"id": "initial", "versions": OLD}
NEW = "b" * 40


def git(part, *args):
    if args[0] == "rev-parse":
        return NEW
    if args[0] == "show":
        return "if version >= 25 {\nreturn nil\n}"
    return ""


def request(action="deploy", parts=PARTS):
    return plan.make_request(action, "123", [BASE], {p: "v3.5.0" for p in parts}, lookup=git)


class Policy(unittest.TestCase):
    def test_all_seven_scopes(self):
        for mask in range(1, 8):
            selected = [p for i, p in enumerate(PARTS) if mask & (1 << i)]
            req = request(parts=selected)
            self.assertEqual(changes(req), selected)
            self.assertEqual(verify(req, git), 25)
            for p in PARTS:
                self.assertEqual(req["target"][p], NEW if p in selected else OLD[p])

    def test_invalid_tokens_are_not_git_arguments(self):
        for name in ["main", "v1.0.0-rc1", "--help", "../ref", "$(id)", "1.2.3\n", "v1", None]:
            with self.subTest(name=name), self.assertRaises(Stop):
                plan.make_request("plan", "2", [BASE], {"api": name}, lookup=git)

    def test_untrusted_envelope(self):
        valid = request(parts=["admin"])
        for change in (
            {"mode": "adopt"},
            {"id": "../other"},
            {"id": "r12\n"},
            {"tags": {}},
            {"command": "ls"},
            {"target": dict(OLD, api=NEW)},
            {"base": dict(BASE, versions=dict(OLD, api="A" * 40))},
            {"restore": "../initial"},
            {"mode": "status"},
        ):
            with self.subTest(change=change), self.assertRaises(Stop):
                validate(dict(valid, **change))

    def test_status_is_not_a_deployment(self):
        req = plan.make_request("status", "10", [], {})
        self.assertEqual(req, {"mode": "status", "id": "r10"})
        with self.assertRaises(Stop):
            validate(dict(req, target=OLD))

    def test_tag_drift(self):
        req = request()
        with self.assertRaisesRegex(Stop, "tag_moved"):
            verify(req, lambda p, *a: "e" * 40 if a[0] == "rev-parse" else git(p, *a))

    def test_migration_risk(self):
        for path in (
            "internal/bootstrap/migrate.go",
            "cmd/teamup/main.go",
            "db/x.sql",
            "internal/modules/account/infrastructure/schema.go",
        ):
            with self.subTest(path=path), self.assertRaisesRegex(Stop, "manual_migration_review"):
                verify(request(), lambda p, *a, name=path: name + "\0" if a[0] == "diff" else git(p, *a))

    def test_unrecognized_migration_format(self):
        with self.assertRaisesRegex(Stop, "unknown_migration_guard"):
            verify(request(), lambda p, *a: "unknown" if a[0] == "show" else git(p, *a))

    def test_rollback_is_subset_of_verified_record(self):
        now = {"id": "r12", "versions": dict.fromkeys(PARTS, NEW)}
        req = plan.make_request("rollback", "15", [now, BASE], {}, "initial", "admin+student")
        self.assertEqual(changes(req), ["student", "admin"])
        with self.assertRaises(Stop):
            plan.make_request("rollback", "15", [now, BASE], {}, "r13", "api")

    def test_approval_identity_and_commit(self):
        e = {
            "GITHUB_REPOSITORY": policy.PROJECT,
            "GITHUB_REF": "refs/heads/main",
            "GITHUB_EVENT_NAME": "workflow_dispatch",
            "GITHUB_RUN_ATTEMPT": "1",
            "REVIEWER_ID": "321",
            "GITHUB_SHA": NEW,
        }
        approved = {"state": "approved", "user": {"id": 321}, "environments": [{"name": "production"}]}
        with (
            patch.object(os, "environ", e),
            patch.object(deliver.time, "sleep"),
            patch.object(deliver, "api") as api,
        ):
            for bad in (
                [],
                [dict(approved, state="rejected")],
                [dict(approved, user={"id": 999})],
                [dict(approved, environments=[{"name": "other"}])],
            ):
                api.return_value = bad
                with self.assertRaisesRegex(Stop, "approval_missing"):
                    deliver.check_approval("1")
            api.side_effect = [[approved], {"sha": NEW}]
            deliver.check_approval("1")
            api.side_effect = [[approved], {"sha": OLD["api"]}]
            with self.assertRaisesRegex(Stop, "workflow_changed_replan"):
                deliver.check_approval("1")
            os.environ["GITHUB_RUN_ATTEMPT"] = "2"
            with self.assertRaisesRegex(Stop, "main_dispatch_only"):
                deliver.check_approval("1")

    def test_receipt_must_prove_target(self):
        req = request()
        reply = {"result": "deployed", "history": [{"id": "r123", "versions": req["target"]}, BASE]}
        self.assertEqual(deliver.receipt(req, reply), reply["history"])
        for wrong in (
            dict(reply, result="verified"),
            dict(reply, history=[BASE]),
            dict(reply, extra="private"),
        ):
            with self.assertRaises(Stop):
                deliver.receipt(req, wrong)

    def test_ssh_hardening_and_no_secret_in_process_arguments(self):
        settings = {
            "DEPLOY_HOST": "192.0.2.1",
            "DEPLOY_USER": "lumate-deploy",
            "DEPLOY_PORT": "22",
            "DEPLOY_SSH_KEY": "example-key",
            "DEPLOY_KNOWN_HOSTS": "example-pin",
        }
        with patch.object(os, "environ", settings), patch.object(deliver.subprocess, "run") as run:
            run.return_value = subprocess.CompletedProcess([], 0, b'{"result":"verified"}', b"")
            deliver.transmit({"id": "r10", "mode": "status"})
            args = run.call_args.args[0]
            self.assertIn("-oStrictHostKeyChecking=yes", args)
            self.assertIn("-oHostKeyAlias=lumate-production", args)
            self.assertNotIn("example-key", str(run.call_args))
            self.assertFalse(Path(args[args.index("-i") + 1]).exists())
            run.return_value = subprocess.CompletedProcess([], 255, b"", b"some private stderr data")
            with self.assertRaisesRegex(Stop, "transport_unknown"):
                deliver.transmit(request())

    def test_history_filters_pr_runs_and_forks(self):
        item = {
            "created_at": "2026",
            "expired": False,
            "workflow_run": {"head_repository_id": 1, "id": 2, "head_branch": "main"},
            "id": 4,
        }
        run = {
            "path": ".github/workflows/production-deploy.yml",
            "conclusion": "success",
            "head_branch": "main",
            "event": "workflow_dispatch",
            "head_repository": {"full_name": policy.PROJECT},
        }
        with (
            patch.object(os, "environ", {"GITHUB_REPOSITORY_ID": "1", "INITIAL_VERSIONS": ""}),
            patch.object(plan, "api") as api,
        ):
            api.side_effect = [{"artifacts": [item]}, run, {"history": [BASE]}]
            self.assertEqual(plan.trusted_history(), [BASE])
            for bad in (
                dict(run, event="pull_request"),
                dict(run, conclusion="failure"),
                dict(run, path="evil"),
                dict(run, head_repository={"full_name": "fork/name"}),
            ):
                api.side_effect = [{"artifacts": [item]}, bad]
                with self.assertRaises(Stop):
                    plan.trusted_history()

    def test_noop_does_not_execute_or_leak_extra_fields(self):
        req = request("deploy", ["student"])
        req["target"] = copy.deepcopy(OLD)
        self.assertFalse(changes(validate(req)))

    def test_real_local_git_annotated_tag_and_ancestry(self):
        with tempfile.TemporaryDirectory() as tmp:

            def cmd(*args):
                return subprocess.check_output(["git", "-C", tmp, *args], text=True).strip()

            cmd("init", "-b", "main")
            cmd("config", "user.email", "ci@example.invalid")
            cmd("config", "user.name", "CI test")
            cmd("config", "commit.gpgsign", "false")
            cmd("config", "tag.gpgSign", "false")
            path = Path(tmp) / policy.MIGRATION
            path.parent.mkdir(parents=True)
            path.write_text(git("api", "show"))
            cmd("add", "--", policy.MIGRATION)
            cmd("commit", "-m", "one")
            rev = cmd("rev-parse", "HEAD")
            cmd("tag", "-a", "v1.0.0", "-m", "first")
            cmd("update-ref", "refs/remotes/origin/main", rev)

            def local(part, *args):
                try:
                    return cmd(*args)
                except subprocess.CalledProcessError as e:
                    raise Stop("not_on_main") from e

            base = dict(BASE, versions=dict.fromkeys(PARTS, rev))
            req = plan.make_request("plan", "10", [base], {"api": "v1.0.0"}, lookup=local)
            self.assertFalse(changes(req))
            self.assertEqual(verify(req, local), 25)
            cmd("commit", "--allow-empty", "-m", "not published")
            cmd("tag", "v1.1.0")
            req = plan.make_request("plan", "11", [base], {"api": "v1.1.0"}, lookup=local)
            with self.assertRaisesRegex(Stop, "not_on_main"):
                verify(req, local)
