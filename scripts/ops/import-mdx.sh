#!/usr/bin/env bash
set -Eeuo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
DEPLOY_DIR="$REPO_ROOT/deploy"
ENV_FILE="${PRODUCTION_ENV_FILE:-/etc/rendering-cms/production.env}"
COMPOSE_FILE="$DEPLOY_DIR/docker-compose.prod.yml"
GO_IMAGE="${GO_IMAGE:-golang:1.26.11-alpine}"
SOURCE_DIR=""
AUTHOR_EMAIL=""
DRY_RUN=0

usage() {
  cat <<'USAGE'
Usage:
  scripts/ops/import-mdx.sh --source /srv/rendering/content/posts [--author-email author@example.com] [--dry-run]

说明：
  生产 DATABASE_URL 中的 postgres 主机名只在 Docker 网络内可解析。
  本脚本会在 rendering_cms Docker 网络内启动临时 Go 容器执行导入工具。
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --source)
      SOURCE_DIR="${2:-}"
      shift 2
      ;;
    --author-email)
      AUTHOR_EMAIL="${2:-}"
      shift 2
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$SOURCE_DIR" ]]; then
  echo "missing --source" >&2
  usage >&2
  exit 2
fi

if [[ ! -d "$SOURCE_DIR" ]]; then
  echo "source directory does not exist: $SOURCE_DIR" >&2
  exit 1
fi

SOURCE_ABS="$(realpath "$SOURCE_DIR")"

docker_options=()
args=(go run ./cmd/import-mdx -source /mdx-posts)
if [[ "$DRY_RUN" -eq 1 ]]; then
  args+=(-dry-run)
else
  if [[ ! -r "$ENV_FILE" ]]; then
    echo "生产配置不可读：$ENV_FILE" >&2
    exit 1
  fi
  # 使用 Compose 解析生产配置，只向导入进程传递所需连接串。
  compose=(docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE")
  DATABASE_URL=$("${compose[@]}" config --environment | sed -n 's/^DATABASE_URL=//p')
  : "${DATABASE_URL:?生产配置缺少 DATABASE_URL}"
  export DATABASE_URL
  "${compose[@]}" ps postgres >/dev/null
  docker_options=(--network rendering_cms -e DATABASE_URL)
fi
if [[ -n "$AUTHOR_EMAIL" ]]; then
  args+=(-author-email "$AUTHOR_EMAIL")
fi

docker run --rm \
  "${docker_options[@]}" \
  -v "$REPO_ROOT/backend:/workspace/backend:ro" \
  -v "$SOURCE_ABS:/mdx-posts:ro" \
  -v rendering_cms_go_pkg_mod:/go/pkg/mod \
  -v rendering_cms_go_build_cache:/root/.cache/go-build \
  -w /workspace/backend \
  "$GO_IMAGE" \
  "${args[@]}"
