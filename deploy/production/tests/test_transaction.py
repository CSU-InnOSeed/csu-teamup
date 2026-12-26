import io
import os
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock, patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import host
import plan
import release
import sites
from policy import PARTS, Stop, require
from test_policy import BASE, NEW, OLD, git, request

FIRST = {"ref": "lumate-api:aaaaaaa", "digest": "sha256:" + "1" * 64}
NEXT = {"ref": "lumate-api:" + NEW, "digest": "sha256:" + "2" * 64}
COMPOSE = b"services:\n  api:\n    image: lumate-api:aaaaaaa\n  redis:\n    image: redis:7\n"


def fake_dist(path, part, revision):
    assets = path / "assets"
    assets.mkdir(parents=True)
    base = sites.PREFIX[part] + "/assets/site"
    (path / "index.html").write_text(f'<script src="{base}.js"></script><link href="{base}.css"/>{revision}')
    (assets / "site.js").write_text("https://other.example " + revision)
    (assets / "site.css").write_text("css-" + revision)


def test_swap(a, b):
    tmp = b.parent / "windows-mock"
    a.rename(tmp)
    b.rename(a)
    tmp.rename(b)


class Simulated:
    def __init__(self, root):
        self.sites = {p: root / name for p, name in sites.SITES.items()}
        self.config = root / "compose.yaml"
        self.config.write_bytes(COMPOSE)
        self.image = FIRST
        self.version = 25
        self.offline = False
        self.fail_start = False
        self.failure = None
        self.switches = []
        self.fetches = 0
        self.builds = []
        self.git = git
        for p, site in self.sites.items():
            live, saved = site / "dist", site / ".publish.AAAA1234"
            fake_dist(live, p, OLD[p])
            saved.mkdir()
            (site / ".lumate-last").write_text(str(saved) + "\n")
            (saved / "revision").write_text(OLD[p] + "\n")
            index = live / "index.html"
            (saved / "entry.sha256").write_text(sites.checksum(index.read_bytes()) + "  " + str(index) + "\n")

    def inspect(self):
        versions, hashes = {"api": NEW if self.image == NEXT else OLD["api"]}, {}
        for part, site in self.sites.items():
            versions[part], hashes[part] = sites.inspect_site(site)
        return {
            "versions": versions,
            "image": self.image,
            "schema": self.version,
            "hashes": hashes,
            "config": sites.checksum(self.config.read_bytes()),
        }

    def sources(self, fetch=False):
        self.fetches += int(fetch)

    def online(self):
        require(not self.offline, "offline")
        if self.failure:
            self.failure(self)

    def build_site(self, part, rev, destination):
        self.builds.append(part)
        fake_dist(destination, part, rev)

    def build_api(self, rev):
        self.builds.append("api")
        return NEXT

    def switch(self, current, target, config):
        data = self.config.read_bytes()
        require(config == sites.checksum(data), "compose_changed")
        self.config.write_bytes(host.config_for(data, current["ref"], target["ref"]))
        self.image = target
        self.switches.append(target)
        if self.fail_start and target == NEXT:
            raise Stop("start_failed")


