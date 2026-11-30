# 前端协作指南

本文件约束 `frontend/` 目录下的前端开发工作。根目录 `AGENTS.md` 的文档、环境、安全和项目边界约束仍然有效。

## 开发环境

- 所有前端命令默认在 WSL2 Ubuntu 24.04 中执行。
- 命令示例必须使用 Linux/Bash 形式，不使用 PowerShell、CMD 或 Windows 路径。
- 项目路径示例使用 `/home/ubuntu/workspace/rendering-cms-platform/frontend`。
- 后续执行依赖安装、构建、开发服务启动等项目命令时默认直接执行；破坏性操作、系统级配置修改、安装系统依赖或访问受限凭据除外。

## 技术边界

- 前端使用 React + TypeScript + Vite。
- 路由集中维护在 `src/routes/index.tsx`。
- API 请求入口集中维护在 `src/api/client.ts`，具体业务 API 按领域维护在 `src/api/*.ts`。
- 后台壳层优先复用 `src/layouts/AdminLayout.tsx`。
- 后台界面组件优先使用 Ant Design，不随意引入新的 UI 组件库。
- 前端不保存运行时业务数据到 JSON 文件；文章、统计、资产等数据来自后端 API。

## 目录职责

- `src/api/`：axios 实例、请求拦截器、响应拦截器、登录 token 存取和类型化业务 API。
- `src/app/`：应用级 Provider、主题和全局装配。
- `src/layouts/`：跨路由布局，例如后台管理壳层。
- `src/pages/`：按路由和业务域组织页面组件。
- `src/components/`：跨页面复用 UI 组件。
- `src/markdown/`：CMS 与 Rendering 同步的受控 Markdown 核心，详见 [正文规则](../docs/guides/markdown.md)。
- `src/routes/`：全局路由声明。
- `docs/guides/frontend-design.md`：后台界面设计规范。
- `docs/guides/frontend-architecture.md`：前端目录结构与代码开发规范。

## UI 规则

- 后台页面保持严肃、简洁、清晰，不做营销式 hero 页面。
- 优先构建可操作的管理界面，而不是说明型展示页。
- 页面布局遵循 `docs/guides/frontend-design.md` 中的侧边栏、顶部导航、内容区和共享间距尺度。
- 主色使用 #2456C7；组件样式、状态和窄屏规则见 [浅色拟物后台 skill](../.agents/skills/soft-skeuo-dashboard/SKILL.md)。
- 管理工作区使用无外框、圆角和阴影的透明容器，随浏览器窗口伸缩，无统一最大宽度；按可用空间重排图表、表格和图库，单列正文与表单可限制行长。验证手机、平板、桌面和 4K。
- 管理页面应优先支持扫描、筛选、编辑和重复操作。
- 文案默认中文，按钮、表单、空状态和错误提示都应使用清晰中文。
- 标题与字段名称保持简短，不拼接重复名称或加入封面规则、服务端处理等说明；保留操作限制、必要确认与错误原因。
- 图片上传上限为 50MB，其它允许文件类型为 20MB；三个上传入口共用大小策略，超限文件不发送上传请求。
- 图片上传按文件展示真实传输进度、处理中和成功或失败状态；缩略图及列表封面支持键盘和点击放大。
- 组件内文本必须在常见桌面和移动宽度下不溢出、不重叠。

## API 与状态

- API base URL 使用 `VITE_API_BASE`，默认 `http://127.0.0.1:8080/api/v1`。
- 后台 API 请求默认通过 `Authorization: Bearer <token>` 传递登录态，不默认携带跨站 Cookie。
- 服务端状态优先通过 TanStack Query 管理。
- 各页面用到的具体 API 必须先封装在 `src/api/` 目录下的领域文件中，例如 `articles.ts`、`assets.ts`。
- 页面和组件不得直接调用 `apiGet`、`apiPost`、`apiPatch`、`apiClient`、`fetch` 或 `axios` 方法；只能调用 `src/api/` 暴露的类型化业务函数。
- 新增后端接口时，同步新增或扩展 `src/api/` 下的业务 API 文件，再由页面通过 TanStack Query 或 mutation 调用。
- 后台所有路由在读取数据前统一检查会话，包括全屏阅读页。账号切换和退出时隔离查询缓存；文章本地草稿只载入可确认属于当前账号的内容。
- 文章图库只复用已有长期公开地址的图片，资源须为 active 且 deletedAt 为空；不得调用下载签名、创建公开副本或改变权限。图库按当前来源和所选相册加载，插图须保留打开时的正文选区。

## 编码规则

- TypeScript 保持严格类型，不使用无意义的 `any`。
- 页面级组件放在对应 `src/pages/<domain>/` 下。
- 通用布局放在 `src/layouts/`，跨业务组件放在 `src/components/`。
- 新增路由必须同步更新 `src/routes/index.tsx`。
- 新增环境变量必须以 `VITE_` 开头，并同步更新 README 或相关文档。
- 不提交 `dist/`、`node_modules/` 或本地缓存。

## 验证命令

前端常规验证：

```bash
cd /home/ubuntu/workspace/rendering-cms-platform/frontend
npm run build
```

需要本地预览时：

```bash
cd /home/ubuntu/workspace/rendering-cms-platform/frontend
npm run dev
```
