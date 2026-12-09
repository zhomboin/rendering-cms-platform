# 项目文档

从 [项目首页](../README.md)查看功能和启动入口。发布变化见 [变更记录](change-log.md)。

## 使用与开发

- [后台使用手册](guides/user-guide.md)覆盖登录、统计、文章、相册和文件。
- [配置说明](configuration.md)说明本地、生产和可选接入的配置入口。
- [本地开发](operations/development-environment.md)包含工具、环境文件、依赖服务、迁移与应用启动步骤。
- [文章编辑与插图](guides/article-images.md)、[Markdown 正文与目录](guides/markdown.md)、[首页统计口径](guides/dashboard.md)。
- [技术架构](cms-platform-technical-recommendation.zh-CN.md)、[后端导读](guides/go-backend-guide.md)、[前端结构](guides/frontend-architecture.md)和 [后台界面设计](guides/frontend-design.md)。

## 接口与集成

- [API 索引](apis/README.md)覆盖登录、文章、统计、文件和相册。
- [MCP 接口](apis/article-mcp.md)与 [后台 MCP 授权](operations/article-mcp.md)。
- [PostBridge 接入](apis/postbridge.md)介绍授权、准备稿、CSDN 草稿分发和后端配置。
- [博客发布对接](operations/rendering-blog-publishing-integration.md)、[博客统计对接](operations/rendering-blog-analytics-integration.md)。
- [数据库结构](sql/schema.md)记录数据表、隐私字段和迁移规则。

## 自行部署

- [生产部署](operations/deployment.md)、[系统 Nginx 前端交付](operations/static-frontend.md)、[自动部署](operations/auto-deploy.md)。
- [备份](operations/backup.md)、[恢复](operations/restore.md)、[日志与监控](operations/observability.md)。
