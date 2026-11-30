# 前端目录结构与代码开发规范

本文档定义 `frontend/` 的 React + TypeScript 目录结构、模块边界和代码开发规则。后续前端重构、功能新增和代码评审都以本文档为准。

## 参考依据

- React 官方文档说明组件是 UI 构建单元，大文件难以浏览时应拆出独立组件文件。
- React TypeScript 文档要求包含 JSX 的文件使用 `.tsx`，组件 props 应使用 `type` 或 `interface` 描述。
- Vite 静态资源文档区分源码内被引用的资源和 `public/` 中按原文件名服务的资源。
- TanStack Query 文档建议 query function 返回明确类型，query key 应唯一描述数据，并把变化变量纳入 query key。
- axios 官方文档支持通过 `axios.create` 创建实例，并用 request/response interceptors 统一处理请求和响应。

参考链接：

- https://react.dev/learn/describing-the-ui
- https://react.dev/learn/typescript
- https://vite.dev/guide/assets
- https://tanstack.com/query/latest/docs/framework/react/guides/query-functions
- https://tanstack.com/query/latest/docs/framework/react/guides/query-keys
- https://tanstack.com/query/v5/docs/framework/react/typescript
- https://axios-http.com/docs/interceptors

## 目录结构

```text
frontend/
  src/
    api/
      client.ts
      auth-token.ts
      auth.ts
      articles.ts
      analytics.ts
      dashboard.ts
      assets.ts
      uploadLimits.ts
      albums.ts
      mcp.ts
      postbridge.ts
    app/
      ErrorBoundary.tsx
      providers.tsx
      theme.ts
    layouts/
      AdminLayout.tsx
    pages/
      albums/AlbumsPage.tsx
      albums/AlbumEditPage.tsx
      albums/AlbumPhotosPage.tsx
      albums/AlbumPhotoUpload.tsx
      articles/ArticleEditorPage.tsx
      articles/ArticleRevisionDrawer.tsx
      articles/ArticleImageDialog.tsx
      articles/ArticleImageLibrary.tsx
      articles/ArticleImageLibrary.css
      articles/articleImageUtils.ts
      articles/ArticleListPage.tsx
      articles/ArticleReadingPage.tsx
      articles/MdxPreview.tsx
      articles/useArticleMarkdown.ts
      articles/MarkdownContent.tsx
      articles/revisionDiff.ts
      assets/AssetsPage.tsx
      auth/LoginPage.tsx
      dashboard/DashboardPage.tsx
      mcp/McpPage.tsx
      postbridge/PostBridgePage.tsx
    markdown/                 # 受控解析核心与契约摘要
    routes/
      index.tsx
    main.tsx
    vite-env.d.ts
```

## 目录职责

- `src/main.tsx`：浏览器挂载入口，只负责创建 React root 并渲染应用。
- `src/app/`：应用级装配，包括 Provider、主题配置和全局上下文，不放业务页面。
- `src/routes/`：全局路由声明，只组合 layout 和 page，不写业务请求逻辑。
- `src/layouts/`：跨路由布局，例如后台侧边栏和顶部栏。
- `src/pages/`：路由级页面组件。页面按 URL 和用户任务分组，不直接放在 `features/`。
- `src/api/`：所有后端 API、axios 实例、拦截器、token 存取和接口类型。
- `src/markdown/`：CMS 和 Rendering 共用的解析规则与契约验证。
- `src/components/`：跨业务复用 UI 组件。只有两个及以上页面复用时才放入该目录。

## 模块边界

- 页面可以导入 `src/api/`、`src/layouts/`、`src/components/` 和自身目录内的局部组件。
- 页面不得导入其他页面目录内的私有组件或工具。
- 修订抽屉读取版本列表与详情，显示差异并把选定版本载入编辑器。长正文超出逐行比较上限时仍可载入和手动保存。
- 文章插图由 ArticleImageDialog 管理弹窗来源与选择；ArticleImageLibrary 维护图库读取及筛选，articleImageUtils 负责地址过滤、去重、Markdown 编排和选区插入；编辑器只接收插入结果。业务边界见 [文章插图](article-images.md)。
- `src/api/client.ts` 只能被 `src/api/*.ts` 调用，页面不得直接导入。
- `src/app/` 可以导入 `src/routes/` 和全局 provider，不导入具体页面内部实现。
- `src/routes/` 可以导入 `src/pages/` 和 `src/layouts/`，不调用 API。

## API 规则

