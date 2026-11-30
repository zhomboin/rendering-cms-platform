#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
mkdir -p "$root/temp"
scratch=$(mktemp -d "$root/temp/dev-config.XXXXXXXX")
trap 'rm -rf -- "$scratch"' EXIT
export ENV_FILE="$scratch/.env" WSL_IP=192.0.2.20
compose="$root/scripts/env/docker-compose.dev.yml"
for service in start-prerequisites start-backend-docker start-frontend-docker; do
  test -f "$root/scripts/env/$service.sh"
done
grep -Fq 'start-backend-docker.sh' "$root/scripts/env/start-dev-stack.sh"
grep -Fq 'start-frontend-docker.sh' "$root/scripts/env/start-dev-stack.sh"

# 同时覆盖首次启动、重复初始化、已有凭据以及两种 WSL 访问方式。
python3 "$root/scripts/env/init-dev-env.py" "$ENV_FILE"
cp "$ENV_FILE" "$scratch/original"
python3 "$root/scripts/env/init-dev-env.py" "$ENV_FILE"
cmp "$ENV_FILE" "$scratch/original"
[[ "$(stat -c '%a' "$ENV_FILE")" == 600 ]]
python3 "$root/scripts/env/init-dev-env.py" "$scratch/other.env"
if cmp -s "$ENV_FILE" "$scratch/other.env"; then exit 1; fi

for browser_host in localhost wsl; do
  BROWSER_HOST="$browser_host" bash "$root/scripts/env/sync-wsl-network-env.sh" >/dev/null
  docker compose --env-file "$ENV_FILE" -f "$compose" --profile backend --profile frontend config --format json > "$scratch/compose.json"
  python3 - "$scratch/compose.json" "$browser_host" <<'PY'
import json
import os
from pathlib import Path
import sys

services = json.loads(Path(sys.argv[1]).read_text())["services"]
host = "127.0.0.1" if sys.argv[2] == "localhost" else os.environ["WSL_IP"]
for service, expected in (
    ("postgres", {5432: "127.0.0.1"}),
    ("minio", {9000: host, 9001: "127.0.0.1"}),
    ("backend", {8080: host}),
    ("frontend", {5173: host}),
):
    assert {p["target"]: p["host_ip"] for p in services[service]["ports"]} == expected

backend = services["backend"]["environment"]
frontend = services["frontend"]["environment"]
postgres = services["postgres"]["environment"]
minio = services["minio"]["environment"]
assert backend["APP_ENV"] == "development"
assert backend["DEV_BOOTSTRAP_ADMIN"] == "true"
assert backend["DEV_ADMIN_EMAIL"] == "admin@example.invalid"
assert backend["S3_USE_PATH_STYLE"] == "true"
assert services["backend"]["container_name"] == "rendering-cms-backend"
assert "backend" in services["backend"]["profiles"]
assert any(v["type"] == "bind" and v["target"] == backend["LOG_DIR"]
           for v in services["backend"]["volumes"])
assert backend["HTTP_ADDR"] == "0.0.0.0:8080"
assert backend["S3_INTERNAL_ENDPOINT"] == "http://minio:9000"
assert backend["S3_ENDPOINT"] == f"http://{host}:9000"
assert backend["S3_PUBLIC_BASE_URL"] == f"http://{host}:9000/rendering-assets"
assert backend["FRONTEND_ORIGIN"] == f"http://{host}:5173"
assert backend["FRONTEND_ORIGINS"] == minio["MINIO_API_CORS_ALLOW_ORIGIN"]
assert frontend["VITE_API_BASE"] == f"http://{host}:8080/api/v1"
assert postgres["POSTGRES_PASSWORD"] in backend["DATABASE_URL"]
assert minio["MINIO_ROOT_PASSWORD"] == backend["S3_SECRET_ACCESS_KEY"]
private_values = {postgres["POSTGRES_PASSWORD"], minio["MINIO_ROOT_PASSWORD"],
                  backend["DEV_ADMIN_PASSWORD"], backend["JWT_SECRET"]}
assert len(private_values) == 4 and all(len(v) == 64 for v in private_values)
PY
done
cmp <(grep -E '^(POSTGRES_PASSWORD|MINIO_ROOT_PASSWORD|DEV_ADMIN_PASSWORD|JWT_SECRET)=' "$ENV_FILE") \
    <(grep -E '^(POSTGRES_PASSWORD|MINIO_ROOT_PASSWORD|DEV_ADMIN_PASSWORD|JWT_SECRET)=' "$scratch/original")
