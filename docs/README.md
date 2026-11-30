# 文档索引

文档只维护当前契约、操作入口与未关闭事项。项目进度见 [主进度](progress.md)，变更摘要见 [变更记录](change-log.md)。

## 接口与架构

- [技术基线](cms-platform-technical-recommendation.zh-CN.md)：项目边界、技术栈与能力。
- [API 索引](apis/README.md)：认证、文章、首页、统计、文件、相册与 PostBridge 契约。
- [AI 文章草稿、首页精选与相册 MCP](apis/article-mcp.md) 与[后台 MCP 管理、数据范围、相册追加授权与实时工具查询](operations/article-mcp.md)。
- [PostBridge 接入](apis/postbridge.md)与[环境验收](plans/2026-11-05-postbridge-integration.md)。
- [数据库说明](sql/schema.md)：数据表、索引、隐私字段与迁移规则。
- [Go 后端导读](guides/go-backend-guide.md)、[前端架构](guides/frontend-architecture.md)、[前端设计与组件 skill](guides/frontend-design.md)。
- [首页说明](guides/dashboard.md)：模块、统计口径与验证入口。
- [Markdown 与目录](guides/markdown.md)：与博客统一的正文规则、安全边界和验证入口。
- [文章删除](apis/articles.md#删除文章)说明管理员操作、关联数据与版本冲突。
- [文章编辑与插图](guides/article-images.md)：英文名、封面、标签、插图来源及验证入口。
- [文件](apis/assets.md)与[相册](apis/photos.md)：图片 50MB、其它文件 20MB 的上传边界及接口规则。

## 开发与运维

- [本地开发](operations/development-environment.md)说明 WSL 启动步骤、本机配置生成与存储端点。
- [代理配置检查](../scripts/env/check-nginx-config.sh)：验证系统 Nginx 的静态页面、资源及 API 路由。
- [生产部署](operations/deployment.md)、[前端交付与切换](operations/static-frontend.md)、[自动部署](operations/auto-deploy.md)、[运维速查](operations/maintenance.md)、[固定运维流程](operations/runbook.md)。
- [生产访问与安全](operations/production-access.md)：操作授权与配置隔离；本机专用配置仅保存在主工作区本地，不随仓库分发。
- [备份](operations/backup.md)、[恢复](operations/restore.md)、[日志与监控](operations/observability.md)。
- [部署收尾与启用条件](operations/deploy-readiness.md)：代理、备份、发布、回退与定时器验收。
- [博客发布对接](operations/rendering-blog-publishing-integration.md)、[博客统计对接](operations/rendering-blog-analytics-integration.md)。

## 任务与维护

- [当前任务](plans/current-tasks.md)：环境验收、部署收尾与代码维护评估。
- 进行中的实施计划放在 docs/plans，完成后删除执行详情；未关闭事项先迁入当前任务。
- 过程报告仅在本地 reports 保存，临时材料放在 temp；任务结束后清理本次产生的临时材料和进程。
- 文档使用中文 Markdown 和 UTF-8 无 BOM，链接使用项目相对路径。
