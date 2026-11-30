#!/usr/bin/env bash
#
# Rendering CMS Platform 自动部署脚本。
#
# 由 cms-rendering-deploy.service（systemd oneshot）定时触发，也可手动执行。
# 流程与 docs/operations/deployment.md 的手动发布 SOP 保持一致：
#   1. flock 防并发；
#   2. git fetch 并比较本地与远端提交，无更新直接退出；
#   3. git pull --ff-only；
#   4. docker compose build；
#   5. 备份 PostgreSQL 到 /var/lib/rendering-cms/backups/；
#   6. 执行 migration（--profile migrate）；
#   7. 启动后端、原子切换前端目录并核对源站；
#   8. 健康检查 HEALTH_URL；
#   9. 失败时按阶段恢复成功提交及对应的后端和静态目录。
#
# 退出码：0 = 部署成功或无需部署；1 = 部署失败（含自动回滚后的失败）。
#
# 用法：
#   deploy/auto-deploy.sh           # 常规定时触发
#   deploy/auto-deploy.sh --force   # 无新提交也强制重新构建部署

set -Eeuo pipefail
umask 027

# ---------------------------------------------------------------------------
# 配置加载：/etc/rendering-cms/deploy.env 优先，未设置的项目使用默认值。
# ---------------------------------------------------------------------------
DEPLOY_ENV_FILE="${DEPLOY_ENV_FILE:-/etc/rendering-cms/deploy.env}"
# shellcheck disable=SC1090
[ -r "$DEPLOY_ENV_FILE" ] && . "$DEPLOY_ENV_FILE"

: "${APP_DIR:=/opt/rendering-cms-platform}"
: "${GIT_REMOTE:=origin}"
: "${GIT_BRANCH:=main}"
: "${COMPOSE_FILE:=deploy/docker-compose.prod.yml}"
: "${PRODUCTION_ENV_FILE:=/etc/rendering-cms/production.env}"
: "${LOG_DIR:=/var/log/rendering-cms}"
: "${STATE_DIR:=/var/lib/rendering-cms}"
: "${BACKUP_DIR:=/var/lib/rendering-cms/backups}"
: "${LOCK_DIR:=/var/lock/rendering-cms}"
: "${HEALTH_URL:=http://127.0.0.1:3001/api/v1/health}"
: "${HEALTH_RETRIES:=12}"
: "${HEALTH_INTERVAL:=5}"
: "${BACKUP_KEEP:=14}"
: "${AUTO_ROLLBACK:=true}"
: "${PRUNE_IMAGES:=false}"
: "${NOTIFY_WEBHOOK:=}"

# 备份保留数必须是正整数，防止误配置（如 0）时把备份全部清掉
if ! [[ "$BACKUP_KEEP" =~ ^[1-9][0-9]*$ ]]; then
  BACKUP_KEEP=14
fi

FORCE_DEPLOY=false
[ "${1:-}" = "--force" ] && FORCE_DEPLOY=true

STATE_FILE="$STATE_DIR/deploy-state.env"
LOCK_FILE="$LOCK_DIR/deploy.lock"

