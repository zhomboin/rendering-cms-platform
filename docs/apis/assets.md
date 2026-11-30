# 文件 API

后台资源接口提供上传、列表、下载链接及审计。所有接口前缀为 `/api/v1`。

## 约束

- 文件内容只进入 S3 兼容对象存储，不写入 Git 仓库或前端 `public/` 目录。
- 所有资源 API 都需要后台认证。
- 下载链接生成时必须写入 `download_events`。
- 下载审计只保存 IP 哈希，不保存原始 IP。

## 允许上传类型

- `image/png`
- `image/jpeg`
- `image/webp`
- `application/pdf`
- `text/plain`
- `application/zip`

PNG、JPEG、WebP 图片最大 50MB（52,428,800 字节）；PDF、TXT、ZIP 最大 20MB（20,971,520 字节）。恰好上限可上传，零字节或超出对应上限拒绝。

## 资源模型

```json
{
  "assetId": "uuid",
  "filename": "diagram.webp",
  "contentType": "image/webp",
  "byteSize": 384000,
  "publicUrl": null,
  "createdBy": "uuid",
  "createdAt": "2026-04-30T00:00:00Z",
  "status": "active",
  "deletedAt": null
}
```

## 资源列表

```http
GET /api/v1/admin/assets
Authorization: Bearer <jwt-token>
```

说明：

- 返回后台已创建的资源元数据。
- 按上传时间倒序排列。
- 列表包含不同状态；文章图库仅选择 active 且 deletedAt 为空、类型为 PNG/JPEG/WebP 并已有有效长期 publicUrl 的资源。临时下载地址不能作为文章图库地址，选择图片不调用下载签名或改变资源权限。

## 申请预签名上传 URL

```http
POST /api/v1/admin/assets/upload-url
Authorization: Bearer <jwt-token>
Content-Type: application/json
```

请求体：

```json
{
  "filename": "diagram.webp",
  "contentType": "image/webp",
  "byteSize": 384000,
  "usage": "blog-image"
}
```

响应：

```json
{
  "asset": {
    "assetId": "uuid",
    "filename": "diagram.webp",
    "contentType": "image/webp",
    "byteSize": 384000,
    "publicUrl": "https://files.example.com/blog/2026/04/example.webp",
    "createdBy": "uuid",
    "createdAt": "2026-04-30T00:00:00Z",
    "status": "active",
    "deletedAt": null
  },
  "uploadUrl": "https://object-storage/presigned-url",
  "method": "PUT",
  "headers": {
    "Content-Type": "image/webp"
  },
  "expiresInSeconds": 900
}
```

说明：

- 前端在申请上传地址前校验大小；后端按图片 50MB、其它允许文件 20MB 校验文件名、类型和大小，签名成功后写入 `assets` 记录。
- 客户端使用返回的 `uploadUrl` 和 `headers` 直接上传到对象存储。
- 预签名 PUT URL 绑定 `Content-Type` 和 `Content-Length`；客户端上传的实际内容长度必须与申请 URL 时的 `byteSize` 一致，否则对象存储应拒绝请求；实际字节数受对应文件类型上限约束。
- 生产环境对象存储为 Cloudflare R2，`uploadUrl` 会指向 R2 S3 API 端点；前端无需感知具体供应商。
- R2 bucket 必须配置 CORS，允许后台前端来源使用 `PUT` 并携带 `Content-Type` 和浏览器自动发送的 `Content-Length`。
- `usage` 可选，默认为 `asset-file`；文章编辑器上传正文图片时传 `blog-image`。
- `blog-image` 会按 `S3_BLOG_IMAGE_PREFIX/YYYY/MM/<uuid>.<ext>` 生成对象 key，并返回 `publicUrl`。未配置 `S3_PUBLIC_BASE_URL` 时返回 503，签名失败返回 500，两种情况都不会创建资源记录。
- 普通资源上传按 `S3_ASSET_FILE_PREFIX/YYYY/MM/<uuid>.<ext>` 生成对象 key，默认不返回公开 URL，通过下载预签名 URL 访问。

## 申请预签名下载 URL

```http
GET /api/v1/admin/assets/{id}/download-url
Authorization: Bearer <jwt-token>
```

响应：

```json
{
  "asset": {
    "assetId": "uuid",
    "filename": "diagram.webp",
    "contentType": "image/webp",
    "byteSize": 384000,
    "publicUrl": null,
    "createdBy": "uuid",
    "createdAt": "2026-04-30T00:00:00Z",
    "status": "active",
    "deletedAt": null
  },
  "downloadUrl": "https://object-storage/presigned-url",
  "expiresInSeconds": 900
}
```

说明：

- 生产环境 `downloadUrl` 会指向 Cloudflare R2 S3 API 端点。
- R2 bucket 必须配置 CORS，允许后台前端来源使用 `GET`。

- 每次生成下载 URL 都写入 `download_events`。
- 下载审计只记录 `asset_id`、`ip_hash`、`user_agent` 和时间。

## 更新资源状态

```http
PATCH /api/v1/admin/assets/{id}
Authorization: Bearer <jwt-token>
Content-Type: application/json
```

请求体：

```json
{
  "status": "deleted"
}
```

说明：

- 更新资源状态，允许值为 `active`、`archived`、`deleted`。
- 资源删除采用软删除，设置 `status=deleted` 和 `deleted_at`，不立即删除对象存储文件。
- 状态改回 `active` 或 `archived` 时清空 `deleted_at`。
