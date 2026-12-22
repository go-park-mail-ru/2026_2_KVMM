#!/usr/bin/env bash
set -euo pipefail
export PATH="$HOME/go/bin:$PATH"

commit="${1:?commit is required}"
if [[ ! "$commit" =~ ^[0-9a-f]{40}$ ]]; then
  echo 'Invalid commit SHA' >&2
  exit 1
fi

base="$HOME/kvmm/BACK_2026_2_KVMM"
incoming="$HOME/.kvmm-ci/incoming/$commit"
release="$HOME/.kvmm-ci/releases/$commit"
for path in "$base/deploy/.env" "$base/deploy/.env.postgres" "$base/deploy/postgres-exporter.env" "$incoming/image.tar.gz" "$incoming/release.tar.gz"; do
  test -f "$path" || { echo "Missing required file: $path" >&2; exit 1; }
done
# The image archive can be hundreds of megabytes; remove only this run's uploads.
trap 'rm -f -- "$incoming/image.tar.gz" "$incoming/release.tar.gz"; rmdir -- "$incoming" 2>/dev/null || true' EXIT
command -v migrate >/dev/null || { echo 'Install golang-migrate on the server first' >&2; exit 1; }
command -v python3 >/dev/null
command -v docker >/dev/null

# The label identifies the existing Compose project and its persistent volumes.
project="$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' kvmm-postgres)"
if [[ ! "$project" =~ ^[a-z0-9][a-z0-9_-]*$ ]]; then
  echo 'Cannot identify the running Compose project' >&2
  exit 1
fi
mkdir -p "$release"
tar -xzf "$incoming/release.tar.gz" -C "$release"
for file in .env .env.postgres postgres-exporter.env; do
  ln -sfn "$base/deploy/$file" "$release/deploy/$file"
done
export CI_IMAGE="nexly/ci-backend:$commit"
compose=(docker compose -p "$project" -f "$release/compose.yaml" -f "$release/deploy/ci/compose.images.yaml")
"${compose[@]}" config -q

docker load -i "$incoming/image.tar.gz"
# Construct the URI without putting a password into CI output; special characters
# must be percent-encoded for golang-migrate.
python3 - "$release/db/migrations" <<'PY'
import json
import subprocess
import sys
from urllib.parse import quote

env = json.loads(subprocess.check_output(
    ['docker', 'inspect', '--format', '{{json .Config.Env}}', 'kvmm-postgres'], text=True))
values = dict(entry.split('=', 1) for entry in env if '=' in entry)
try:
    user, password, database = (values[key] for key in ('POSTGRES_USER', 'POSTGRES_PASSWORD', 'POSTGRES_DB'))
except KeyError as exc:
    raise SystemExit('Missing PostgreSQL environment variable: ' + str(exc)) from None
uri = 'postgresql://{}:{}@127.0.0.1:5432/{}?sslmode=disable'.format(
    quote(user, safe=''), quote(password, safe=''), quote(database, safe=''))
result = subprocess.run(['migrate', '-path', sys.argv[1], '-database', uri, 'up'], check=False)
if result.returncode:
    raise SystemExit('Migration failed; application containers were not updated')
PY

"${compose[@]}" up -d --no-build --no-deps --force-recreate auth backend community onlineconf posts user
"${compose[@]}" exec -T nginx nginx -t
"${compose[@]}" exec -T nginx nginx -s reload
curl -fsS --retry 8 --retry-all-errors --retry-delay 3 --max-time 10 -o /dev/null \
  --resolve 'nexlysocial.ru:443:127.0.0.1' 'https://nexlysocial.ru/api/communities/popular?limit=1'
for service in auth backend community onlineconf posts user; do
  name="kvmm-$service"
  state="$(docker inspect -f '{{.State.Running}} {{.State.Restarting}}' "$name")"
  [[ "$state" == 'true false' ]] || { echo "Container $name is not running: $state" >&2; exit 1; }
done
echo "Backend deployed: $commit"
