"""One-time console installation. Never run this from a web request or an Actions job."""

import argparse
import json
import os
import pwd
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

LIB = Path("/usr/local/lib/lumate-release")
PROGRAM = Path("/usr/local/sbin/lumate-release")
RULE = Path("/etc/sudoers.d/lumate-release")
SETTINGS = Path("/etc/lumate-release")
STATE = Path("/var/lib/lumate-release")
LOGIN = "lumate-deploy"
HOME = Path("/home") / LOGIN
RUNTIME = ["gateway.py", "host.py", "policy.py", "sites.py", "release.py"]
SUDOERS = 'lumate-deploy ALL=(root) NOPASSWD: /usr/local/sbin/lumate-release ""\n'
WRAPPER = """#!/bin/sh
set -eu
[ "$#" -eq 0 ]
exec /usr/bin/python3 -I -B /usr/local/lib/lumate-release/gateway.py
"""
FORCED = 'restrict,command="/usr/bin/sudo -n /usr/local/sbin/lumate-release" '


def check(condition, reason):
    if not condition:
        raise SystemExit(reason)


def install_file(path, data, mode):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as tmp:
        tmp.write(data.encode() if isinstance(data, str) else data)
        os.fchmod(tmp.fileno(), mode)
        os.fsync(tmp.fileno())
    os.replace(tmp.name, path)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--student-url", required=True)
    parser.add_argument("--admin-url", required=True)
    parser.add_argument("--registry", default="https://registry.npmjs.org/")
    parser.add_argument("--public-key", type=Path, required=True)
    parser.add_argument("--versions", nargs=3, required=True, metavar=("API", "STUDENT", "ADMIN"))
    args = parser.parse_args()
    check(os.geteuid() == 0 and sys.version_info >= (3, 12), "Requires root and Python >= 3.12")
    os.umask(0o077)
    for p in (LIB, PROGRAM, RULE, SETTINGS, STATE, HOME):
        check(not p.exists() and not p.is_symlink(), f"Existing installation or conflicting path: {p}")
    try:
        pwd.getpwnam(LOGIN)
    except KeyError:
        pass
    else:
        raise SystemExit("Deployment login already exists")
    for cmd in ("visudo", "systemd-run", "git", "docker", "sudo", "ssh-keygen", "runuser"):
        check(shutil.which(cmd), f"Missing {cmd}")
    check(Path("/home/ubuntu/.lumate-publish.lock").is_file(), "Check the shared manual lock first")
    urls = {"student": args.student_url, "admin": args.admin_url}
    check(all(re.fullmatch(r"https://[a-zA-Z0-9.-]+", v) for v in urls.values()), "Invalid origin")
    check(re.fullmatch(r"https://[a-zA-Z0-9.-]+(/[a-zA-Z0-9._/-]*)?", args.registry), "Invalid registry")
    check(all(re.fullmatch("[0-9a-f]{40}", v) for v in args.versions), "Expected three commit IDs")
    pub = args.public_key.read_text().strip()
    check(re.fullmatch(r"ssh-ed25519 [A-Za-z0-9+/=]{68}( [\w.@-]+)?", pub), "Expected one Ed25519 public key")
    subprocess.run(["ssh-keygen", "-lf", args.public_key], check=True)
    source = Path(__file__).resolve().parent
    files = {}
    for name in RUNTIME:
        check(not (source / name).is_symlink(), "Unexpected source link")
        files[name] = (source / name).read_bytes()
        compile(files[name], name, "exec")
    with tempfile.NamedTemporaryFile() as tmp:
        tmp.write(SUDOERS.encode())
        tmp.flush()
        subprocess.run(["visudo", "-cf", tmp.name], check=True)
    LIB.mkdir(mode=0o700)
    SETTINGS.mkdir(mode=0o700)
    STATE.mkdir(mode=0o700)
    for name, data in files.items():
        install_file(LIB / name, data, 0o600)
    install_file(SETTINGS / "settings.json", json.dumps({"urls": urls, "registry": args.registry}), 0o600)
    # Verify the entire baseline before granting login or sudo rights.
    subprocess.run(["/usr/bin/python3", "-I", "-B", LIB / "gateway.py", "adopt", *args.versions], check=True)
    install_file(PROGRAM, WRAPPER, 0o755)
    subprocess.run(
        [
            "useradd",
            "--system",
            "--no-create-home",
            "--home-dir",
            HOME,
            "--shell",
            "/bin/sh",
            "--user-group",
            LOGIN,
        ],
        check=True,
    )
    HOME.mkdir(mode=0o700)
    HOME.chmod(0o755)
    ssh = HOME / ".ssh"
    ssh.mkdir(mode=0o700)
    ssh.chmod(0o755)
    install_file(RULE, SUDOERS, 0o440)
    subprocess.run(["visudo", "-cq"], check=True)
    subprocess.run(["sudo", "-n", "-l", "-U", LOGIN], check=True)
    install_file(ssh / "authorized_keys", FORCED + pub + "\n", 0o644)
    print("Installed a restricted endpoint. No business service was restarted.")


if __name__ == "__main__":
    main()
