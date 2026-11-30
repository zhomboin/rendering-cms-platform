#!/usr/bin/env bash
#
# Rendering CMS Platform 手动回滚脚本。
#
# 默认只回滚代码到上一次成功部署的提交（读取 /var/lib/rendering-cms/deploy-state.env）；
# 指定 --backup 时会先停 backend、DROP/CREATE 数据库并导入指定备份，再回滚代码。
# 数据库恢复语义与 docs/operations/restore.md 一致：恢复前保留现场、停止写入。
#
# 用法：
#   deploy/rollback.sh                          # 回滚代码到上一次成功提交
#   deploy/rollback.sh --commit <sha>           # 回滚代码到指定提交
#   deploy/rollback.sh --backup latest          # 同时恢复最近一个数据库备份
#   deploy/rollback.sh --backup <备份文件>       # 同时恢复指定备份（.sql.gz 或 .sql）
#   deploy/rollback.sh --yes                    # 跳过确认（谨慎使用）

set -Eeuo pipefail
umask 027

DEPLOY_ENV_FILE="${DEPLOY_ENV_FILE:-/etc/rendering-cms/deploy.env}"
# shellcheck disable=SC1090
[ -r "$DEPLOY_ENV_FILE" ] && . "$DEPLOY_ENV_FILE"

: "${APP_DIR:=/opt/rendering-cms-platform}"
: "${COMPOSE_FILE:=deploy/docker-compose.prod.yml}"
: "${PRODUCTION_ENV_FILE:=/etc/rendering-cms/production.env}"
: "${STATE_DIR:=/var/lib/rendering-cms}"
: "${BACKUP_DIR:=/var/lib/rendering-cms/backups}"
: "${LOCK_DIR:=/var/lock/rendering-cms}"
: "${LOG_DIR:=/var/log/rendering-cms}"
: "${HEALTH_URL:=http://127.0.0.1:3001/api/v1/health}"
: "${HEALTH_RETRIES:=12}"
: "${HEALTH_INTERVAL:=5}"

