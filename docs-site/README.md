# Sub2API 文档站

公开文档站由 [VitePress](https://vitepress.dev/) 生成。按菜单名、路径或任务找教程，请从[功能索引](guide/directory.md)进入。用户可从[控制台使用](guide/account.md)或[媒体工坊图解](guide/studio.md)开始。集成开发请先[选择接口与凭据](develop/index.md)。站点管理员从[搭建与验收](admin/start.md)或[接入厂商](admin/providers/index.md)开始。调用方从[快速开始](guide/quickstart.md)或[端点参考](api/index.md)开始。[海外文档站](https://sub2apiword.chatapi.dpdns.org/)与国内 EdgeOne Pages 使用相同文档，可在 `/s2a/<buildId>/assets/` 同时提供应用文件。文档不会编入 Sub2API 二进制或业务镜像。

## 目录

| 路径 | 内容 |
| --- | --- |
| `index.md` | 快速开始、按功能查找和常用教程。完整厂商列表见[厂商接入](admin/providers/index.md) |
| `guide/` | 功能与路径索引、账号、模型广场、密钥、使用明细、订阅、订单、媒体、活动、客服和请求入门 |
| `api/` | 网关端点、文本协议对照、搜索、Gemini 缓存、图片、视频、文件、实时语音和 Key 查询 |
| `clients/` | CLI、桌面客户端、IDE 与 SDK 图解 |
| `admin/` | 部署升级、站点与人员设置、账号和分组、渠道定价、监控、支付、备份与故障定位。原 `/admin/` 继续提供 Admin API |
| `admin/providers/` | 各上游平台的账号、协议和验证步骤 |
| `develop/` | OAuth2、管理 MCP、支付集成、嵌入页、架构、开发、迁移和构建发布 |
| `public/manual/` | 控制台与直链教程示例图，WebP 格式。收款示例沿用[仓库内演示图](../docs/crypto-payment/README.md)，不含可用凭据 |
| `.vitepress/check_site.py` | Python 3 标准库校验已构建页面、资源、锚点与截图尺寸，可选对照当前项目路由 |
| `.vitepress/config.ts` | 导航、侧边栏、搜索和站点路径 |
| `.vitepress/theme/` | 主题、路径查找、厂商索引、协议对照、请求链路图、配图查看器、费用试算和网关地址替换 |

## 本地预览与构建

从仓库根目录执行，使用 Node.js 24 和 `package.json` 指定的 pnpm。

```sh
pnpm --dir docs-site install --frozen-lockfile
pnpm --dir docs-site run dev      # 本地预览
pnpm --dir docs-site run build    # 输出到 docs-site/.vitepress/dist
python3 docs-site/.vitepress/check_site.py --project .
pnpm --dir docs-site run preview  # 预览生产产物，重新构建后重启预览
```

校验默认读取 `docs-site/.vitepress/dist`。若以 `DOCS_BASE=/handbook/` 构建，校验时传相同环境变量或 `--base /handbook/`。`--project .` 额外核对 Vue Router 的页面与别名、网关主要方法与路径是否出现在手册中。它按当前路由声明格式解析，跳过 404、重复的兼容别名，并对通配分发路径检查代表性操作。该检查不验证权限、字段、外部链接或实际供应商能力。新增页面请同时维护[导航](.vitepress/config.ts)、[功能索引](guide/directory.md)和相关章节。新增端点同步[总览](api/index.md)或[批处理表](api/images-batch.md)。

也可以从仓库根目录执行 `make build-docs-site`。在 Docker 中可用以下命令做隔离构建。只挂载文档源码，Git 历史用于生成已有页面的更新时间，容器退出后自动清理。

```sh
git fast-export HEAD -- docs-site | docker run --rm -i --cpus 2 --memory 2g \
  -v "$PWD/docs-site:/source:ro" -w /check node:24-alpine sh -ec '
    cat > /tmp/docs.history
    apk add --no-cache git python3
    npm install --global pnpm@11.17.0
    git init -q
    git fast-import --quiet < /tmp/docs.history
    git symbolic-ref HEAD "$(git for-each-ref --count=1 --format="%(refname)" refs/heads)"
    git read-tree HEAD
    mkdir -p docs-site/.vitepress
    cp -R /source/*.md /source/*.json /source/*.yaml /source/admin /source/api /source/clients /source/guide /source/develop /source/public docs-site/
    cp -R /source/.vitepress/config.ts /source/.vitepress/check_site.py /source/.vitepress/theme docs-site/.vitepress/
    pnpm --dir docs-site install --frozen-lockfile
    DOCS_BASE=/ pnpm --dir docs-site run build
    python3 docs-site/.vitepress/check_site.py --base /
  '
```

该 Docker 示例仅挂载文档站，因此只验证生成物。完整检出和 Docs Site 工作流加 `--project .` 验证源码覆盖。对控制台取图时使用独立演示库。使用 [file.sang.pub](https://file.sang.pub/) 的直链教程只需要上传首页和本地演示表单截图，不要向外站上传用户素材。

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
- 首页只保留常用入口，新增教程优先加入功能索引和对应侧栏。验收时从首页打开功能索引、图生视频和厂商接入，检查桌面和移动端的导航、锚点、搜索、图片放大、试算、网关地址替换与重置。确认 `DOCS_BASE=/` 和子路径构建的资源地址正确。
