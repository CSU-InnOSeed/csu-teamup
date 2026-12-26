"""Production adapter. No client-selected paths, programs, shell fragments, or URLs."""

import json
import os
import re
import shutil
import subprocess
import tempfile
import time
import urllib.parse
from pathlib import Path

from policy import REPOS, SHA, TAG, Stop, matches, require
from sites import (
    SITES,
    atomic,
    check_build,
    checksum,
    extract_dist,
    health,
    inspect_site,
    verify_public,
)

ROOT = Path("/var/www/lumate")
STATE = Path("/var/lib/lumate-release")
LOCK = Path("/home/ubuntu/.lumate-publish.lock")
CONFIG = Path("/etc/lumate-release/settings.json")
COMPOSE = ROOT / "deploy/compose.yaml"
IMAGE = r"lumate-api:[0-9a-f]{7,40}"
DIGEST = r"sha256:[0-9a-f]{64}"
IMAGE_LINE = rb"(?m)^([ \t]*image:[ \t]+)(lumate-api:[0-9a-f]{7,40})([ \t]*)$"
BUILD = r"""
set -euo pipefail
export HOME=/tmp/worker
mkdir -m 700 "$HOME"
cd "$HOME"
tar xf - --no-same-owner --no-same-permissions
test -s package-lock.json
npm ci --include=dev --no-audit --no-fund >&2
npm run build >&2
tar cf - dist
"""


def run(*cmd, data=None, timeout=40, error="command_failed"):
    try:
        proc = subprocess.run(
            cmd,
            input=data,
            stdin=subprocess.DEVNULL if data is None else None,
            capture_output=True,
            check=False,
            timeout=timeout,
            cwd="/",
            env={
                "PATH": "/usr/sbin:/usr/bin:/sbin:/bin",
                "HOME": "/root",
                "GIT_TERMINAL_PROMPT": "0",
                "LC_ALL": "C.UTF-8",
            },
        )
    except subprocess.TimeoutExpired:
        raise Stop(error + "_timeout") from None
    # docker and package manager diagnostics can contain private config. Never forward them.
    require(proc.returncode == 0, error)
    return proc.stdout


def docker(*args, **kwargs):
    kwargs.setdefault("error", "docker")
    return run("docker", *args, **kwargs).decode().strip()


def compose(*args, file=COMPOSE, **kwargs):
    return docker("compose", "-p", "lumate", "-f", str(file), *args, **kwargs)


def config_for(data, expected, replacement):
    require(matches(IMAGE, expected) and matches(IMAGE, replacement), "invalid_image")
    refs = re.findall(IMAGE_LINE, data)
    require(len(refs) == 1 and refs[0][1] == expected.encode(), "compose_drift")
    return re.sub(IMAGE_LINE, lambda m: m[1] + replacement.encode() + m[3], data)


def image_id(ref):
    require(matches(IMAGE, ref), "invalid_image")
    identity = docker("image", "inspect", "--format", "{{.Id}}", ref)
    require(matches(DIGEST, identity), "invalid_image_id")
    return identity


def check_image(image):
    require(image_id(image["ref"]) == image["digest"], "image_id_changed")


def system_checks():
    for path in (ROOT, STATE, Path("/var/lib/docker"), Path("/var/tmp")):
        require(shutil.disk_usage(path).free >= 4 * 1024**3, "insufficient_disk")
    memory = re.search(r"MemAvailable:\s+(\d+)", Path("/proc/meminfo").read_text())
    require(memory and int(memory[1]) > 1024 * 1024, "insufficient_memory")
    require(os.getloadavg()[0] < 2 * (os.cpu_count() or 1), "high_load")
    for tool in ("systemd-run", "git", "runuser", "node", "npm", "docker"):
        require(shutil.which(tool), "missing_tool")
    version = run("node", "--version").decode().strip().lstrip("v")
    require(tuple(map(int, version.split(".")[:2])) >= (22, 12), "node_version")