STATE_FILE="$STATE_DIR/deploy-state.env"
LOCK_FILE="$LOCK_DIR/deploy.lock"
[[ "$COMPOSE_FILE" = /* ]] || COMPOSE_FILE="$APP_DIR/$COMPOSE_FILE"

# ---------------------------------------------------------------------------
# 参数解析（放在日志/锁初始化之前，--help 无需 root）
# ---------------------------------------------------------------------------
TARGET_COMMIT=""
BACKUP_FILE=""
ASSUME_YES=false
while [ $# -gt 0 ]; do
  case "$1" in
    --commit)
      [ $# -ge 2 ] || {
        echo "参数错误：--commit 需要提交号" >&2
        exit 2
      }
      TARGET_COMMIT="$2"
      shift 2
      ;;
    --backup)
      [ $# -ge 2 ] || {
        echo "参数错误：--backup 需要文件路径或 latest" >&2
        exit 2
      }
      BACKUP_FILE="$2"
      shift 2
      ;;
    --yes | -y)
      ASSUME_YES=true
      shift
      ;;
    -h | --help)
      sed -n '3,14p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "未知参数：$1（使用 --help 查看用法）" >&2
      exit 2
      ;;
  esac
done

mkdir -p "$LOG_DIR" "$STATE_DIR" "$BACKUP_DIR" "$LOCK_DIR"
LOG_FILE="$LOG_DIR/rollback.log"
exec > >(tee -a "$LOG_FILE") 2>&1

log() { printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$*"; }
trap 'log "意外错误：脚本第 ${LINENO} 行执行失败"' ERR

REPO_OWNER="$(stat -c '%U' "$APP_DIR" 2>/dev/null || echo root)"
git_cmd() {
  if [ "$(id -u)" -eq 0 ] && [ "$REPO_OWNER" != "root" ] && id "$REPO_OWNER" >/dev/null 2>&1; then
    runuser -u "$REPO_OWNER" -- git -C "$APP_DIR" "$@"
  else
    git -C "$APP_DIR" "$@"
  fi
}

compose() {
  APP_IMAGE_TAG="$DEPLOY_IMAGE_TAG" docker compose --env-file "$PRODUCTION_ENV_FILE" -f "$COMPOSE_FILE" "$@"
}

# shellcheck source=deploy/build-images.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/build-images.sh"
source "$(dirname -- "${BASH_SOURCE[0]}")/static-release.sh"
ARTIFACT_COMPOSE_FILE="$APP_DIR/deploy/docker-compose.artifacts.yml"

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
  return 1
}

# ---------------------------------------------------------------------------
# 防并发锁（与 auto-deploy.sh 共用，回滚期间定时部署自动跳过）
# ---------------------------------------------------------------------------
exec 9>"$LOCK_FILE"
if ! flock -n 9; then
  log "部署锁 $LOCK_FILE 被占用，请等当前部署/回滚结束后重试。"
  exit 1
fi

# ---------------------------------------------------------------------------
# 计算回滚目标
# ---------------------------------------------------------------------------
[ -d "$APP_DIR/.git" ] || {
  log "错误：$APP_DIR 不是 Git 仓库"
  exit 1
}
[ -r "$PRODUCTION_ENV_FILE" ] || {
  log "错误：缺少 $PRODUCTION_ENV_FILE"
  exit 1
}

LAST_SUCCESS="$(grep -m1 '^LAST_SUCCESS_COMMIT=' "$STATE_FILE" 2>/dev/null | cut -d= -f2- || true)"
PREV_SUCCESS="$(grep -m1 '^PREVIOUS_SUCCESS_COMMIT=' "$STATE_FILE" 2>/dev/null | cut -d= -f2- || true)"

TARGET_COMMIT=${TARGET_COMMIT:-$PREV_SUCCESS}
[ -n "$TARGET_COMMIT" ] || {
  log "错误：无法确定回滚目标提交，请用 --commit <sha> 指定。"
  exit 1
}
git_cmd rev-parse --verify -q "$TARGET_COMMIT^{commit}" >/dev/null ||
  {
    log "错误：提交不存在：$TARGET_COMMIT"
    exit 1
  }
TARGET_COMMIT="$(git_cmd rev-parse "$TARGET_COMMIT^{commit}")"
DEPLOY_IMAGE_TAG="commit-$TARGET_COMMIT"
if ! git_cmd cat-file -e "$TARGET_COMMIT:deploy/docker-compose.artifacts.yml"; then
  log "该提交需要容器站点配置，请按系统 Nginx 切换手册执行整套回退。"
  exit 1
fi
if [[ -n "$(git_cmd status --porcelain --untracked-files=no)" ]]; then
  log "存在未提交的修改，回滚已停止。"
  exit 1
fi

# 解析数据库备份
if [ -n "$BACKUP_FILE" ] && [ "$BACKUP_FILE" = "latest" ]; then
  BACKUP_FILE="$(ls -1t "$BACKUP_DIR"/rendering-cms-*.sql.gz "$BACKUP_DIR"/rendering-cms-*.sql 2>/dev/null | head -n 1 || true)"
  [ -n "$BACKUP_FILE" ] || {
    log "错误：$BACKUP_DIR 下没有可用的数据库备份。"
    exit 1
  }
fi
if [ -n "$BACKUP_FILE" ] && [ ! -f "$BACKUP_FILE" ]; then
  log "错误：备份文件不存在：$BACKUP_FILE"
  exit 1
fi

# ---------------------------------------------------------------------------
# 确认
# ---------------------------------------------------------------------------
log "回滚计划："
log "  当前 HEAD：$(git_cmd rev-parse HEAD)"
log "  目标提交：$TARGET_COMMIT"
log "  数据库恢复：$([ -n "$BACKUP_FILE" ] && echo "$BACKUP_FILE" || echo '不恢复（保持现状）')"
if [ -n "$BACKUP_FILE" ]; then
  log "  注意：数据库将被 DROP 后重建并导入该备份，当前数据会被覆盖！"
fi
if [ "$ASSUME_YES" != "true" ]; then
  read -r -p "确认执行回滚？(输入 yes 继续)：" answer
  [ "$answer" = "yes" ] || {
    log "已取消。"
    exit 1
  }
fi

# ---------------------------------------------------------------------------
# 执行
# ---------------------------------------------------------------------------
log "==== 开始手动回滚 ===="

# 建议暂停定时部署，避免回滚刚完成又被新提交顶掉
if systemctl is-active cms-rendering-deploy.timer >/dev/null 2>&1; then
  log "提示：回滚后建议执行 systemctl stop cms-rendering-deploy.timer 暂停自动部署，确认稳定后再启动。"
fi

if [ -n "$BACKUP_FILE" ]; then
  if [[ "$BACKUP_FILE" == *.gz ]]; then
    if ! bytes=$(gzip -dc -- "$BACKUP_FILE" | wc -c) || [[ "$bytes" -eq 0 ]]; then
      log "错误：压缩备份损坏或解压后为空，已中止。"
      exit 1
    fi
  elif [[ ! -s "$BACKUP_FILE" || ! -r "$BACKUP_FILE" ]]; then
    log "错误：SQL 备份为空或不可读，已中止。"
    exit 1
  fi

  log "停止 backend，避免恢复期间继续写入……"
  compose stop backend

  log "重建空数据库（DROP + CREATE）……"
  # 变量统一在 postgres 容器内展开（容器已注入 POSTGRES_USER/POSTGRES_DB），宿主机不加载明文密码。
  compose exec -T postgres sh -c \
    'psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d postgres -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '\''$POSTGRES_DB'\'' AND pid <> pg_backend_pid()" >/dev/null'
  compose exec -T postgres sh -c \
    'psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d postgres -c "DROP DATABASE IF EXISTS \"$POSTGRES_DB\""'
  compose exec -T postgres sh -c \
    'psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d postgres -c "CREATE DATABASE \"$POSTGRES_DB\" OWNER \"$POSTGRES_USER\""'

  log "导入备份：$BACKUP_FILE ……"
  restore_command='psql -X -v ON_ERROR_STOP=1 --single-transaction --file=- -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
  if [[ "$BACKUP_FILE" == *.gz ]]; then
    gzip -dc "$BACKUP_FILE" | compose exec -T postgres sh -c "$restore_command"
  else
    compose exec -T postgres sh -c "$restore_command" <"$BACKUP_FILE"
  fi
  log "数据库恢复完成。"
fi

log "回滚代码到 $TARGET_COMMIT ……"
git_cmd reset --hard "$TARGET_COMMIT"

deploy_target() {
  prepare_saved_release || return 1
  start_release || return 1
  record_release "$TARGET_COMMIT" "$LAST_SUCCESS"
}

if ! deploy_target; then
  log "目标应用未通过检查，未登记回滚成功。"
  if [[ -z "$BACKUP_FILE" && -n "$LAST_SUCCESS" && "$TARGET_COMMIT" != "$LAST_SUCCESS" ]]; then
    log "恢复之前的成功发布：$LAST_SUCCESS"
    git_cmd reset --hard "$LAST_SUCCESS"
    DEPLOY_IMAGE_TAG="commit-$LAST_SUCCESS"
    prepare_saved_release
    start_release
  fi
  exit 1
fi

log "==== 回滚完成：$TARGET_COMMIT ===="
log "后续建议："
log "  1. 登录后台抽查文章和文件功能；"
log "  2. 若刚才暂停了 timer，确认稳定后执行 systemctl start cms-rendering-deploy.timer；"
log "  3. 若回滚原因是某次提交本身有问题，请先在远端修复并推送，再恢复自动部署。"
