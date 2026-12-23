#!/usr/bin/env bash
set -euo pipefail
export PATH="$HOME/go/bin:$PATH"

# Проверяем SHA коммита: он используется в путях релиза и имени образа.
commit="${1:?commit is required}"
if [[ ! "$commit" =~ ^[0-9a-f]{40}$ ]]; then
  echo 'Invalid commit SHA' >&2
  exit 1
fi

base="$HOME/kvmm/BACK_2026_2_KVMM"
incoming="$HOME/.kvmm-ci/incoming/$commit"
release="$HOME/.kvmm-ci/releases/$commit"
# Убеждаемся, что на сервере есть конфигурация и оба архива этого запуска.
for path in "$base/deploy/.env" "$base/deploy/.env.postgres" "$base/deploy/postgres-exporter.env" "$incoming/image.tar.gz" "$incoming/release.tar.gz"; do
  test -f "$path" || { echo "Missing required file: $path" >&2; exit 1; }
done
# Архив образа может занимать сотни мегабайт. При выходе удаляем только
# загруженные файлы текущего запуска, сохраняя релиз и Docker-образы.
trap 'rm -f -- "$incoming/image.tar.gz" "$incoming/release.tar.gz"; rmdir -- "$incoming" 2>/dev/null || true' EXIT
command -v migrate >/dev/null || { echo 'Install golang-migrate on the server first' >&2; exit 1; }
command -v make >/dev/null
command -v docker >/dev/null

# По метке работающего PostgreSQL определяем имя существующего проекта Compose.
# Оно позволяет использовать его сети и постоянные тома при обновлении сервисов.
project="$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' kvmm-postgres)"
if [[ ! "$project" =~ ^[a-z0-9][a-z0-9_-]*$ ]]; then
  echo 'Cannot identify the running Compose project' >&2
  exit 1
fi
# Распаковываем конфигурацию коммита и подключаем существующие секреты сервера
# через символические ссылки, не копируя их в архив релиза.
mkdir -p "$release"
tar -xzf "$incoming/release.tar.gz" -C "$release"
for file in .env .env.postgres postgres-exporter.env; do
  ln -sfn "$base/deploy/$file" "$release/deploy/$file"
done
export CI_IMAGE="nexly/ci-backend:$commit"
compose=(docker compose -p "$project" -f "$release/compose.yaml" -f "$release/deploy/ci/compose.images.yaml")
"${compose[@]}" config -q

# Загружаем образ, собранный CI именно для этого коммита.
docker load -i "$incoming/image.tar.gz"
# Применяем миграции из текущего релиза с настройками базы из файлов на сервере.
# При ошибке make скрипт завершится до пересоздания контейнеров приложения.
make -s -C "$base" migrate-up MIGRATIONS_PATH="$release/db/migrations"

# Обновляем только сервисы бэкенда из загруженного образа; зависимости и тома
# не пересоздаются. Затем проверяем конфигурацию nginx и перечитываем её.
"${compose[@]}" up -d --no-build --no-deps --force-recreate auth relationship community onlineconf posts user
# После перехода оставляем старый контейнер остановленным для возможного отката.
# Проверяем метки, чтобы не затронуть контейнер другого проекта.
if docker inspect kvmm-backend >/dev/null 2>&1; then
  old_project="$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' kvmm-backend)"
  old_service="$(docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}}' kvmm-backend)"
  if [[ "$old_project" == "$project" && "$old_service" == 'backend' ]]; then
    docker stop kvmm-backend >/dev/null
  fi
fi
"${compose[@]}" exec -T nginx nginx -t
"${compose[@]}" exec -T nginx nginx -s reload
# Проверяем API через локальный nginx с доменным именем для проверки TLS, затем
# убеждаемся, что каждый контейнер запущен и не находится в цикле перезапуска.
curl -fsS --retry 8 --retry-all-errors --retry-delay 3 --max-time 10 -o /dev/null \
  --resolve 'nexlysocial.ru:443:127.0.0.1' 'https://nexlysocial.ru/api/communities/popular?limit=1'
for service in auth relationship community onlineconf posts user; do
  name="kvmm-$service"
  state="$(docker inspect -f '{{.State.Running}} {{.State.Restarting}}' "$name")"
  [[ "$state" == 'true false' ]] || { echo "Container $name is not running: $state" >&2; exit 1; }
done
echo "Backend deployed: $commit"