def database():
    for service in ("postgres", "redis"):
        container = "lumate-" + service
        ref = docker("inspect", "-f", "{{.Id}} {{.State.Health.Status}}", container)
        require(ref == compose("ps", "-q", service) + " healthy", "dependency_health")
    version = docker(
        "exec",
        "-e",
        "PGOPTIONS=-c default_transaction_read_only=on -c statement_timeout=5000",
        "lumate-postgres",
        "sh",
        "-ec",
        'exec psql -XAtq -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" '
        '-c "SELECT max(version) FROM schema_versions"',
        error="database_probe",
    )
    require(matches(r"\d{1,6}", version), "missing_schema")
    return int(version)


def update_api(current, target, expected_config):
    """Only change the single image key, with a validated replacement in the same directory."""
    check_image(target)
    require(COMPOSE.is_file() and not COMPOSE.is_symlink(), "invalid_compose")
    data = COMPOSE.read_bytes()
    require(checksum(data) == expected_config, "compose_changed")
    replacement = config_for(data, current["ref"], target["ref"])
    with tempfile.NamedTemporaryFile(dir=COMPOSE.parent, suffix=".yaml") as tmp:
        tmp.write(replacement)
        tmp.flush()
        config = json.loads(compose("config", "--format", "json", file=tmp.name))
        require(config["services"]["api"]["image"] == target["ref"], "compose_validation")
    require(data == COMPOSE.read_bytes(), "compose_changed")
    atomic(COMPOSE, replacement, owner=COMPOSE.stat())
    compose("up", "-d", "--no-deps", "--no-build", "--pull", "never", "api", timeout=150, error="api_switch")
    for _ in range(30):
        try:
            actual = docker("inspect", "--format", "{{.Image}}", "lumate-api")
            require(actual == target["digest"], "api_image")
            health()
            return
        except (Stop, OSError, ValueError):
            time.sleep(2)
    raise Stop("api_start_failed")


