# 相册 API

本文档记录相册功能的公开查询接口（供 Rendering 博客 `/photos` 页面服务端读取）与后台管理接口。所有接口前缀为 `/api/v1`。

公开接口的可见性、排序、缓存与错误约定：

- 只返回 `published` 相册，以及其中资源状态为 `active` 且 `deletedAt` 为空的照片。相册下架后源站返回 404，404 响应可缓存 15 秒。已缓存的页面和对象按各自的缓存设置过期。
- 相册按 `publishedAt` 倒序（`nulls last`，`createdAt` 决胜）；相册内照片按后台定义的相册内顺序（`position` 升序）返回。
- 公开 GET 携带 `ETag`、`Cache-Control: public, max-age=60, stale-while-revalidate=300`，支持 `If-None-Match` 协商返回 `304`；与文章公开接口一致，并共用同一公开读限流组。
- 相册不存在或未发布返回 `404`；服务异常返回 `5xx`；错误响应结构为 `{"error": "错误说明"}`。

## 文章图片复用

文章编辑器可通过后台相册及照片接口选择图片，按所选相册加载；仅使用有效长期图片地址。选择不发布相册、不复制文件、不改变照片记录，详情见 [文章插图](../guides/article-images.md)。

AI 客户端通过 [MCP 相册和照片工具](article-mcp.md#相册和照片)访问管理员授予的相册范围。默认仅查看本连接创建的相册，管理员也可授权查看全部相册和照片；连接可以向管理员指定的已发布相册追加公开照片，其他写操作限本连接创建的相册。

## 后台页面约定

后台新建入口为 /admin/albums/new，不带相册 ID，只显示创建表单，不查询详情或照片，不显示发布和上传操作；创建失败保留表单并允许重试。创建成功后使用响应中的 albumId 进入 /admin/albums/{id}/edit。

基本信息页 /admin/albums/{id}/edit 维护标题、slug、导语、标签和发布状态，不查询照片列表。图片管理页 /admin/albums/{id}/photos 独立负责上传、排序、封面、照片说明编辑和删除；相册列表提供两个入口，两页可互相跳转并直接刷新。

图片卡片显示完整 URL，复制失败时提示手动复制。资源归档或软删除后，照片仍可排序或移除，后台返回的 `url` 为 `null`，图库跳过该照片。图片 URL 为公开资源地址，草稿相册状态不改变对象存储图片的可读性。

上传按文件展示真实传输进度，传输完成后显示处理中，收到成功响应后才显示已上传；失败项独立显示错误原因，总量未知时不显示百分比。离开页面取消未完成的浏览器请求。照片可放大、缩放和切换；相册列表封面可独立放大，关闭预览仍停留列表页。展示规范见 [前端设计](../guides/frontend-design.md)。

## 分页约定

相册列表与照片清单使用相同的分页参数。

| 参数 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `page` | int | 按接口默认 | 页码，从 1 开始 |
| `limit` | int | 按接口默认 | 每页条数；超过 100 时按 100 处理 |

- `page` / `limit` 非整数或小于 1 返回 `400`。
- 页码超出范围返回空 `data` 与正确的分页元数据，不返回 `404`。
- 分页元数据：`page`、`limit`、`total`、`totalPages`（`totalPages = ceil(total / limit)`）。

## 相册数据模型（公开字段）

```json
{
  "slug": "city-nights",
  "title": "城市夜色",
  "titleEn": "City Nights",
  "description": "一组夜景。",
  "descriptionEn": "A set of night shots.",
  "coverUrl": "https://files.example.com/photos/2026/10/xxxx.jpg",
  "coverWidth": 2400,
  "coverHeight": 1600,
  "publishedAt": "2026-10-23T00:00:00Z",
  "tags": ["photography", "city"],
  "photoCount": 87
}
```

字段说明：

- `slug`：相册 URL 标识，对应博客路由 `/photos/{slug}`；格式 `^[a-z0-9]+(-[a-z0-9]+)*$`，全站唯一，发布后不可修改。
- `title` / `description`：中文标题与导语，后台必填。
- `titleEn` / `descriptionEn`：英文镜像页文案，可选；未填时返回 `null`，由博客回退中文字段。
- `coverUrl` / `coverWidth` / `coverHeight`：封面图绝对 URL 与像素尺寸。封面为后台指定的相册内照片，指定照片不可用或未指定时取第一张有效照片；相册无有效照片时三个字段均为 `null`。尺寸为服务端提取的权威值。
- `publishedAt`：ISO 8601 时间；首次发布写入并保持稳定，下架再发布沿用原时间。
- `tags`：仅展示用途，不并入博客标签筛选体系。
- `photoCount`：相册照片总数，仅统计关联资源有效且未删除的照片。

## 公开接口 1：相册分页列表

```http
GET /api/v1/photos?page=1&limit=12
```

说明：

- `limit` 默认 `12`。
- 返回已发布相册的分页列表，每项字段同上方数据模型。

响应示例：

```json
{
  "data": [ { "slug": "city-nights", "...": "..." } ],
  "page": 1,
  "limit": 12,
  "total": 57,
  "totalPages": 5
}
```

## 公开接口 2：相册元数据

```http
GET /api/v1/photos/{slug}
```

说明：

- 返回单个相册的完整元数据，字段同列表项。
- 本接口不包含照片数组；照片清单由接口 3 分页获取。
- 相册不存在或未发布返回 `404`。

## 公开接口 3：相册照片分页清单

```http
GET /api/v1/photos/{slug}/photos?page=1&limit=24
```

说明：

- `limit` 默认 `24`；相册不存在或未发布返回 `404`。
- 每张照片字段：

```json
{
  "url": "https://files.example.com/photos/2026/10/01.jpg",
  "alt": "夜色中的天桥",
  "caption": "拍于江边",
  "width": 2400,
  "height": 1600,
  "takenAt": "2026-10-01T18:42:00Z"
}
```

- `url`：绝对 URL、公开可读、上传后内容不可变；对象响应携带 `Cache-Control: public, max-age=31536000, immutable` 长缓存头。
- `alt`：必填，无障碍描述；`caption` 可选，灯箱展示。
- `width` / `height`：服务端从图片字节提取的权威像素值。
- `takenAt`：拍摄时间，可选；上传时服务端从 EXIF `DateTimeOriginal` 提取（按 UTC 解析），表单显式提供的值优先；未提供且无 EXIF 时为 `null`。

## 公开接口 4：相册浏览上报

```http
POST /api/v1/photos/{slug}/views
```

说明：

- 与 `POST /api/v1/articles/{slug}/views` 对称：仅对已发布相册计数，成功与每日去重命中均返回 `204`。
- 每日每 IP 哈希每相册只计一次（`analytics_events` 唯一索引去重）；计数同时写入 `album_view_daily` 与 `site_view_daily` 日聚合。
- 相册不存在或未发布返回 `404`。

## 图片内容与隐私规则

- 照片上传采用后端代理链路：后端完成魔数校验（只接受 PNG / JPEG / WebP，不信任客户端 Content-Type）、像素尺寸提取、元数据剥离后再写入对象存储；文件本体与元数据不经过浏览器直传。
- 存储前剥离 EXIF、XMP 等元数据（含 GPS）。JPEG 遍历全部扫描段，丢弃 APP1、APP3–APP13、APP15、COM 及图像结束后的附加数据，保留标准 JFIF、ICC 和 Adobe 色彩变换段，移除这些标记下的其它扩展数据。PNG 丢弃 `eXIf` 和文本块，WebP 删除 EXIF/XMP 块及其标志。像素编码保持原样。
- 对象 key 形如 `photos/{年}/{月}/{uuid}.{权威扩展名}`，写入时携带长缓存头；key 含随机 UUID，内容永不覆盖。
- 照片对象前缀默认为 `photos`，将 `S3_PHOTO_PREFIX` 直接传入后端进程时可覆盖。公开 URL 由 `S3_PUBLIC_BASE_URL` 拼接并写入 `assets.public_url`；未配置公共基地址时上传接口直接拒绝（`503`）。
- 单张照片上限 50MB（52,428,800 字节），恰好上限可接受；零字节或超出单文件上限返回 400。
- 相册上传的完整表单请求体最多 51MiB，为文件描述等字段预留余量；超出完整请求体上限返回 413，未知长度请求也受限制。解析产生的临时文件在处理结束时清理。

## 后台接口

后台接口均需 `Authorization: Bearer <jwt-token>`（admin / editor），路径前缀 `/api/v1/admin`。后台相册对象在公开字段之外还包含：`albumId`、`status`（draft / published）、`coverPhotoId`、`createdBy`、`createdAt`、`updatedAt`。

### 相册列表

```http
GET /api/v1/admin/albums
```

- 返回全部状态的相册，按 `updatedAt` 倒序；含 `photoCount` 与封面信息，前端本地分页。

### 创建相册

```http
POST /api/v1/admin/albums
```

请求体：`slug`、`title`、`description` 必填；`titleEn`、`descriptionEn`、`tags` 可选。`slug` 冲突返回 `400`。

### 相册详情 / 更新

```http
GET  /api/v1/admin/albums/{id}
PATCH /api/v1/admin/albums/{id}
```

- 更新使用与创建相同的字段校验。首次发布后修改 `slug` 返回 `409`，包括相册处于下架状态时。
- 相册不存在返回 `404`。

### 发布 / 下架 / 删除

```http
POST   /api/v1/admin/albums/{id}/publish
POST   /api/v1/admin/albums/{id}/unpublish
DELETE /api/v1/admin/albums/{id}
```

- 发布要求相册至少有一张有效照片，否则 `409`；重复发布 / 重复下架返回 `409`。
- 删除相册会在同一事务中删除相册和照片、软删关联资源并登记对象清理任务。提交后清理对象，返回 `204`。清理失败由后台重试。

### 照片上传（后端代理）

前端提交 FormData 时须清除共用客户端的 JSON Content-Type 默认值，由浏览器生成 multipart/form-data 与 boundary；不得将文件序列化为 JSON，也不得手工拼接 boundary。上传失败显示后端错误说明，可重新选择或拖入文件重试。

```http
POST /api/v1/admin/albums/{id}/photos
Content-Type: multipart/form-data
```

表单字段：`file`（必填）、`alt`（必填）、`caption`（可选）、`takenAt`（可选，RFC 3339）。

说明：

- PNG 须包含图像数据和结束标记，WebP 须包含声明的完整 RIFF 数据。结束边界之后的附加内容不会参与拍摄时间提取，也不会保存到对象存储。
- 后端校验类型和尺寸、解析拍摄时间、剥离元数据、登记对象清理意图，再写对象存储。创建资源、追加照片及撤销清理意图在同一事务完成。写入结果未知或清理失败时由后台重试。
- 非图片类型、超过 50MB、alt 缺失等返回 `400`；未配置 `S3_PUBLIC_BASE_URL` 返回 `503`。
- 成功返回 `201` 与照片对象（`photoId`、`url`、`alt`、`caption`、`width`、`height`、`takenAt`、`position`、`filename`、`contentType`、`byteSize`）。

### 照片管理

```http
GET    /api/v1/admin/albums/{id}/photos
PATCH  /api/v1/admin/albums/{id}/photos/{photoId}
DELETE /api/v1/admin/albums/{id}/photos/{photoId}
PUT    /api/v1/admin/albums/{id}/photos/order
POST   /api/v1/admin/albums/{id}/cover
```

- `PATCH` 编辑 `alt`（必填）、`caption`、`takenAt`。
- `DELETE` 在同一事务内清除封面引用、删除照片、软删资源并登记清理任务，返回 `204`。对象在提交后清理，失败由后台重试。
- `PUT .../order` 请求体 `{"photoIds": ["...", "..."]}`，必须包含相册内全部照片各一次，否则 `400`；顺序即新 `position`（1 起）。
- `POST .../cover` 请求体 `{"photoId": "uuid 或 null"}`；照片不属于该相册返回 `404`，`null` 恢复默认封面（第一张有效照片）。

上传、排序、发布、封面设置和删除按相册串行处理。并发上传变更照片清单后，旧的排序请求返回 `400`，刷新清单后即可重试。

## CORS

后台页面与 API 分属不同来源时，后台来源必须列入 `FRONTEND_ORIGINS`。相册照片排序的预检允许 `PUT`。

Rendering 服务端查询 CMS 相册接口。浏览器通过 Rendering 同域接口分页和上报。文章和站点的跨域上报配置见 [统计对接](../operations/rendering-blog-analytics-integration.md)。