# COMPOSE_FILE 支持相对 APP_DIR 的写法
[[ "$COMPOSE_FILE" = /* ]] || COMPOSE_FILE="$APP_DIR/$COMPOSE_FILE"

# ---------------------------------------------------------------------------
# 日志：追加写入 /var/log/rendering-cms/deploy.log（单一文件，logrotate 负责
# 轮转、压缩和删除），同时输出 stdout（进 journald，journalctl 可按次检索）。
# 不使用"每次运行一个时间戳文件"的写法：logrotate 对该模式只改名不删除，
# 文件数会随每小时检查无限增长。
# ---------------------------------------------------------------------------
mkdir -p "$LOG_DIR" "$STATE_DIR" "$BACKUP_DIR" "$LOCK_DIR"
LOG_FILE="$LOG_DIR/deploy.log"
# 保存原输出端，退出时先关闭日志写端，再等待消费者排空，避免 systemd 清理末行。
exec {LOG_STDOUT_FD}>&1 {LOG_STDERR_FD}>&2
exec > >(tee -a "$LOG_FILE") 2>&1
LOG_TEE_PID=$!

finish_logging() {
  local status=$?
  trap - EXIT ERR
  exec 1>&"$LOG_STDOUT_FD" 2>&"$LOG_STDERR_FD"
  exec {LOG_STDOUT_FD}>&- {LOG_STDERR_FD}>&-
  wait "$LOG_TEE_PID" || true
  exit "$status"
}
trap finish_logging EXIT

log() { printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$*"; }

trap 'log "意外错误：脚本第 ${LINENO} 行执行失败"' ERR

# ---------------------------------------------------------------------------
# 工具函数
# ---------------------------------------------------------------------------

# 以 Git 仓库属主身份执行命令，避免 root 拉取后在仓库里留下 root 属主文件。
REPO_OWNER="$(stat -c '%U' "$APP_DIR" 2>/dev/null || echo root)"
as_repo_user() {
  if [ "$(id -u)" -eq 0 ] && [ "$REPO_OWNER" != "root" ] && id "$REPO_OWNER" >/dev/null 2>&1; then
    runuser -u "$REPO_OWNER" -- "$@"
  else
    "$@"
  fi
}

git_cmd() { as_repo_user git -C "$APP_DIR" "$@"; }

compose() {
  if [[ -n "${DEPLOY_IMAGE_TAG:-}" ]]; then
    APP_IMAGE_TAG="$DEPLOY_IMAGE_TAG" docker compose --env-file "$PRODUCTION_ENV_FILE" -f "$COMPOSE_FILE" "$@"
  else
    docker compose --env-file "$PRODUCTION_ENV_FILE" -f "$COMPOSE_FILE" "$@"
  fi
}

# shellcheck source=deploy/build-images.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/build-images.sh"
source "$(dirname -- "${BASH_SOURCE[0]}")/static-release.sh"
ARTIFACT_COMPOSE_FILE="$APP_DIR/deploy/docker-compose.artifacts.yml"

# 可选 webhook 通知；未配置时为空操作，不影响退出码。
notify() {
  local escaped
  [ -n "$NOTIFY_WEBHOOK" ] || return 0
  escaped="${1//\\/\\\\}"
  escaped="${escaped//\"/\\\"}"
  curl -fsS -m 10 -X POST -H 'Content-Type: application/json' \
    -d "{\"text\": \"$escaped\"}" "$NOTIFY_WEBHOOK" >/dev/null 2>&1 ||
    log "警告：通知 webhook 调用失败"
  return 0
}

die_preflight() {
  log "预检查失败：$1"
  exit 1
}

postgres_running() {
  local id
  id="$(compose ps -q postgres 2>/dev/null || true)"
  [ -n "$id" ] || return 1
  [ "$(docker inspect -f '{{.State.Running}}' "$id" 2>/dev/null || true)" = "true" ]
}

backup_postgres() (
  local file partial bytes
  umask 077
  partial=$(mktemp "$BACKUP_DIR/.pgdump.XXXXXXXX") || return 1
  trap 'rm -f -- "$partial"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  file="$BACKUP_DIR/rendering-cms-$(date +%Y%m%d-%H%M%S)-${partial##*.}.sql.gz"
  # 本函数由条件调用，不能依赖 set -e；pipefail 会捕获导出或压缩失败。
  if ! compose exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' | gzip >"$partial"; then
    log "错误：PostgreSQL 导出或压缩失败"
    return 1
  fi
  # 完整解压同时校验 gzip 校验码和 SQL 字节数，避免空导出登记为可用备份。
  bytes="$(gzip -dc -- "$partial" | wc -c)" || {
    log "错误：备份文件解压校验失败"
    return 1
  }
  [ "$bytes" -gt 0 ] || {
    log "错误：PostgreSQL 导出内容为空"
    return 1
  }
  chmod 600 "$partial" || {
    log "错误：备份文件权限设置失败"
    return 1
  }
  ln -- "$partial" "$file" || {
    log "错误：无法登记已校验的备份：$file"
    return 1
  }
  log "PostgreSQL 备份完成：$file（$(du -h "$file" | cut -f1)）"
)

prune_backups() {
  local old
  # 自动 .sql.gz 与手动放入的未压缩 .sql 一起按修改时间排序保留
  # shellcheck disable=SC2012
  mapfile -t old < <(ls -1t "$BACKUP_DIR"/rendering-cms-*.sql.gz "$BACKUP_DIR"/rendering-cms-*.sql 2>/dev/null | tail -n +"$((BACKUP_KEEP + 1))" || true)
  [ "${#old[@]}" -eq 0 ] && return 0
  rm -f -- "${old[@]}"
  log "已清理过期备份 ${#old[@]} 个（保留最近 $BACKUP_KEEP 个）"
}

wait_health() {
  local i
  for ((i = 1; i <= HEALTH_RETRIES; i++)); do
    if curl --noproxy '*' -fsS -m 5 "$HEALTH_URL" >/dev/null 2>&1; then
      log "健康检查通过：$HEALTH_URL"
      return 0
    fi
    log "健康检查未通过（第 $i/$HEALTH_RETRIES 次），${HEALTH_INTERVAL}s 后重试"
    sleep "$HEALTH_INTERVAL"
  done
  log "健康检查失败：连续 $HEALTH_RETRIES 次无法访问 $HEALTH_URL"
  return 1
}

# 同提交重建失败时恢复构建前记录的镜像标签。
# 只回退应用代码，绝不自动回滚数据库（见 docs/operations/auto-deploy.md）。
restore_previous_tags() {
  if [[ -n "$PREVIOUS_FRONTEND_IMAGE" ]]; then
    docker image tag "$PREVIOUS_FRONTEND_IMAGE" "rendering-cms-platform-frontend:$DEPLOY_IMAGE_TAG" || return 1
    docker image tag "$PREVIOUS_BACKEND_IMAGE" "rendering-cms-platform-backend:$DEPLOY_IMAGE_TAG" || return 1
  fi
}

rollback_code() {
  log "开始代码回滚：git reset --hard $PREV_COMMIT"
  git_cmd reset --hard "$PREV_COMMIT" || return 1
  DEPLOY_IMAGE_TAG="commit-$PREV_COMMIT"
  restore_previous_tags || return 1
  if [[ "$RUNTIME_CHANGED" != true ]]; then
    log "代码回滚完成，已保留正在运行的后端和前端目录。"
    return 0
  fi
  prepare_saved_release || return 1
  start_release || {
    log "回滚后健康检查仍未通过，请立即人工介入"
    return 1
  }
  log "代码回滚完成，服务已恢复到 $PREV_COMMIT"
}

deploy_failed() {
  local stage="$1"
  log "部署失败：$stage（目标提交 $NEW_COMMIT）"
  if [ "$AUTO_ROLLBACK" = "true" ]; then
    if rollback_code; then
      notify "Rendering CMS 自动部署失败已自动回滚：$stage（目标 $NEW_COMMIT），当前运行 $PREV_COMMIT"
    else
      notify "Rendering CMS 自动部署失败且回滚异常：$stage（目标 $NEW_COMMIT），请人工介入"
    fi
  else
    notify "Rendering CMS 自动部署失败（AUTO_ROLLBACK=false）：$stage（目标 $NEW_COMMIT）"
  fi
  log "==== 部署失败 ===="
  exit 1
}

# migration 失败的数据库可能处于 dirty 状态：只回退代码、保持现有容器运行，
# 不自动重建重启，避免旧后端撞上未完成的 schema 变更。
deploy_failed_migrate() {
  log "部署失败：migration 执行失败，数据库可能处于 dirty 状态。"
  log "已按安全策略仅回退代码、不重启容器；请按 docs/operations/restore.md 排查数据库。"
  git_cmd reset --hard "$PREV_COMMIT" || log "警告：代码回退失败，请手动 git reset --hard $PREV_COMMIT"
  restore_previous_tags || log "警告：回退镜像标签恢复失败"
  notify "Rendering CMS 自动部署失败（migration，目标 $NEW_COMMIT）：数据库可能 dirty，需人工处理"
  log "==== 部署失败 ===="
  exit 1
}

# ---------------------------------------------------------------------------
# 主流程
# ---------------------------------------------------------------------------
log "==== Rendering CMS 自动部署开始（force=$FORCE_DEPLOY，PID=$$）===="

# 1. 防并发锁：手工执行与定时触发共用同一把锁
exec 9>"$LOCK_FILE"
if ! flock -n 9; then
  log "已有部署正在进行（锁 $LOCK_FILE 被占用），本次跳过。"
  exit 0
fi

# 2. 预检查
command -v docker >/dev/null 2>&1 || die_preflight "服务器未安装 docker"
docker compose version >/dev/null 2>&1 || die_preflight "docker compose 不可用"
command -v curl >/dev/null 2>&1 || die_preflight "服务器未安装 curl"
command -v flock >/dev/null 2>&1 || die_preflight "服务器缺少 flock（util-linux）"
[ -d "$APP_DIR/.git" ] || die_preflight "应用目录不是 Git 仓库：$APP_DIR"
[ -r "$PRODUCTION_ENV_FILE" ] || die_preflight "缺少生产环境变量文件：$PRODUCTION_ENV_FILE（参考 deploy/production.env.example）"
git_cmd remote get-url "$GIT_REMOTE" >/dev/null 2>&1 || die_preflight "Git remote '$GIT_REMOTE' 不存在，服务器无法拉取代码"

# 3. 拉取远端并比较提交
if ! git_cmd fetch "$GIT_REMOTE" "$GIT_BRANCH"; then
  log "git fetch 失败：请检查服务器 Git 凭据（deploy key / SSH key）与网络。"
  exit 1
fi

LOCAL_COMMIT="$(git_cmd rev-parse HEAD)"
REMOTE_COMMIT="$(git_cmd rev-parse "$GIT_REMOTE/$GIT_BRANCH")"

LAST_SUCCESS=$(sed -n 's/^LAST_SUCCESS_COMMIT=//p' "$STATE_FILE" 2>/dev/null || true)
if [[ "$LOCAL_COMMIT" == "$REMOTE_COMMIT" && "${LAST_SUCCESS:-$LOCAL_COMMIT}" == "$LOCAL_COMMIT" ]] && [ "$FORCE_DEPLOY" = "false" ]; then
  log "远端无新提交（HEAD=$LOCAL_COMMIT），本次不部署。"
  exit 0
fi

# 4. 工作区必须干净（忽略未跟踪文件），避免覆盖服务器上的本地改动
if [ -n "$(git_cmd status --porcelain --untracked-files=no)" ]; then
  log "检测到 $APP_DIR 存在未提交的本地改动，为避免覆盖已中止部署。请手动处理后重试。"
  git_cmd status --short --untracked-files=no || true
  exit 1
fi

# 自动部署只维护已初始化数据库；状态未知时不拉取应用、构建或迁移。
if ! postgres_running; then
  log "数据库状态无法确认：需要正在运行的 PostgreSQL 和有效备份，部署已中止。"
  exit 1
fi

PREV_COMMIT="${LAST_SUCCESS:-$LOCAL_COMMIT}"
RUNTIME_CHANGED=false
if ! git_cmd cat-file -e "$PREV_COMMIT:deploy/docker-compose.artifacts.yml"; then
  die_preflight "首次切换须按系统 Nginx 切换手册执行，以保留原服务的回退入口。"
fi
NEW_COMMIT="$REMOTE_COMMIT"
DEPLOY_IMAGE_TAG="commit-$NEW_COMMIT"

# 同提交强制重建也可能更换构建配置。记录运行中确切的镜像以便失败时恢复。
PREVIOUS_FRONTEND_IMAGE=""
PREVIOUS_BACKEND_IMAGE=""
if [[ "$PREV_COMMIT" == "$NEW_COMMIT" ]]; then
  running_release=$(readlink -e "$STATIC_ROOT/current") || die_preflight "当前静态目录不可读"
  release_name=${running_release##*/}
  [[ "$release_name" =~ ^commit-$PREV_COMMIT-([0-9a-f]{64})$ ]] || die_preflight "当前静态目录与成功记录不符"
  PREVIOUS_FRONTEND_IMAGE="sha256:${BASH_REMATCH[1]}"
  PREVIOUS_BACKEND_IMAGE=$(docker inspect --format '{{.Image}}' rendering-cms-backend) || die_preflight "运行中的后端镜像不可读"
  docker image inspect "$PREVIOUS_FRONTEND_IMAGE" "$PREVIOUS_BACKEND_IMAGE" >/dev/null || die_preflight "本次重建缺少回退镜像"
fi

log "检测到新提交：$PREV_COMMIT -> $NEW_COMMIT"
log "待发布提交："
git_cmd log --oneline --no-decorate "$PREV_COMMIT..$NEW_COMMIT" || true

# 5. 按固定 SOP 依次执行：pull -> build -> backup -> migrate -> up -> health
git_cmd pull --ff-only "$GIT_REMOTE" "$GIT_BRANCH" || deploy_failed "git pull 失败（非快进或网络异常）"

if [[ "$(git_cmd rev-parse HEAD)" != "$NEW_COMMIT" ]]; then
  deploy_failed "拉取后的提交与预检提交不一致"
fi

compose_build || deploy_failed "镜像构建失败"

prepare_frontend || deploy_failed "前端静态文件准备失败"

backup_postgres || deploy_failed "数据库备份失败"

compose --profile migrate run --rm migrate || deploy_failed_migrate

RUNTIME_CHANGED=true
start_release || deploy_failed "应用启动、静态目录切换或源站检查失败"

# 6. 记录状态、清理
record_release "$NEW_COMMIT" "$PREV_COMMIT" || deploy_failed "部署状态写入失败"
prune_backups
if [ "$PRUNE_IMAGES" = "true" ]; then
  docker image prune -f >/dev/null 2>&1 || true
  log "已清理 dangling 镜像。"
fi

compose ps || true
notify "Rendering CMS 部署成功：$PREV_COMMIT -> $NEW_COMMIT"
log "==== 部署成功：$NEW_COMMIT ===="
