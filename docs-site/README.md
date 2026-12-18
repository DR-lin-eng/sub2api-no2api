# Sub2API 文档站

面向 API 调用方的公开文档站由 [VitePress](https://vitepress.dev/) 生成。[海外文档站](https://sub2apiword.chatapi.dpdns.org/)与国内 EdgeOne Pages 使用相同文档，可在 `/s2a/<buildId>/assets/` 同时提供应用文件。文档不会编入 Sub2API 二进制或业务镜像。

## 目录

| 路径 | 内容 |
| --- | --- |
| `index.md` | 首页 |
| `guide/` | 概览、快速开始、认证、流式响应、错误处理 |
| `api/` | 网关端点参考 |
| `clients/` | Claude Code、Codex CLI、Gemini CLI 和官方 SDK 的接入方式 |
| `admin/` | Admin API 概要 |
| `.vitepress/config.ts` | 导航、侧边栏、搜索和站点路径 |
| `.vitepress/theme/` | 主题样式、端点标签组件和网关地址替换 |

## 本地预览与构建

```sh
pnpm --dir docs-site install
pnpm --dir docs-site run dev      # 本地预览
pnpm --dir docs-site run build    # 输出到 docs-site/.vitepress/dist
```

也可以从仓库根目录执行 `make build-docs-site`。

## 发布

日常推送 `main` 时，主线镜像成功后只更新 GitHub Pages。在 **Actions → Release → Run workflow** 选择 `main` 发版后，[Docs Site](../.github/workflows/docs-site.yml) 自动重建 VitePress，使用该版本二进制内嵌的 `frontend-dist`，发布 GitHub Pages 和腾讯 EdgeOne。无需维护单独的发布分支。

通过版本标签发版时，[Release documentation](../.github/workflows/release-docs.yml) 在 Release 成功后从默认分支接续。通过 Releases 页面手动发布时，发布事件会请求重建当前文档。普通 Docs Site 手动运行请将发布编号留空，只更新 GitHub Pages。PR 只校验构建。

[合并脚本](../tools/assemble-pages.mjs)接收文档、应用、全新输出目录和可选的上一份历史目录。GitHub 使用 `site/`，腾讯使用相同目录并额外加入 [edgeone.json](edgeone.json)。[腾讯上传脚本](../tools/deploy-edgeone.mjs)使用官方 Makers SDK，只访问腾讯云中国站的现有直传项目。不要给该项目绑定 Git 自动构建。完整构建命令、发布配置、预览与回滚见[前端静态资源加速](../docs/FRONTEND_STATIC_ACCELERATION_PLAN.md)。

首次使用前，在仓库的 **Settings → Pages → Build and deployment** 把 **Source** 设为 **GitHub Actions**。

站点路径由构建时的 `DOCS_BASE` 决定。当前发布工作流将它设为 `/`，与 GitHub Pages 中配置的自定义域名根路径一致。

## 编写约定

- 示例中的网关地址统一写 `https://api.example.com`。读者在侧边栏填入自己的地址后，页面上的这个占位符会被替换。链接后加 `?base_url=https://你的域名` 可以预先填好。来自链接的地址只在当前标签页有效，且只接受不含 shell 特殊字符的 http(s) 地址。
- 示例中的 Key 写 `sk-your-api-key` 或环境变量，不要写入真实凭据。
- 端点行为以 `backend/internal/transport/http/server/routes/gateway.go` 和对应 handler 为准。路由或响应格式变化时，在同一个改动里更新这里的页面。
- 本站只写调用方需要的内容。部署、架构和运维专题留在 `docs/`，需要时从页面链接过去。
- 新增页面后在 `.vitepress/config.ts` 的 `sidebar` 中登记。
