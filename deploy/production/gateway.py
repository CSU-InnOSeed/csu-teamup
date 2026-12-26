"""This file is installed by an operator. SSH sudoers permits only the zero-argument wrapper."""

import json
import os
import signal
import sys
import syslog
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from host import Server
from policy import PARTS, Stop, require, revisions, validate
from release import Releases, lock


def main():
    os.umask(0o077)
    require(os.geteuid() == 0, "requires_installed_helper")
    os.chdir("/")
    if len(sys.argv) > 1:
        require(len(sys.argv) == 5 and sys.argv[1] in ("adopt", "reconcile"), "invalid_local_command")
        versions = revisions(dict(zip(PARTS, sys.argv[2:], strict=True)))
        with lock():
            operator = Server()
            operator.sources(fetch=True)
            return Releases(operator).adopt(versions, after_repair=sys.argv[1] == "reconcile")

    signal.alarm(12)
    line = sys.stdin.buffer.readline(4097)
    require(len(line) <= 4096 and line.endswith(b"\n"), "request_size")
    req = validate(json.loads(line))
    signal.alarm(0)
    # Loss of the caller must not terminate a transaction between two switches.
    signal.signal(signal.SIGHUP, signal.SIG_IGN)
    syslog.syslog(f"lumate {req['id']} {req['mode']} start")
    with lock():
        reply = Releases(Server()).process(req)
    syslog.syslog(f"lumate {req['id']} {reply['result']}")
    return reply


if __name__ == "__main__":
    try:
        response = main()
    except Exception as exc:  # noqa: BLE001 - sanitize all wire errors
        message = str(exc) if isinstance(exc, Stop) else "internal_failure"
        syslog.syslog(syslog.LOG_ERR, f"lumate {type(exc).__name__} {message}")
        print(json.dumps({"error": message}))
        raise SystemExit(1) from None
    print(json.dumps(response, separators=(",", ":")))
