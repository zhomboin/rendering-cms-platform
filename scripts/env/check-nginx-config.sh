#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
nginx_image="${NGINX_TEST_IMAGE:-nginx:1.28-alpine}"
command -v docker >/dev/null || { echo "需要 Docker 才能执行真实 NGINX 配置校验" >&2; exit 1; }
command -v openssl >/dev/null || { echo "需要 OpenSSL 生成临时测试证书" >&2; exit 1; }
docker info >/dev/null
mkdir -p "$repo_root/temp"
check_dir="$(mktemp -d "$repo_root/temp/nginx-check.XXXXXX")"
container_name="cms-nginx-check-$(basename "$check_dir")"
cleanup() {
  docker rm -f "$container_name" >/dev/null 2>&1 || true
  rm -rf -- "$check_dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

mkdir -p "$check_dir/ssl"
openssl req -x509 -nodes -newkey rsa:2048 -days 1 -subj '/CN=cms.zhomboin.com' -addext 'subjectAltName=DNS:cms.zhomboin.com' \
  -keyout "$check_dir/ssl/privkey.pem" -out "$check_dir/ssl/fullchain.pem" >/dev/null 2>&1
# 在测试虚拟主机加入生产独立站点使用的响应头，覆盖 Nginx 继承规则。
sed '/include \/etc\/nginx\/snippets\/rendering-cms-static.conf;/i\  add_header X-Robots-Tag "noindex, nofollow" always;' \
  "$repo_root/deploy/nginx/rendering.me.conf" > "$check_dir/site.conf"
printf '%s\n' 'location / { return 204; }' > "$check_dir/rendering-locations.conf"
mkdir -p "$check_dir/public/current/logo" "$check_dir/public/assets"
printf 'test-page' > "$check_dir/public/current/index.html"
printf 'test-chunk' > "$check_dir/public/assets/entry.js"
printf 'test-logo' > "$check_dir/public/current/logo/logo.png"
cat > "$check_dir/nginx.conf" <<'EOF'
events {}
http {
  include /etc/nginx/mime.types;
  include /etc/nginx/conf.d/test.conf;
  server {
    listen 127.0.0.1:3001;
    location / { return 200 "backend $uri"; }
  }
}
EOF

docker run --rm -d --name "$container_name" -p 127.0.0.1::443 \
  -v "$check_dir/public:/srv/rendering-cms:ro" \
  -v "$check_dir/nginx.conf:/etc/nginx/nginx.conf:ro" \
  -v "$check_dir/site.conf:/etc/nginx/conf.d/test.conf:ro" \
  -v "$repo_root/deploy/nginx/rendering-cms-static.conf:/etc/nginx/snippets/rendering-cms-static.conf:ro" \
  -v "$repo_root/deploy/nginx/rendering-cms-proxy-headers.conf:/etc/nginx/snippets/rendering-cms-proxy-headers.conf:ro" \
  -v "$check_dir/rendering-locations.conf:/etc/nginx/snippets/rendering-locations.conf:ro" \
  -v "$check_dir/ssl:/etc/nginx/ssl/rendering.me:ro" \
  "$nginx_image" nginx -g 'daemon off;' >/dev/null

port=$(docker port "$container_name" 443/tcp)
host=cms.zhomboin.com
get() {
  curl --noproxy '*' --silent --show-error --max-time 4 --cacert "$check_dir/ssl/fullchain.pem" \
    --resolve "$host:${port##*:}:127.0.0.1" "https://$host:${port##*:}$1" "${@:2}"
}
for _ in {1..20}; do
  if get /login --fail >/dev/null 2>&1; then break; fi
  sleep 0.25
done
[[ "$(get /login --fail)" == test-page ]]
[[ "$(get /admin/articles --fail)" == test-page ]]
[[ "$(get /assets/entry.js --fail)" == test-chunk ]]
for path in /login /assets/entry.js; do
  headers=$(get "$path" --head)
  grep -qi '^X-Robots-Tag: noindex, nofollow' <<< "$headers"
done
[[ "$(get /logo/logo.png --fail)" == test-logo ]]
[[ "$(get /assets/missing.js -o /dev/null -w '%{http_code}')" == 404 ]]
for path in /api/v1/health /api/v1/articles /.well-known/oauth-protected-resource/api/v1/mcp; do
  [[ "$(get "$path" --fail)" == "backend $path" ]]
done
docker exec "$container_name" nginx -t
