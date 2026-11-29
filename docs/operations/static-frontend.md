# 系统 Nginx 的前端交付

系统 Nginx 提供管理页面。Go API 和 MCP 发现路径通过后端回环端口访问。Docker 只用于构建前端，产物镜像从空镜像开始，只含 `/dist` 文件。日常发布、手动回滚共用部署锁，保留对应的后端镜像、前端产物及静态目录。

## 新环境与日常发布

1. 按[部署说明](deployment.md#首次部署)准备配置、构建、备份并启动后端。首次切换现有站点使用下文的受控窗口。
2. 默认静态根目录为 `/srv/rendering-cms`。systemd 服务使用专用用户时，先由管理员创建该目录并交给服务用户。静态目录只保存可公开读取的文件。设置自定义目录时，同时调整 `deploy.env` 的 `STATIC_ROOT` 和 Nginx 静态配置中的两个根路径。
3. `CMS_SITE_HOST` 为源站 HTTPS 主机名。使用私有源站 CA 时，将对应的可信 CA 证书路径配置为 `CMS_ORIGIN_CA`。脚本用本机回环连接并校验域名和证书链。
4. 按[HTTPS 入口](deployment.md#https-入口)配置站点。源站检查逐字节比对登录页和入口 JS，并通过同一虚拟主机读取后端健康结果。首次部署在仓库根目录登记基线。

```bash
TAG="commit-$(git rev-parse HEAD)"
sudo bash deploy/static-release.sh verify "$TAG"
sudo bash deploy/static-release.sh register "$TAG"
```

日常由 `cms-rendering-deploy.service` 执行构建和发布。准备目录时从未启动的临时容器导出文件，退出时删除该容器。构建产物由提交号和镜像摘要标识。脚本先准备完整版本，备份并执行迁移，启动后端，等回环探活通过后用一次重命名替换 `current` 符号链接。带哈希的 JS/CSS 在共享资源目录继续可读，已打开的后台页面可继续加载分块。普通版本切换无需重载 Nginx。

```bash
sudo systemctl start cms-rendering-deploy.service
sudo cat /var/lib/rendering-cms/deploy-state.env
readlink -e /srv/rendering-cms/current
```

发布后源站校验失败时，启用自动回滚的部署会恢复上一成功提交的后端和前端，再次验证源站。运维手动回滚使用同一组检查。保留期间按磁盘使用量巡检版本目录、共享资源和对应镜像。清理须保护仍在使用的版本、浏览器缓存分块及回退产物。应用回滚与数据库恢复分别授权。

```bash
sudo systemctl stop cms-rendering-deploy.timer
sudo bash deploy/rollback.sh --commit "${ROLLBACK_COMMIT:?设置已核验的目标提交}"
sudo cat /var/lib/rendering-cms/deploy-state.env
sudo bash deploy/static-release.sh verify "commit-$ROLLBACK_COMMIT"
```

确认回退原因已解决、远端提交可发布后，恢复获准的定时器状态。

## 现有站点受控切换

本流程适用于前端容器仍占用 CMS 回环端口的站点。由已授权的运维身份在维护窗口执行。先在合并前暂停定时器并确认部署服务空闲；暂停不会中断网站。窗口内后台 API 会在后端交接端口时短暂中断。博客继续使用原有站点配置。步骤出错即停止并按下文回退。

1. 核对当前部署提交、实际已加载的 CMS 虚拟主机、前后端镜像 ID、回环端口和可用空间。将 `CMS_SITE` 设置为已解析的实际 CMS 站点文件绝对路径，`TARGET` 设置为获准的完整提交号。以下步骤在同一 Bash 会话执行。保全目录只供运维读取。

```bash
set -euo pipefail
cd /opt/rendering-cms-platform
: "${CMS_SITE:?设置已核验的 CMS 站点文件}" "${TARGET:?设置获准的完整提交号}"
sudo systemctl stop cms-rendering-deploy.timer
test "$(systemctl show -p ActiveState --value cms-rendering-deploy.service)" = inactive
test -z "$(git status --porcelain --untracked-files=no)"
OLD=$(git rev-parse HEAD)
OLD_TAG="commit-$OLD"
TAG="commit-$TARGET"
PENV=/etc/rendering-cms/production.env
STATE=/var/lib/rendering-cms/deploy-state.env
SNIPPET=/etc/nginx/snippets/rendering-cms-static.conf
SAVE=$(sudo mktemp -d /var/lib/rendering-cms/cutover.XXXXXXXX)
sudo cp -p -- "$CMS_SITE" "$SAVE/site.conf"
sudo cp -p -- "$STATE" "$SAVE/deploy-state.env"
if sudo test -f "$SNIPPET"; then sudo cp -p -- "$SNIPPET" "$SAVE/static.conf"; fi
for service in backend frontend; do
  test "$(docker inspect -f '{{.Image}}' "rendering-cms-$service")" = \
    "$(docker image inspect -f '{{.Id}}' "rendering-cms-platform-$service:$OLD_TAG")"
done
sudo nginx -t
git fetch origin main
git merge --ff-only "$TARGET"
test "$(git rev-parse HEAD)" = "$TARGET"
test -z "$(git diff --name-only "$OLD" "$TARGET" -- backend/migrations)"
```

2. 按[备份步骤](backup.md#手动备份)保存并校验数据库备份。本次入口切换不运行 migration。先在服务仍在线时准备所有构建和配置。配置了构建代理的服务器沿用仓库外的构建覆盖文件。当前运行时 Compose 只包含后端与数据库，构建入口会另外加载前端产物配置。

```bash
sudo bash deploy/build-images.sh
sudo bash deploy/static-release.sh prepare "$TAG"
sudo bash deploy/static-release.sh import-assets "$TAG"
sudo cp -p -- "$CMS_SITE" "$SAVE/candidate.conf"
sudoedit "$SAVE/candidate.conf"
sudo diff -u "$SAVE/site.conf" "$SAVE/candidate.conf" || test "$?" = 1
```

在候选站点中保留实际域名、证书、真实 IP、上传上限、缓存、限流和博客配置。将 CMS 站点默认页面的代理替换为包含 `/etc/nginx/snippets/rendering-cms-static.conf`；保留或添加 `/api/v1/` 和精确的 `/.well-known/oauth-protected-resource/api/v1/mcp` 到后端回环地址的转发。API 必须继续覆写可信客户端 IP、Host 和 HTTPS 协议头。可对照 [CMS 路由模板](../../deploy/nginx/rendering.me.conf)逐项核查。独立站点只修改 CMS 自己的路由。核对深层页面和 JS 都继承站点的搜索收录与安全响应头。审阅候选差异和回退路径后才安装。

3. 准备好静态目录、配置和回退产物后交接端口。以下命令只停止指定的前端容器。Compose 的项目名和环境文件须与运行中的后端一致。

```bash
compose() { APP_IMAGE_TAG="$1" docker compose --env-file "$PENV" -f deploy/docker-compose.prod.yml "${@:2}"; }
sudo install -m 0644 deploy/nginx/rendering-cms-static.conf "$SNIPPET"
sudo cp -- "$SAVE/candidate.conf" "$CMS_SITE"
sudo nginx -t
sudo bash deploy/static-release.sh activate "$TAG"
docker stop rendering-cms-frontend
compose "$TAG" up -d --no-build --pull never backend
curl --noproxy '*' --retry 10 --retry-connrefused --max-time 5 -fsS http://127.0.0.1:3001/api/v1/health
sudo systemctl reload nginx
sudo bash deploy/static-release.sh verify "$TAG"
```

4. 若主机使用固定运维入口，按单独核准的差异把 CMS 应用日志的服务列表改为 `backend postgres`，CMS 应用重启改为 `backend`。保留入口身份、授权、锁和超时；回退时恢复其保全副本。验证日志入口及只读状态。验收后台登录、深层路由刷新、图标、已发布文章 API、缓存和代理头。按 MCP 开关状态核对发现接口的状态和内容，确认缺失资源返回 404。记录实际前后端产物标识、备份和源站结果。然后登记基线并移除已停止的指定前端容器。保留旧镜像、原站点及数据库备份以便整套回退。定时器按此次批准的状态恢复。

```bash
sudo bash deploy/static-release.sh register "$TAG"
docker rm rendering-cms-frontend
compose "$TAG" ps
sudo systemctl start cms-rendering-deploy.timer
systemctl is-active cms-rendering-deploy.timer
```

## 受控切换回退

切换过程中出现站点语法、后端、页面或 API 异常时，在同一维护会话中恢复成套配置。使用准备阶段记录的 `SAVE`、`CMS_SITE`、`SNIPPET`、`STATE`、`OLD`、`OLD_TAG` 和 `PENV`。切换脚本未更改数据库结构。恢复原提交及其运行时 Compose，让原前端重新获取回环端口。保全副本和镜像一直保留到窗口验收完毕。

```bash
sudo systemctl stop cms-rendering-deploy.timer
test "$(systemctl show -p ActiveState --value cms-rendering-deploy.service)" = inactive
sudo cp -p -- "$SAVE/site.conf" "$CMS_SITE"
if sudo test -f "$SAVE/static.conf"; then sudo cp -p -- "$SAVE/static.conf" "$SNIPPET"; fi
sudo nginx -t
git reset --keep "$OLD"
APP_IMAGE_TAG="$OLD_TAG" docker compose --env-file "$PENV" -f deploy/docker-compose.prod.yml up -d --no-build --pull never backend
APP_IMAGE_TAG="$OLD_TAG" docker compose --env-file "$PENV" -f deploy/docker-compose.prod.yml up -d --no-build --pull never frontend
sudo systemctl reload nginx
curl --noproxy '*' --retry 10 --retry-connrefused --max-time 5 -fsS http://127.0.0.1:3001/api/v1/health
sudo cp -p -- "$SAVE/deploy-state.env" "$STATE"
```

最后从 CMS 域名核对页面、入口脚本及 API，确认博客可读。保留定时器暂停状态直至已批准可再次发布的提交，避免重复触发故障。记录回退证据与后续恢复时间。
