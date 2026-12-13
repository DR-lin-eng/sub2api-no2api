# Embedded Web Assets

本包负责把 `frontend` 构建产物嵌入发布版后端，并提供 HTML/静态文件缓存。

| 文件/目录 | 作用 |
| --- | --- |
| `embed_on.go` | release 构建嵌入 `dist/` |
| `embed_off.go` | 非嵌入构建的兼容实现 |
| `html_cache.go` | 注入公开设置后的 HTML 缓存 |
| `html_cache_headers.go` | 设置注入 HTML 的浏览器/共享缓存禁用策略；nonce 响应不复用 304 |
| `static_cache.go` | 静态资源缓存策略 |
| `dist/` | 前端构建输出，不手工编辑 |

前端输出目录由 `frontend/vite.config.ts` 指向本目录。

缓存未命中时，`injectSiteBranding` 从公开设置中读取站名、副标题和图标，先替换静态模板的标签，再由 `injectSettings` 写入完整设置。缓存保存带占位符的页面。每个请求独立替换 nonce，只有无 nonce 且 ETag 匹配时才返回 304。

在仓库根目录完成 `make build-frontend` 后，从 `backend/` 运行 `go test -tags=embed ./internal/transport/webassets`。基准 `BenchmarkFrontendServerInjectSettings` 测量首次渲染，`BenchmarkFrontendServerServeIndexHTML` 测量复用缓存的请求。

`embed_on.go` 的 bypass 清单必须覆盖所有机器协议入口。OAuth2 discovery、token、userinfo 和 revoke 会继续进入 Gin 路由；`/oauth/authorize` 则保留为 SPA 授权页。
