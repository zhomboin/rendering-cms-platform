# Rendering CMS Platform

Rendering CMS Platform 提供文章发布、访问统计、相册和文件管理。CMS 提供后台和已发布内容接口，Rendering 博客负责公开页面、访问上报和搜索索引。

## 功能

- 文章支持草稿、发布、下架、私有阅读、修订和管理员删除。可从相册和公共资源选择插图。
- 相册支持照片上传、预览、排序和公开浏览。上传时移除照片中的隐私元数据。
- 文件支持上传、下载和下载审计。仪表盘显示访问趋势、热门文章、相册统计和待处理草稿。
- 管理员可授权 MCP 客户端协作文章与相册，也可通过 PostBridge 向已授权的 CSDN 账号保存草稿。

## 本地开发

使用 WSL2 Ubuntu 24.04，完整依赖安装、环境配置和迁移步骤见 [本地开发指南](docs/operations/development-environment.md#推荐开发启动顺序)。从仓库根目录启动应用并检查后端。

```bash
bash scripts/env/start-dev-stack.sh
curl -fsS http://127.0.0.1:8080/api/v1/health
```

后台开发入口默认为 `http://127.0.0.1:5173`。开发结束后执行 `bash scripts/env/stop-dev-services.sh` 关闭本次启动的 Compose 服务。

## 部署

生产环境使用 Docker Compose 运行 Go 后端和 PostgreSQL，由系统 Nginx 提供 React 管理页面及 API 代理。文件保存在 S3 兼容对象存储中。本地使用 MinIO。首次安装、发布验证和回退步骤见 [部署指南](docs/operations/deployment.md)。

## 配置与使用

- [配置说明](docs/configuration.md)介绍环境变量、存储、登录验证码及可选接入。
- [后台使用手册](docs/guides/user-guide.md)介绍文章、相册、文件和仪表盘的常用操作。
- [文档索引](docs/README.md)提供 API、架构、数据库和部署入口。