- axios 实例、base URL、超时、凭据、请求拦截器和响应拦截器统一放在 `src/api/client.ts`。
- 登录凭据按会话保存。路由在请求数据前检查登录态，覆盖后台壳层与独立阅读页。不同标签同步退出或切换账号，每个会话使用自己的查询缓存。存取和订阅入口在 `src/api/auth-token.ts`。
- 登录接口返回可辨识联合：直接成功返回 `token`/`refreshToken`/`user`，需要邮箱验证码时返回 `mfaRequired`/`challengeToken`；登录页为同页两步表单（密码 → 验证码），验证码通过 `verifyLoginCode` 完成登录后才写入 token。
- 编辑器按登录账号及文章分别暂存草稿。重新登录同一账号可以继续编辑，无法识别账号或浏览器暂存失败时，本页仍保留输入；发生版本冲突时先由用户确认。
- 三个上传入口共用 uploadLimits.ts 的大小策略：图片 50MB、其它允许文件 20MB，超限或空文件在请求前拒绝。
- 相册上传的进度与取消信号由 albums.ts 封装；资源和文章插图的直传进度由 assets.ts 封装。各入口维护逐文件状态，共用 UploadProgressList 展示传输、处理和结果。
- 各页面用到的具体 API 必须按领域放在 `src/api/` 下，例如 `articles.ts`、`assets.ts`。
- 页面和组件不得直接调用 `apiGet`、`apiPost`、`apiPatch`、`apiClient`、`fetch` 或 `axios` 方法。
- 资源预签名上传这类第三方直传也要封装在 `src/api/assets.ts`，页面只调用业务函数。

## TanStack Query 规则

- `queryFn` 优先引用 `src/api/` 中具有明确返回类型的业务函数。
- `queryKey` 必须是数组，并能唯一描述数据。
- 当 `queryFn` 依赖 `slug`、`id`、筛选条件等变量时，这些变量必须进入 `queryKey`。
- mutation 成功后只 invalidates 受影响的 query key，不做全局无差别刷新。

## 页面与组件规则

- 路由页面文件使用 `*Page.tsx` 命名。
- 包含 JSX 的文件使用 `.tsx`；不包含 JSX 的类型、工具、API 文件使用 `.ts`。
- 页面内部接口类型如果对应后端数据，放入 `src/api/` 对应领域文件；只服务于视图的小型 UI 状态类型可以留在页面内。
- 单个页面超过明显可读范围时，应优先把局部 UI 拆为同目录组件，而不是把页面塞入 `components/`。
- 跨页面复用组件移动到 `src/components/` 前，需要确认至少两个页面使用。

## 命名规则

- 组件和页面使用 PascalCase，例如 `AdminLayout.tsx`、`ArticleListPage.tsx`。
- API 函数使用动词 + 领域名，例如 `listAdminArticles`、`publishAdminArticle`、`uploadAdminAsset`。
- 类型使用领域语义命名，例如 `AdminArticleRecord`、`AnalyticsSummary`。
- 常量使用 camelCase；只有真正跨模块稳定复用的常量才导出。

## 资源规则

- 源码中引用的图片、字体、媒体资源应通过 import 或 `new URL(..., import.meta.url)` 进入 Vite 构建图。
- 必须保持原文件名、无需 import 的静态文件才放入 `public/`。
- 用户上传文件不得放入前端 `public/`，必须走对象存储和后端 API 元数据。

## 验证规则

前端结构调整后至少执行：

```bash
cd /home/ubuntu/workspace/rendering-cms-platform/frontend
npm run build
```

涉及依赖或 HTTP 客户端调整时同时执行：

```bash
cd /home/ubuntu/workspace/rendering-cms-platform/frontend
npm audit --audit-level=low
```

结构规则检查：

```bash
cd /home/ubuntu/workspace/rendering-cms-platform
grep -RIn -E '\bapi(Get|Post|Patch)\b|\bapiClient\b|\bfetch\s*[(]|\baxios\b' frontend/src/pages frontend/src/layouts
```

## 首页模块

首页由 dashboard 目录内的页面、趋势、图文集合、概况区块、共享状态和格式工具组合。所有数据请求封装在 [dashboard API](../../frontend/src/api/dashboard.ts) 与 [analytics API](../../frontend/src/api/analytics.ts)，按统计区间区分查询缓存。模块职责与验证入口见 [首页说明](dashboard.md)。

TypeScript 构建启用未使用局部声明和参数检查，删除失效请求时同步移除其专用类型，保留仍被调用的接口。

## 文章正文

编辑预览与后台阅读共同调用 frontend/src/markdown/ 的受控解析核心，React 展示与异步结果管理位于文章页面模块；[规则、目录与验证](markdown.md)是正文维护入口。