class Server:
    def __init__(self):
        settings = json.loads(CONFIG.read_text())
        self.urls = settings["urls"]
        for part in SITES:
            require(matches(r"https://[a-zA-Z0-9.-]+", self.urls[part]), "invalid_site_url")
        self.registry = settings["registry"]
        uri = urllib.parse.urlsplit(self.registry)
        require(
            uri.scheme == "https"
            and uri.hostname
            and not uri.username
            and not uri.query
            and not uri.fragment,
            "untrusted_registry",
        )
        self.sites = {p: ROOT / d for p, d in SITES.items()}

    def path(self, part):
        return ROOT / ("admin-source" if part == "admin" else "backend")

    def git_raw(self, part, *args, timeout=45):
        return run(
            "runuser",
            "-u",
            "ubuntu",
            "--",
            "env",
            "HOME=/home/ubuntu",
            "GIT_TERMINAL_PROMPT=0",
            "git",
            "--no-optional-locks",
            "-C",
            str(self.path(part)),
            *args,
            timeout=timeout,
            error="git_check",
        )

    def git(self, part, *args):
        if args[:2] == ("rev-parse", "--verify") and args[2].startswith("refs/tags/"):
            # Resolve the remote tag directly. Never replace local tags.
            tag = args[2].removeprefix("refs/tags/").removesuffix("^{commit}")
            require(matches(TAG, tag), "invalid_tag")
            ref = "refs/tags/" + tag
            raw = self.git_raw(part, "ls-remote", "--exit-code", "origin", ref, ref + "^{}")
            tags = {line.split()[1]: line.split()[0] for line in raw.decode().splitlines()}
            require(ref in tags, "missing_tag")
            return tags.get(ref + "^{}", tags[ref])
        return self.git_raw(part, *args).decode().rstrip("\n")

    def sources(self, fetch=False):
        for p in ("api", "admin"):
            path = self.path(p)
            require(
                not path.is_symlink() and self.git(p, "rev-parse", "--show-toplevel") == str(path),
                "invalid_source",
            )
            repo = REPOS[p]
            url = self.git(p, "remote", "get-url", "origin").removesuffix(".git")
            require(
                url
                in (
                    f"https://github.com/{repo}",
                    f"git@github.com:{repo}",
                    f"ssh://git@ssh.github.com:443/{repo}",
                    f"ssh://git@github.com/{repo}",
                ),
                "unexpected_origin",
            )
            if fetch:
                require(not self.git(p, "status", "--porcelain"), "dirty_source")
                self.git_raw(
                    p,
                    "fetch",
                    "--no-tags",
                    "--no-write-fetch-head",
                    "--no-recurse-submodules",
                    "origin",
                    "refs/heads/main:refs/remotes/origin/main",
                    timeout=150,
                )
        if fetch:
            system_checks()

    def inspect(self):
        self.sources()
        require(not COMPOSE.is_symlink() and COMPOSE.is_file(), "invalid_compose")
        image = docker(
            "inspect", "-f", "{{.Id}} {{.Config.Image}} {{.Image}} {{.State.Status}}", "lumate-api"
        ).split()
        require(
            len(image) == 4
            and image[0] == compose("ps", "-q", "api")
            and image[3] == "running"
            and matches(IMAGE, image[1]),
            "api_container",
        )
        actual = {"ref": image[1], "digest": image[2]}
        check_image(actual)
        config = COMPOSE.read_bytes()
        config_for(config, image[1], image[1])
        sha = self.git("api", "rev-parse", "--verify", image[1].split(":")[1] + "^{commit}")
        require(matches(SHA, sha), "unknown_image_source")
        versions, hashes = {"api": sha}, {}
        for p in SITES:
            versions[p], hashes[p] = inspect_site(self.sites[p])
        return {
            "versions": versions,
            "image": actual,
            "hashes": hashes,
            "config": checksum(config),
            "schema": database(),
        }

    def online(self):
        health()
        for p in SITES:
            verify_public(p, self.sites[p] / "dist", self.urls[p])

    def build_api(self, rev):
        ref = "lumate-api:" + rev
        data = self.git_raw(
            "api",
            "archive",
            rev,
            ".dockerignore",
            "deploy/Dockerfile.prod",
            "go.mod",
            "go.sum",
            "cmd",
            "internal",
            "config.example.yaml",
        )
        # A failed attempt can leave a candidate. Reuse only an image labelled for that exact source.
        existing = docker("image", "ls", "-q", ref)
        if not existing:
            docker(
                "build",
                "--pull=false",
                "--label",
                "org.opencontainers.image.revision=" + rev,
                "-f",
                "deploy/Dockerfile.prod",
                "-t",
                ref,
                "-",
                data=data,
                timeout=1000,
                error="api_build",
            )
        label = docker(
            "image",
            "inspect",
            "--format",
            '{{index .Config.Labels "org.opencontainers.image.revision"}}',
            ref,
        )
        require(label == rev, "image_collision")
        return {"ref": ref, "digest": image_id(ref)}

    def build_site(self, part, rev, destination):
        # Do not silently discard private site customisations, or pass server secrets to npm.
        source = self.path(part) / ("frontend" if part == "student" else ".")
        for root in (source, self.sites[part]):
            for name in (".env", ".env.local", ".env.production", ".env.production.local"):
                require(not (root / name).exists(), "review_site_environment")
        other = "admin" if part == "student" else "student"
        tree = rev + (":frontend" if part == "student" else "")
        data = self.git_raw(part, "archive", tree)
        # DynamicUser and PrivateTmp give each build a disposable, unprivileged home.
        output = run(
            "systemd-run",
            "--quiet",
            "--wait",
            "--pipe",
            "--collect",
            "-p",
            "DynamicUser=yes",
            "-p",
            "PrivateTmp=yes",
            "-p",
            "ProtectHome=yes",
            "-p",
            "ProtectSystem=strict",
            "-p",
            "PrivateDevices=yes",
            "-p",
            "NoNewPrivileges=yes",
            "-p",
            "InaccessiblePaths=/var/www/lumate /var/lib/lumate-release /etc/lumate-release",
            "-p",
            "CPUQuota=120%",
            "-p",
            "MemoryMax=2G",
            "-p",
            "RuntimeMaxSec=780",
            "-p",
            "TasksMax=256",
            "-p",
            "LimitFSIZE=134217728",
            "--setenv=NPM_CONFIG_REGISTRY=" + self.registry,
            "--setenv=VITE_" + other.upper() + "_URL=" + self.urls[other],
            "/bin/bash",
            "--noprofile",
            "--norc",
            "-c",
            BUILD,
            data=data,
            timeout=810,
            error="site_build_" + part,
        )
        extract_dist(output, destination)
        check_build(part, destination, self.urls[other])
