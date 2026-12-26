"""Verify live static trees and switch directories atomically on the same filesystem."""

import ctypes
import hashlib
import io
import json
import os
import re
import secrets
import shutil
import stat
import tarfile
import tempfile
import urllib.error
import urllib.request
from pathlib import Path

from policy import SHA, matches, require

SITES = {"student": "frontend", "admin": "admin-frontend"}
PREFIX = {"student": "", "admin": "/admin"}
MAX_BYTES = 128 * 1024 * 1024


def atomic(path, data, *, owner=None, mode=0o600):
    fd, name = tempfile.mkstemp(dir=path.parent)
    tmp = Path(name)
    try:
        with os.fdopen(fd, "wb") as dst:
            dst.write(data)
            if owner is not None:
                os.fchown(dst.fileno(), owner.st_uid, owner.st_gid)
                os.fchmod(dst.fileno(), stat.S_IMODE(owner.st_mode))
            else:
                os.chmod(tmp, mode)
            dst.flush()
            os.fsync(dst.fileno())
        os.replace(tmp, path)
        if os.name == "posix":
            dfd = os.open(path.parent, os.O_DIRECTORY)
            try:
                os.fsync(dfd)
            finally:
                os.close(dfd)
    finally:
        tmp.unlink(missing_ok=True)


def checksum(data):
    return hashlib.sha256(data).hexdigest()


def tree_hash(folder):
    require(folder.is_dir() and not folder.is_symlink(), "invalid_dist")
    total, manifest = 0, []
    for path in sorted(folder.rglob("*")):
        require(not path.is_symlink(), "symlink_in_dist")
        if path.is_dir():
            continue
        require(path.is_file() and path.stat().st_nlink == 1, "non_regular_asset")
        total += path.stat().st_size
        require(total <= MAX_BYTES, "dist_too_large")
        manifest.append((path.relative_to(folder).as_posix(), checksum(path.read_bytes())))
    require(manifest, "empty_dist")
    return checksum(json.dumps(manifest, separators=(",", ":")).encode())


def extract_dist(data, out):
    """Treat build output as untrusted. Never extract links, metadata, or paths outside dist."""
    total = 0
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:") as tar:
        for member in tar:
            require(member.name.isascii() or member.name.isprintable(), "invalid_filename")
            parts = member.name.rstrip("/").split("/")
            require(
                parts[0] == "dist"
                and not any(
                    x in ("", ".", "..") or "\\" in x or ":" in x or x.startswith(".") for x in parts
                ),
                "unsafe_asset_path",
            )
            dst = out.joinpath(*parts[1:])
            if member.isdir():
                dst.mkdir(mode=0o755, parents=True, exist_ok=True)
                continue
            total += member.size
            require(member.isreg() and total <= MAX_BYTES and len(parts) > 1, "unsafe_dist")
            dst.parent.mkdir(mode=0o755, parents=True, exist_ok=True)
            with dst.open("xb") as target:
                shutil.copyfileobj(tar.extractfile(member), target)
    tree_hash(out)


def swap_dirs(left, right):
    # Linux RENAME_EXCHANGE leaves one complete dist visible at all times.
    rename = ctypes.CDLL(None, use_errno=True).renameat2
    if rename(-100, os.fsencode(left), -100, os.fsencode(right), 2) != 0:
        raise OSError(ctypes.get_errno(), "atomic exchange failed")


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def download(url):
    request = urllib.request.Request(
        url, headers={"Cache-Control": "no-cache", "Accept-Encoding": "identity"}
    )
    try:
        reply = urllib.request.build_opener(NoRedirect, urllib.request.ProxyHandler({})).open(
            request, timeout=12
        )
    except urllib.error.HTTPError as err:
        reply = err
    with reply:
        return reply.code, reply.headers.get_content_type(), reply.read(16 * 1024 * 1024)


def health():
    for endpoint, expected in (("healthz", "ok"), ("readyz", "ready")):
        code, kind, data = download("http://127.0.0.1:18080/" + endpoint)
        require(
            code == 200 and kind == "application/json" and json.loads(data).get("status") == expected,
            "api_unhealthy",
        )


