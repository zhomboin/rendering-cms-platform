# 配置说明

本地开发从仓库根目录运行 `python3 scripts/env/init-dev-env.py` 生成私有环境文件。按 [本地开发指南](operations/development-environment.md#环境变量)核对运行方式，再启动依赖。生产环境从模板创建受限配置文件，步骤见 [部署指南](operations/deployment.md#环境变量)。

| 环境 | 配置入口 |
| --- | --- |
| 本地开发 | [本地模板](../scripts/env/dev.env.example)，默认生成仓库根目录的 `.env` |
| 生产 Compose 与应用 | [生产模板](../deploy/production.env.example)，安装到 `/etc/rendering-cms/production.env` |
| 生产自动发布 | [自动部署模板](../deploy/auto-deploy.env.example)，安装到 `/etc/rendering-cms/deploy.env` |
| 系统 Nginx | [站点及代理配置](../deploy/nginx/)，核对实际证书、域名、回环后端、可信代理和上传限制 |

密码、私钥、生产地址和真实账号存放在部署环境的受限配置文件中。前端构建变量会进入浏览器产物，使用公开 API 地址。

## 应用与访问

| 变量 | 用途 |
| --- | --- |
| `APP_ENV`、`HTTP_ADDR`、`CMS_BACKEND_PORT` | 运行环境、Go 监听地址和生产宿主机回环映射端口 |
| `DATABASE_URL`、`POSTGRES_DB`、`POSTGRES_USER`、`POSTGRES_PASSWORD` | 应用数据库连接及容器初始化。连接串中的特殊字符需编码 |
| `JWT_SECRET` | 会话签名密钥。生产至少 32 个字符，使用独立随机值 |
| `DEV_BOOTSTRAP_ADMIN`、`DEV_ADMIN_EMAIL`、`DEV_ADMIN_NAME`、`DEV_ADMIN_PASSWORD` | 创建本地调试账号。生产禁止开启 |
| `FRONTEND_ORIGIN`、`FRONTEND_ORIGINS` | 允许的浏览器来源；多个来源用英文逗号分隔，包含需要跨域访问的博客来源 |
| `VITE_API_BASE` | 构建期 API 地址。使用 Nginx 同域代理时设置为 `/api/v1` |
| `PUBLIC_READ_RATE_PER_SECOND`、`PUBLIC_READ_BURST`、`PUBLIC_SEARCH_RATE_PER_SECOND`、`PUBLIC_SEARCH_BURST` | 后端公开读取与搜索的频率、突发额度 |
| `PUBLIC_MAX_IN_FLIGHT`、`PUBLIC_RATE_LIMIT_MAX_CLIENTS` | 公开请求并发上限与限流记录上限 |
| `LOG_DIR`、`LOG_RETENTION_DAYS` | 日志目录和日志保留天数。默认保留 30 天 |
| `DEV_BIND_HOST`、`BACKEND_LOG_HOST_DIR` | 可选的开发容器映射地址和宿主机日志目录。默认从本机访问，后端日志写入 `logs/backend` |
| `ARTICLE_LOG_RETENTION_LIMIT` | 文章修订保留数量。应用默认保留最近 20 个快照与第一版 |
| `SMTP_HOST`、`SMTP_PORT`、`SMTP_USERNAME`、`SMTP_PASSWORD`、`SMTP_FROM` | 登录验证码发件配置。默认端口 465，未填发件人时使用 SMTP 用户名 |
| `LOGIN_MFA_ENABLED`、`LOGIN_MFA_DEV_LOG` | 控制邮件验证码及本地调试日志。未显式设置开关时按 SMTP 配置启用。生产禁止验证码明文日志 |

应用读取规则见 [后端配置](../backend/internal/config/)。生产 Compose 固定部分环境变量，只有实际传入容器的配置才会生效。当前生产文件未透传 `ARTICLE_LOG_RETENTION_LIMIT` 和 `S3_PHOTO_PREFIX`，更改环境文件中的同名项不会覆盖应用默认值。容器映射和变量以 [生产 Compose](../deploy/docker-compose.prod.yml) 为准。

## 对象存储

| 变量 | 用途 |
| --- | --- |
| `S3_ENDPOINT`、`S3_INTERNAL_ENDPOINT` | 浏览器可访问的 S3 API 地址，以及可选的后端专用地址 |
| `S3_REGION`、`S3_BUCKET`、`S3_ACCESS_KEY_ID`、`S3_SECRET_ACCESS_KEY` | 存储区域、存储桶及访问凭据 |
| `S3_USE_PATH_STYLE` | 本地 MinIO 通常开启；Cloudflare R2 使用虚拟主机寻址 |
| `S3_PUBLIC_BASE_URL` | 已公开图片对外使用的域名 |
| `S3_BLOG_IMAGE_PREFIX`、`S3_ASSET_FILE_PREFIX`、`S3_PHOTO_PREFIX` | 文章图片、普通资源、照片的对象前缀，分别默认 `blog`、`assets`、`photos` |
| `MINIO_ROOT_USER`、`MINIO_ROOT_PASSWORD`、`MINIO_BUCKET`、`MINIO_API_CORS_ALLOW_ORIGIN` | 本地 MinIO 的帐号、密码、存储桶和允许来源 |

预签名上传和下载使用 S3 API 地址。浏览器跨域直传需在存储桶配置 CORS。示例见 [R2 配置](operations/deployment.md#r2-地址配置说明)。

## 集成与发布

| 变量 | 用途 |
| --- | --- |
| `MCP_ORIGIN`、`MCP_ADMIN_ORIGIN`、`MCP_BLOG_ORIGIN` | MCP、后台与博客的初始访问地址；管理员保存的服务设置优先 |
| `MCP_OAUTH_ISSUER`、`MCP_OAUTH_PUBLIC_KEY` | 可选 OAuth 签发地址及验签公钥 |
| `POSTBRIDGE_*` | 签名服务地址、来源、授权账号和密钥文件，参见 [PostBridge 配置](apis/postbridge.md#后端配置) |
| `APP_IMAGE_TAG` | 本次发布的应用镜像标签，前后端使用相同提交标签 |
| `CMS_API_BASE`、`NEXT_PUBLIC_CMS_API_BASE` | Rendering 博客的服务端内容 API 和浏览器上报地址，参见 [博客对接](operations/rendering-blog-analytics-integration.md#环境配置) |

MCP 服务开关和连接授权在 [后台 MCP 管理](operations/article-mcp.md)设置。自动部署的 Git 分支、目录、探活、备份保留、代理与通知默认值见 [自动部署模板](../deploy/auto-deploy.env.example)，启用流程见 [自动部署](operations/auto-deploy.md)。
