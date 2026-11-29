#!/usr/bin/env bash
# 使用生产构建定义验证从静态镜像到宿主机目录的实际交付过程。
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p temp
scratch=$(mktemp -d "$PWD/temp/static-artifact.XXXXXXXX")
export LOCK_DIR="$scratch/locks" STATIC_ROOT="$scratch/site" DEPLOY_ENV_FILE="$scratch/no-env"
test_id=$(printf '%s' "$scratch" | sha1sum | cut -d' ' -f1)
export APP_IMAGE_TAG="commit-$test_id"
artifact="rendering-cms-platform-frontend:$APP_IMAGE_TAG"
cleanup() {
  docker image rm "$artifact" >/dev/null 2>&1 || true
  rm -rf -- "$scratch"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
compose=(docker compose --env-file deploy/production.env.example -f deploy/docker-compose.prod.yml)
[[ "$("${compose[@]}" config --services | sort)" == $'backend\npostgres' ]]
"${compose[@]}" -f deploy/docker-compose.artifacts.yml build frontend
bash deploy/static-release.sh prepare "$APP_IMAGE_TAG"
bash deploy/static-release.sh activate "$APP_IMAGE_TAG"
entry=$(sed -n 's|.*<script[^>]*src="\(/assets/[^"]*\.js\)".*|\1|p' "$STATIC_ROOT/current/index.html")
test -s "$STATIC_ROOT/current$entry"
cmp "$STATIC_ROOT/current$entry" "$STATIC_ROOT$entry"
test -s "$STATIC_ROOT/current/logo/rendering-woodcut-64.png"
test -z "$(docker ps -aq --filter "ancestor=$artifact")"
bash deploy/static-release.sh prepare "$APP_IMAGE_TAG"
test "$(find "$STATIC_ROOT/releases" -mindepth 1 -maxdepth 1 -type d | wc -l)" = 1