def assets(part, folder):
    html = (folder / "index.html").read_text(encoding="utf-8")
    paths = re.findall(r'(?:src|href)="(/[^"]+\.(?:js|css))"', html)
    require(
        any(p.endswith(".js") for p in paths) and any(p.endswith(".css") for p in paths),
        "missing_entry_assets",
    )
    for path in paths:
        require(matches(PREFIX[part] + r"/assets/[\w.-]+\.(?:js|css)", path), "asset_base")
        local = folder / path.removeprefix(PREFIX[part] + "/")
        require(local.is_file() and local.stat().st_size, "missing_asset")
        yield path, local


def check_build(part, folder, other_url):
    tree_hash(folder)
    list(assets(part, folder))
    scripts = [f.read_bytes() for f in (folder / "assets").glob("*.js")]
    require(any(other_url.encode() in js for js in scripts), "missing_production_url")
    for data in [*scripts, (folder / "index.html").read_bytes()]:
        require(
            not re.search(rb"(?:127\.0\.0\.1|localhost):(?:25931|25932|5173|4173)\b", data), "local_test_url"
        )


def verify_public(part, folder, url):
    prefix = PREFIX[part]
    pages = [prefix + "/"]
    if part == "admin":
        pages.append("/admin/verification-requests")
    for path in pages:
        code, mime, content = download(url + path)
        require(
            code == 200 and mime == "text/html" and content == (folder / "index.html").read_bytes(),
            "public_entry_mismatch",
        )
    for path, file in assets(part, folder):
        code, mime, content = download(url + path)
        allowed = {"text/css"} if path.endswith(".css") else {"text/javascript", "application/javascript"}
        require(code == 200 and mime in allowed and content == file.read_bytes(), "public_asset_mismatch")
    api = "/api/v1/me" if part == "student" else "/admin/api/v1/overview"
    code, mime, data = download(url + api)
    require(code == 401 and mime == "application/json" and isinstance(json.loads(data), dict), "api_route")


def inspect_site(site):
    live, marker = site / "dist", site / ".lumate-last"
    require(not site.is_symlink() and marker.is_file() and not marker.is_symlink(), "missing_receipt")
    saved = Path(marker.read_text().strip())
    require(
        saved.parent == site
        and matches(r"\.publish\.[A-Za-z0-9]{8}", saved.name)
        and saved.is_dir()
        and not saved.is_symlink(),
        "unsafe_receipt",
    )
    for file in ("revision", "entry.sha256"):
        require((saved / file).is_file() and not (saved / file).is_symlink(), "unsafe_receipt")
    rev = (saved / "revision").read_text().strip()
    require(matches(SHA, rev), "invalid_receipt")
    digest = tree_hash(live)
    require(
        (saved / "entry.sha256").read_text().rstrip("\n")
        == checksum((live / "index.html").read_bytes()) + "  " + str(live / "index.html"),
        "entry_hash",
    )
    return rev, digest


def prepare_switch(site, source, revision):
    live, marker = site / "dist", site / ".lumate-last"
    old = marker.read_bytes()
    meta = marker.stat()
    save = site / (".publish." + secrets.token_hex(4))
    save.mkdir(0o700)
    try:
        stage = save / "previous"
        shutil.copytree(source, stage)
        require(tree_hash(source) == tree_hash(stage), "staging_copy")
        for p in [stage, *stage.rglob("*")]:
            p.chmod(0o755 if p.is_dir() else 0o644)
            os.chown(p, meta.st_uid, meta.st_gid)
        (save / "revision").write_text(revision + "\n")
        (save / "prior.receipt").write_bytes(old)
        entry = checksum((stage / "index.html").read_bytes()) + "  " + str(live / "index.html")
        (save / "entry.sha256").write_text(entry + "\n")
        # Preserve the existing administrator's WebShell recovery access.
        for path in (save / "revision", save / "entry.sha256", save / "prior.receipt", save):
            os.chown(path, meta.st_uid, meta.st_gid)
    except Exception:
        shutil.rmtree(save)
        raise
    return {"site": site, "save": save, "marker": old, "owner": meta, "swapped": False}


def switch_site(item):
    site, save = item["site"], item["save"]
    swap_dirs(site / "dist", save / "previous")
    item["swapped"] = True
    atomic(site / ".lumate-last", (str(save) + "\n").encode(), owner=item["owner"])


def undo_site(item):
    if item["swapped"]:
        site = item["site"]
        swap_dirs(site / "dist", item["save"] / "previous")
        item["swapped"] = False
        atomic(site / ".lumate-last", item["marker"], owner=item["owner"])
