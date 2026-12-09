# 系统 Nginx 的前端交付

系统 Nginx 提供管理页面。Go API 和 MCP 发现路径通过后端回环端口访问。Docker 只用于构建前端，产物镜像从空镜像开始，只含 `/dist` 文件。日常发布、手动回滚共用部署锁，保留对应的后端镜像、前端产物及静态目录。

## 新环境与日常发布

1. 按[部署说明](deployment.md#首次部署)准备配置、构建、备份并启动后端。现有站点变更时预留维护窗口，核对原站点配置、后端端口、镜像和回退副本。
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
