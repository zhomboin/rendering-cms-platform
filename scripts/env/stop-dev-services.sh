#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ENV_FILE="$ROOT_DIR/.env"
COMPOSE_FILE="$ROOT_DIR/scripts/env/docker-compose.dev.yml"

# 即使已删除本机 .env，也能用模板解析服务名称，关闭原有容器。
if [[ ! -f "$ENV_FILE" ]]; then
  ENV_FILE="$ROOT_DIR/scripts/env/dev.env.example"
fi
docker compose --profile backend --profile frontend --env-file "$ENV_FILE" -f "$COMPOSE_FILE" down