class Transaction(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.sim = Simulated(self.root)
        self.db = release.Releases(self.sim, self.root, self.sim.config)
        if os.name != "posix":
            # The Linux CI suite exercises glibc renameat2 and real flock.
            self.enterContext(patch.object(sites, "swap_dirs", test_swap))
            self.enterContext(patch.object(os, "chown", create=True))
            self.enterContext(patch.object(os, "fchown", create=True))
            self.enterContext(patch.object(os, "fchmod", create=True))
        self.switch = self.enterContext(patch.object(release, "update_api", side_effect=self.sim.switch))
        self.enterContext(patch.object(release, "check_image"))
        self.enterContext(patch.object(release, "database", side_effect=lambda: self.sim.version))
        self.enterContext(patch.object(release, "system_checks"))
        self.initial = self.db.adopt(OLD)
        self.assertEqual(self.initial["history"], [BASE])
        self.before = self.sim.inspect()

    def assert_original(self):
        self.assertEqual(self.sim.inspect(), self.before)
        self.assertEqual(self.sim.config.read_bytes(), COMPOSE)
        self.assertEqual(self.db.state()["pending"], None)

    def test_status_never_fetches_or_builds(self):
        state = self.db.file.read_bytes()
        self.assertEqual(self.db.process({"mode": "status", "id": "r7"}), self.initial)
        self.assertEqual(self.sim.fetches, 0)
        self.assertEqual(self.sim.builds, [])
        self.assertEqual(self.db.file.read_bytes(), state)

    def test_preflight_and_offline_plan(self):
        self.assertEqual(self.db.process(request("preflight"))["result"], "preflight")
        self.assertEqual(self.sim.builds, [])
        with self.assertRaisesRegex(Stop, "plan_is_offline"):
            self.db.process(request("plan"))
        self.assert_original()

    def test_each_scope_and_manual_rollback(self):
        for i, p in enumerate(("admin", "student", "api")):
            latest = self.db.state()["history"][0]
            req = dict(request(parts=[p]), base=release.brief(latest), id=f"r{10 + i}")
            result = self.db.process(req)
            self.assertEqual(self.sim.builds, [p])
            self.assertEqual(result["history"][0]["versions"], req["target"])
            if p in sites.SITES:
                self.switch.assert_not_called()
                site = self.sim.sites[p]
                saved = Path((site / ".lumate-last").read_text().strip())
                self.assertTrue((saved / "previous/index.html").exists())
            undo = plan.make_request("rollback", str(20 + i), result["history"], {}, latest["id"], p)
            self.assertEqual(self.db.process(undo)["result"], "restored")
            self.assert_original()
            self.assertEqual(self.sim.builds, [p])
            self.sim.builds.clear()
        self.assertEqual(len(self.db.state()["history"]), 5)
        with self.assertRaisesRegex(Stop, "rollback_not_in_retained_history"):
            plan.make_request("rollback", "30", result["history"], {}, "initial", "api")

    def test_all_three_and_selective_restore(self):
        result = self.db.process(request())
        self.assertEqual(self.sim.inspect()["versions"], dict.fromkeys(PARTS, NEW))
        self.assertEqual(self.sim.builds, list(PARTS))
        undo = plan.make_request("rollback", "20", result["history"], {}, "initial", "admin")
        self.db.process(undo)
        self.assertEqual(self.sim.inspect()["versions"], dict(OLD, api=NEW, student=NEW))
        self.assertEqual(self.sim.switches, [NEXT])

    def test_stale_request_and_duplicate_when_already_successful(self):
        self.db.process(request())
        with self.assertRaisesRegex(Stop, "replan_required"):
            self.db.process(request())
        self.assertEqual(self.sim.switches, [NEXT])

    def test_missing_saved_build_never_rebuilds_rollback(self):
        result = self.db.process(request())
        damaged = self.root / "snapshots/initial/admin/index.html"
        damaged.write_text("changed")
        undo = plan.make_request("rollback", "20", result["history"], {}, "initial", "admin")
        with self.assertRaisesRegex(Stop, "corrupt_restore_point"):
            self.db.process(undo)
        self.assertEqual(self.sim.inspect()["versions"], dict.fromkeys(PARTS, NEW))

    def test_rollback_never_accepts_unknown_sha(self):
        undo = dict(request(), mode="rollback", tags={}, restore="initial")
        with self.assertRaisesRegex(Stop, "unverified_rollback"):
            self.db.process(undo)
        self.assert_original()

    def test_source_unavailable(self):
        self.sim.sources = Mock(side_effect=Stop("fetch"))
        with self.assertRaisesRegex(Stop, "fetch"):
            self.db.process(request())
        self.assert_original()

    def test_build_failure_leaves_all_live_components_intact(self):
        self.sim.build_site = Mock(side_effect=Stop("site_build_failed"))
        with self.assertRaisesRegex(Stop, "site_build_failed"):
            self.db.process(request())
        self.assert_original()
        self.switch.assert_not_called()
        with self.assertRaisesRegex(Stop, "duplicate_run"):
            self.db.process(request())

    def test_image_build_failure_leaves_all_live_components_intact(self):
        self.sim.build_api = Mock(side_effect=Stop("docker_build_failed"))
        with self.assertRaisesRegex(Stop, "docker_build_failed"):
            self.db.process(request())
        self.assert_original()
        self.switch.assert_not_called()

    def test_health_failure_restores_exact_old_files_image_and_pointers(self):
        def fail(s):
            require(s.inspect()["versions"]["admin"] != NEW, "bad_asset")

        self.sim.failure = fail
        with self.assertRaisesRegex(Stop, "failed_previous_verified"):
            self.db.process(request())
        self.assert_original()
        self.assertEqual(self.sim.switches, [NEXT, FIRST])
        for site in self.sim.sites.values():
            self.assertIn(".publish.AAAA1234", (site / ".lumate-last").read_text())

    def test_start_failure_restores_only_api(self):
        self.sim.fail_start = True
        with self.assertRaisesRegex(Stop, "failed_previous_verified"):
            self.db.process(request())
        self.assert_original()
        self.assertEqual(self.sim.switches, [NEXT, FIRST])

    def test_failure_between_two_frontend_switches(self):
        def switch(item):
            if item["site"] == self.sim.sites["admin"]:
                raise OSError("no space")
            sites.switch_site(item)

        with (
            patch.object(release, "switch_site", switch),
            self.assertRaisesRegex(Stop, "failed_previous_verified"),
        ):
            self.db.process(request())
        self.assert_original()

    def test_rollback_cannot_cross_changed_schema(self):
        def fail(s):
            if s.image == NEXT:
                s.version = 26
                raise Stop("schema_changed")

        self.sim.failure = fail
        with self.assertRaisesRegex(Stop, "manual_recovery_required"):
            self.db.process(request())
        self.assertEqual(self.sim.switches, [NEXT])
        self.assertEqual(self.db.state()["pending"], "r123")

    def test_interruption_is_visible_and_blocks_retry_until_operator_verifies(self):
        with (
            patch.object(release, "switch_site", side_effect=KeyboardInterrupt),
            self.assertRaises(KeyboardInterrupt),
        ):
            self.db.process(request(parts=["admin"]))
        with self.assertRaisesRegex(Stop, "interrupted_manual_recovery"):
            self.db.process(request())
        with self.assertRaisesRegex(Stop, "check_recovery_state"):
            self.db.adopt(OLD)
        self.db.adopt(OLD, after_repair=True)
        self.assert_original()

    def test_environment_drift(self):
        self.sim.version = 26
        with self.assertRaisesRegex(Stop, "production_drift"):
            self.db.process(request())
        self.switch.assert_not_called()

    def test_recheck_tag_after_build(self):
        def moved(p, *a):
            return "d" * 40 if a[0] == "rev-parse" and self.sim.builds else git(p, *a)

        self.sim.git = moved
        with self.assertRaisesRegex(Stop, "tag_moved"):
            self.db.process(request())
        self.assert_original()

    def test_hash_drift_not_masked_by_successful_health(self):
        (self.sim.sites["student"] / "dist/assets/site.js").write_text("stale")
        with self.assertRaisesRegex(Stop, "production_drift"):
            self.db.process(request())

    def test_no_follow_receipt_escapes(self):
        (self.sim.sites["admin"] / ".lumate-last").write_text(str(self.root / ".publish.AAAA1234"))
        with self.assertRaisesRegex(Stop, "unsafe_receipt"):
            self.db.process(request())

    @unittest.skipUnless(sys.platform.startswith("linux"), "Linux host lock")
    def test_same_lock_excludes_manual_and_ci(self):
        f = self.root / "lock"
        f.touch()
        with release.lock(f), self.assertRaisesRegex(Stop, "release_busy"), release.lock(f):
            self.fail("second publisher entered")


class HostChecks(unittest.TestCase):
    def test_invalid_config(self):
        for cfg in (COMPOSE.replace(b"aaaaaaa", b"bbbbbbb"), COMPOSE + COMPOSE, b""):
            with self.assertRaisesRegex(Stop, "compose_drift"):
                host.config_for(cfg, FIRST["ref"], NEXT["ref"])

    def test_compose_operates_only_on_api(self):
        with tempfile.TemporaryDirectory() as root:
            path = Path(root) / "compose.yaml"
            path.write_bytes(COMPOSE)
            cfg = '{"services":{"api":{"image":"' + NEXT["ref"] + '"}}}'
            with (
                patch.object(host, "COMPOSE", path),
                patch.object(host, "compose", return_value=cfg) as call,
                patch.object(host, "check_image"),
                patch.object(host, "health"),
                patch.object(host, "docker", return_value=NEXT["digest"]),
                patch.object(host, "atomic"),
            ):
                host.update_api(FIRST, NEXT, sites.checksum(COMPOSE))
            self.assertEqual(
                call.call_args.args, ("up", "-d", "--no-deps", "--no-build", "--pull", "never", "api")
            )

    def test_disk_space_policy(self):
        with (
            patch.object(host.shutil, "disk_usage", return_value=Mock(free=10)),
            self.assertRaisesRegex(Stop, "disk"),
        ):
            host.system_checks()

    def test_unsafe_build_archive(self):
        for name, kind in (
            ("dist/../../secret", tarfile.REGTYPE),
            ("dist/link", tarfile.SYMTYPE),
            ("dist/inner/key", tarfile.LNKTYPE),
            ("/dist/root", tarfile.REGTYPE),
        ):
            data = io.BytesIO()
            with tarfile.open(fileobj=data, mode="w") as tar:
                member = tarfile.TarInfo(name)
                member.type = kind
                tar.addfile(member)
            with tempfile.TemporaryDirectory() as tmp, self.assertRaises(Stop):
                sites.extract_dist(data.getvalue(), Path(tmp) / "out")

    def test_local_build_url_is_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            fake_dist(root, "student", " http://127.0.0.1:25931")
            with self.assertRaisesRegex(Stop, "local_test_url"):
                sites.check_build("student", root, "https://other.example")

    def test_200_spa_fallback_is_not_a_valid_script(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            fake_dist(root, "admin", "old")
            with (
                patch.object(
                    sites, "download", return_value=(200, "text/html", (root / "index.html").read_bytes())
                ),
                self.assertRaisesRegex(Stop, "public_asset_mismatch"),
            ):
                sites.verify_public("admin", root, "https://test.invalid")
