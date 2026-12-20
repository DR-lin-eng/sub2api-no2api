# Sub2API 文档站

公开文档站由 [VitePress](https://vitepress.dev/) 生成。站点管理员从[搭建与验收](admin/start.md)或[接入厂商](admin/providers/index.md)开始。调用方从[快速开始](guide/quickstart.md)或[端点参考](api/index.md)开始。[海外文档站](https://sub2apiword.chatapi.dpdns.org/)与国内 EdgeOne Pages 使用相同文档，可在 `/s2a/<buildId>/assets/` 同时提供应用文件。文档不会编入 Sub2API 二进制或业务镜像。

## 目录

| 路径 | 内容 |
| --- | --- |
| `index.md` | 按角色、任务和厂商导航的首页 |
| `guide/` | 概览、密钥管理、快速开始、认证、流式响应、错误处理 |
| `api/` | 网关端点参考 |
| `clients/` | CLI、桌面客户端、IDE 与 SDK 图解 |
| `admin/` | 部署升级、站点与人员设置、账号和分组、渠道定价、监控、支付、备份与故障定位。原 `/admin/` 继续提供 Admin API |
| `admin/providers/` | 各上游平台的账号、协议和验证步骤 |
| `public/manual/` | 中文控制台演示图，WebP 格式 |
| `.vitepress/config.ts` | 导航、侧边栏、搜索和站点路径 |
| `.vitepress/theme/` | 主题、厂商索引、配图查看器、文本费用试算和网关地址替换 |

## 本地预览与构建

从仓库根目录执行，使用 Node.js 24 和 `package.json` 指定的 pnpm。

```sh
pnpm --dir docs-site install --frozen-lockfile
pnpm --dir docs-site run dev      # 本地预览
pnpm --dir docs-site run build    # 输出到 docs-site/.vitepress/dist
pnpm --dir docs-site run preview  # 预览生产产物，重新构建后重启预览
```

也可以从仓库根目录执行 `make build-docs-site`。在 Docker 中可用以下命令做隔离构建。只挂载文档源码，Git 历史用于生成已有页面的更新时间，容器退出后自动清理。

```sh
git fast-export HEAD -- docs-site | docker run --rm -i --cpus 2 --memory 2g \
  -v "$PWD/docs-site:/source:ro" -w /check node:24-alpine sh -ec '
    cat > /tmp/docs.history
    apk add --no-cache git
    npm install --global pnpm@11.17.0
    git init -q
    git fast-import --quiet < /tmp/docs.history
    mkdir -p docs-site/.vitepress
    cp -R /source/*.md /source/*.json /source/*.yaml /source/admin /source/api /source/clients /source/guide /source/public docs-site/
    cp -R /source/.vitepress/config.ts /source/.vitepress/theme docs-site/.vitepress/
    pnpm --dir docs-site install --frozen-lockfile
    DOCS_BASE=/ pnpm --dir docs-site run build
  '
```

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
- 管理手册写明菜单、前置条件、字段、保存后的结果、验证方法和常见误配。厂商与账号类型对照 `frontend/src/core/constants/`、对应 feature 的表单和 `backend/internal/domain/platforms.go`。价格、权限与路由以实现为准。设计与内部运维细节继续在 `docs/` 维护。
- 配图在隔离的中文界面中使用演示账号和占位数据。裁剪到相关表单并检查域名、令牌、回调和用户信息。把处理后的 WebP 存入 `public/manual/`，正文使用 `<DocShot name="group" width="1299" height="1058" caption="创建分组时的名称、平台与倍率" />`。宽高使用成品图的实际像素，避免懒加载时目录定位偏移。竖图可加 `narrow`。原始截图留在本地。
- 新页面登记到 `.vitepress/config.ts` 的对应侧栏。新增厂商还需更新 `Providers.vue` 的入口和 `public/providers.svg` 的图标。图片与链接使用站点 base，不占用 `/s2a/`。
- 验收时从首页打开角色与厂商入口，检查桌面和移动端的导航、锚点、搜索、图片放大、试算、网关地址替换与重置。确认 `DOCS_BASE=/` 和子路径构建的资源地址正确。
