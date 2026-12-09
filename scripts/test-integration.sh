#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
state="$(mktemp -d /tmp/teamup-it.XXXXXX)"
pg="$(pg_config --bindir)"
cleanup() {
  "$pg/pg_ctl" -D "$state/db" -m fast -w stop >/dev/null 2>&1 || true
  if [[ -S "$state/redis.sock" ]]; then
    redis-cli -s "$state/redis.sock" shutdown nosave >/dev/null 2>&1 || true
  fi
  rm -rf "$state"
}
trap cleanup EXIT
"$pg/initdb" -D "$state/db" -U teamup -A trust --no-locale -E UTF8 >/dev/null
"$pg/pg_ctl" -D "$state/db" -l "$state/postgres.log" -o "-h '' -k $state" -w start
"$pg/createdb" -h "$state" -U teamup teamup
redis-server --port 0 --unixsocket "$state/redis.sock" --unixsocketperm 700 --daemonize yes \
  --pidfile "$state/redis.pid" --logfile "$state/redis.log" --dir "$state" --save '' --appendonly no
for ((attempt=0;attempt<50;attempt++)); do
  [[ ! -S "$state/redis.sock" ]] || break
  sleep 0.1
done
cat > "$state/config.yaml" <<EOF
postgres_dsn: "host=$state user=teamup dbname=teamup sslmode=disable"
redis_url: "unix://$state/redis.sock"
EOF
go test -race -count=1 -v ./internal/bootstrap -args -teamup.test-config "$state/config.yaml"

"$pg/pg_dump" -h "$state" -U teamup -Fc teamup -f "$state/teamup.dump"
"$pg/createdb" -h "$state" -U teamup teamup_restore
"$pg/pg_restore" -h "$state" -U teamup --exit-on-error -d teamup_restore "$state/teamup.dump"
restored="$("$pg/psql" -h "$state" -U teamup -d teamup_restore -At -c \
  "SELECT count(*) FROM recruitments r WHERE (SELECT count(*) FROM memberships m WHERE m.recruitment_id=r.id AND m.left_at IS NULL AND m.role='OWNER' AND m.user_id=r.owner_id)=1")"
[[ "$restored" == "3" ]]
echo "PostgreSQL backup and restore verified"
