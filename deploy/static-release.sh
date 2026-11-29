#!/usr/bin/env bash
# 调用方持有部署锁。目录均只存公开构建产物。
: "${STATIC_ROOT:=/srv/rendering-cms}"
: "${CMS_SITE_HOST:=cms.zhomboin.com}"

frontend_release() {
  local digest
  [[ "$DEPLOY_IMAGE_TAG" =~ ^commit-[0-9a-f]{40}$ ]] || return 1
  digest=$(docker image inspect --format '{{.Id}}' "rendering-cms-platform-frontend:$DEPLOY_IMAGE_TAG") || return 1
  [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] || return 1
  printf '%s/releases/%s-%s\n' "$STATIC_ROOT" "$DEPLOY_IMAGE_TAG" "${digest#sha256:}"
}

install_assets() (
  local src="$1" asset dest
  # 只以完整文件为单位加入共享资源；同名文件必须具有相同内容。
  local files=()
  shopt -s globstar nullglob
  files=("$src"/**/*)
  [[ ${#files[@]} -gt 0 ]] || return 1
  for asset in "${files[@]}"; do
    [[ -f "$asset" ]] || continue
    dest="$STATIC_ROOT/assets/${asset#"$src/"}"
    install -d -m 0755 "$(dirname "$dest")" || return 1
    if [[ -e "$dest" ]]; then
      cmp -s "$asset" "$dest" || { echo "静态资源同名但内容不同：$dest" >&2; return 1; }
    else
      ln -- "$asset" "$dest" || return 1
    fi
  done
)

prepare_frontend() (
  set -o pipefail
  local release stage cid=""
  release=$(frontend_release) || return 1
  if [[ -s "$release/index.html" ]]; then
    return 0
  fi
  install -d -m 0755 "$STATIC_ROOT" "$STATIC_ROOT/releases" "$STATIC_ROOT/assets" || return 1
  stage=$(mktemp -d "$STATIC_ROOT/releases/.prepare.XXXXXXXX") || return 1
  cleanup_stage() {
    local status=$?
    if [[ -n "$cid" ]]; then docker rm -v "$cid" >/dev/null || status=1; fi
    rm -rf -- "$stage" || status=1
    exit "$status"
  }
  trap cleanup_stage EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  cid=$(docker create --network none "rendering-cms-platform-frontend:$DEPLOY_IMAGE_TAG" /unused) || return 1
  docker cp "$cid:/dist/." "$stage/" || return 1
  [[ -s "$stage/index.html" && -d "$stage/assets" ]] || return 1
  # 只允许普通文件与目录，避免链接使 Nginx 读取公开目录外的文件。
  local unexpected
  unexpected=$(find "$stage" ! -type f ! -type d -print -quit) || return 1
  [[ -z "$unexpected" ]] || return 1
  chmod -R a+rX "$stage" || return 1
  install_assets "$stage/assets" || return 1
  mv -T -- "$stage" "$release" || return 1
)

activate_frontend() (
  local release tmp
  release=$(frontend_release) || return 1
  [[ -s "$release/index.html" ]] || return 1
  tmp=$(mktemp -d "$STATIC_ROOT/.switch.XXXXXXXX") || return 1
  trap 'rm -rf -- "$tmp"' EXIT
  ln -s "$release" "$tmp/current" || return 1
  mv -Tf -- "$tmp/current" "$STATIC_ROOT/current"
)

origin_get() {
  local tls=()
  if [[ -n "${CMS_ORIGIN_CA:-}" ]]; then tls=(--cacert "$CMS_ORIGIN_CA"); fi
  curl --silent --show-error --fail --max-time 5 --noproxy '*' \
    --resolve "$CMS_SITE_HOST:443:127.0.0.1" "${tls[@]}" "https://$CMS_SITE_HOST$1"
}

verify_frontend() (
  set -o pipefail
  local release entry
  release=$(frontend_release) || return 1
  [[ "$(readlink -f "$STATIC_ROOT/current")" == "$release" ]] || return 1
  entry=$(sed -n 's|.*<script[^>]*src="\(/assets/[^"]*\.js\)".*|\1|p' "$release/index.html") || return 1
  [[ "$entry" == /assets/*.js && -s "$release$entry" ]] || return 1
  origin_get /login | cmp -s - "$release/index.html" || return 1
  origin_get "$entry" | cmp -s - "$release$entry" || return 1
  origin_get /api/v1/health | grep -Eq '"status"[[:space:]]*:[[:space:]]*"ok"'
)

# 前端与后端均以同一提交标签导出；回退优先复用本机的两份产物。
prepare_saved_release() {
  if ! docker image inspect "rendering-cms-platform-backend:$DEPLOY_IMAGE_TAG" \
    "rendering-cms-platform-frontend:$DEPLOY_IMAGE_TAG" >/dev/null 2>&1; then
    compose_build || return 1
  fi
  prepare_frontend
}

start_release() {
  compose up -d --no-build --pull never backend || return 1
  wait_health || return 1
  activate_frontend || return 1
  verify_frontend
}

record_release() (
  local commit="$1" previous="$2" temp
  if [[ "$commit" == "$previous" ]]; then
    previous=$(sed -n 's/^PREVIOUS_SUCCESS_COMMIT=//p' "$STATE_FILE" 2>/dev/null || true)
  fi
  temp=$(mktemp "$STATE_FILE.XXXXXXXX") || return 1
  trap 'rm -f -- "$temp"' EXIT
  printf 'LAST_SUCCESS_COMMIT=%s\nLAST_SUCCESS_AT=%s\nPREVIOUS_SUCCESS_COMMIT=%s\nLAST_IMAGE_TAG=%s\n' \
    "$commit" "$(date -Is)" "$previous" "$DEPLOY_IMAGE_TAG" > "$temp" || return 1
  mv -Tf -- "$temp" "$STATE_FILE"
)

# 首次部署、受控切换及恢复可单独执行每个步骤。
if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  set -euo pipefail
  config=${DEPLOY_ENV_FILE:-/etc/rendering-cms/deploy.env}
  if [[ -r "$config" ]]; then source "$config"; fi
  DEPLOY_IMAGE_TAG=${2:?需要指定 commit-完整提交号}
  : "${LOCK_DIR:=/var/lock/rendering-cms}" "${STATE_DIR:=/var/lib/rendering-cms}"
  mkdir -p "$LOCK_DIR"
  exec 9>"$LOCK_DIR/deploy.lock"
  flock -n 9 || { echo "部署锁正在使用" >&2; exit 1; }
  case "${1:-}" in
    prepare) prepare_frontend ;;
    import-assets)
      # 入口交接前保留在线浏览器可能继续请求的分块。
      release=$(frontend_release)
      test -s "$release/index.html"
      stage=$(mktemp -d "$STATIC_ROOT/.import.XXXXXXXX")
      trap 'rm -rf -- "$stage"' EXIT
      docker cp rendering-cms-frontend:/usr/share/nginx/html/assets/. "$stage/"
      unexpected=$(find "$stage" ! -type f ! -type d -print -quit)
      test -z "$unexpected"
      chmod -R a+rX "$stage"
      install_assets "$stage"
      ;;
    activate) activate_frontend ;;
    verify) verify_frontend ;;
    register)
      # 首次切换完成后登记基线；与自动发布、手动回滚互斥。
      mkdir -p "$STATE_DIR"
      repo=$(realpath "${APP_DIR:-$(dirname "$0")/..}")
      commit=$(git -c safe.directory="$repo" -C "$repo" rev-parse HEAD)
      [[ "$DEPLOY_IMAGE_TAG" == "commit-$commit" ]]
      expected=$(docker image inspect --format '{{.Id}}' "rendering-cms-platform-backend:$DEPLOY_IMAGE_TAG")
      actual=$(docker inspect --format '{{if .State.Running}}{{.Image}}{{end}}' rendering-cms-backend)
      [[ -n "$expected" && "$actual" == "$expected" ]]
      verify_frontend
      STATE_FILE="$STATE_DIR/deploy-state.env"
      record_release "$commit" ""
      ;;
    *) echo "用法：bash deploy/static-release.sh prepare|import-assets|activate|verify|register commit-完整提交号" >&2; exit 2 ;;
  esac
fi
