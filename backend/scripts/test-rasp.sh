#!/usr/bin/env bash
# Exercise policy, production hooks and real pgx/pg_dump/psql on disposable data.
set -euo pipefail

backend="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
audit_dir="$(mktemp -d "${TMPDIR:-/tmp}/sub2api-rasp.XXXXXX")"
go_version="$(awk '$1 == "go" { print $2; exit }' "$backend/go.mod")"
builder=
postgres=
cleanup() {
  rm -rf "$audit_dir"
  if [[ -n "$postgres" ]]; then docker rm -fv "$postgres" >/dev/null || true; fi
  if [[ -n "$builder" ]]; then docker rm -fv "$builder" >/dev/null || true; fi
}
trap cleanup EXIT
trap 'exit 130' INT TERM

# With a populated module volume the entire run can stay offline. Otherwise
# only the build container needs access to the module proxy.
mounts=(--mount "type=bind,src=$backend,dst=/src,readonly")
mounts+=(--mount "type=bind,src=$audit_dir,dst=/results")
if [[ -n "${RASP_GOMOD_VOLUME:-}" ]]; then
  docker volume inspect "$RASP_GOMOD_VOLUME" >/dev/null
  mounts+=(--network=none --mount "type=volume,src=$RASP_GOMOD_VOLUME,dst=/go/pkg/mod,readonly")
fi
if [[ -n "${RASP_GOBUILD_VOLUME:-}" ]]; then
  docker volume inspect "$RASP_GOBUILD_VOLUME" >/dev/null
  mounts+=(--mount "type=volume,src=$RASP_GOBUILD_VOLUME,dst=/root/.cache/go-build")
fi

builder="$(docker create --cpus=1 --memory=3g --memory-swap=3g --pids-limit=256 \
  -w /tmp/backend "${mounts[@]}" \
  -e GOMAXPROCS=2 -e GOMEMLIMIT=2200MiB -e GOTOOLCHAIN=local \
  -e 'GOFLAGS=-p=1 -mod=readonly -buildvcs=false' "golang:$go_version" sh -ec '
    # Keep every phase on one snapshot even if the checkout changes later.
    cp -R /src/go.mod /src/go.sum /src/internal /src/ent /src/migrations /src/resources .
    go test -race -count=1 ./internal/platform/rasp
    go test -tags=unit -count=1 -timeout=5m -run "Test(RASP|OpsSettingsSnapshotRASP)" \
      ./internal/platform/config ./internal/application/openaiws ./internal/application/update \
      ./internal/transport/http/handler ./internal/transport/http/handler/admin
    CGO_ENABLED=0 go test -tags=integration -c -o /results/pgsql.test ./internal/shared/pgsql
    CGO_ENABLED=0 go test -tags=unit -c -o /results/repository.test ./internal/infrastructure/repository
    /results/repository.test -test.v -test.run "^TestRASP" -test.skip "PostgresRoundTrip" -test.timeout 2m
  ')"
docker start -a "$builder"
[[ "$(docker inspect -f '{{.State.ExitCode}}' "$builder")" == 0 ]]

# The fixture has no network, uses the local Unix socket, and never sees a
# deployment DSN, host PostgreSQL port, source mount, or Docker socket.
postgres="$(docker run -d --network=none --cpus=0.5 --memory=512m --pids-limit=128 \
  --tmpfs /var/lib/postgresql:rw,size=256m -e POSTGRES_USER=rasp -e POSTGRES_DB=rasp \
  postgres:18-alpine sh -ec 'export POSTGRES_PASSWORD="$(head -c 32 /dev/urandom | base64)"; exec docker-entrypoint.sh postgres -c shared_buffers=32MB')"
for binary in pgsql.test repository.test; do
  docker cp "$audit_dir/$binary" "$postgres:/tmp/$binary"
done
docker exec -u postgres "$postgres" sh -ec '
  for i in $(seq 1 60); do
    if pg_isready -h 127.0.0.1 -U rasp -d rasp -q; then break; fi
    sleep 1
  done
  createdb -U rasp rasp_backup_test
  export GOMAXPROCS=1 RASP_TEST_LOCAL_PG_TOOLS=1
  export RASP_TEST_POSTGRES_DSN="host=/var/run/postgresql user=rasp dbname=rasp sslmode=disable"
  /tmp/pgsql.test -test.run "^TestRASPPostgres$" -test.v -test.timeout 1m
  /tmp/repository.test -test.run "^TestRASPDumperPostgresRoundTrip$" -test.v -test.timeout 1m
' | awk '
  {print}
  /^--- PASS: TestRASPPostgres / {pg=1}
  /^--- PASS: TestRASPDumperPostgresRoundTrip / {tools=1}
  END {exit !(pg && tools)}
'
