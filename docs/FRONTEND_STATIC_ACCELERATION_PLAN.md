# 前端静态资源加速与文档站发布

主站继续提供 HTML、会话、支付和业务接口。两个文档站同时托管与程序匹配的 JS、CSS。节点首次请求或缓存失效时，文件由 Pages 提供，不经过业务 VPS。

**默认关闭。** 已有部署升级后继续使用内嵌资源。本功能使用现有设置表，无需迁移，也无需在业务服务器上保存 EdgeOne 令牌。

## 站长如何启用

用完整管理员账号打开 **系统设置 → 通用设置 → 前端静态资源加速**。可以搜索“加速”或“CDN”，也可直接打开主站的 `/admin/settings?tab=general&section=frontend-assets`。选择各地区来源，开启开关并保存。启用二次验证的站点沿用原来的验证流程。

| 设置 | 默认值 | 可选操作 |
| --- | --- | --- |
| 前端静态资源加速 | 关闭 | 关闭时不探测、不加载外部应用资源 |
| 中国大陆 | `https://sub2apicdnjs.linzefeng.top` | 选择本站内嵌资源或已批准的 HTTPS 站点 |
| 海外及其他地区 | `https://sub2apiword.chatapi.dpdns.org` | 可独立切回本站 |
| 无法识别地区时 | 本站内嵌资源 | 可指定跟随中国大陆或海外设置 |

两地根路径都展示同一份 VitePress 文档。访问文档不会自动下载应用分包。文档导航、站内搜索和目录不显示应用资源，但知道地址的任何人仍可访问公开文件。

### 使用预览域名验证

本次测试使用 [EdgeOne 预览文档站](https://sub2apiyulan.linzefeng.top/)。该域名只在测试实例中额外授权，未替换正式默认值。若需在自己的预览实例中使用，在部署目录的 `.env` 增加以下一行，再按原部署方式重建应用容器。只为添加新域名需要重建，后台更换已批准的选项无需重启。

```dotenv
SERVER_FRONTEND_ASSET_ORIGINS=https://sub2apiyulan.linzefeng.top
```

也可在配置文件设置 `server.frontend_asset_origins` 字符串数组。非空环境变量会覆盖文件中的附加列表，多个来源以逗号分隔，最多 16 个。只接受以 `https://` 开头的完整 DNS 根地址，不含路径、通配符、端口、凭据、查询或锚点。

1. 先将中国大陆改为预览域，海外选本地。未接入可信地域头的测试机，可将“无法识别地区时”改为“使用中国大陆设置”。
2. 保存并重新打开主站首页。首次请求仍从本地加载，同时启动后台校验。校验成功后再刷新页面。
3. 查看 HTML 的 `X-Sub2API-Assets` 响应头，`cn` 表示走中国大陆设置，`global` 表示走海外设置，`local` 表示本地。外部候选有效时，`X-Sub2API-Asset-Build` 给出本机期望的构建指纹。关闭功能、安装和特殊页面可能没有这两个头。
4. 浏览器 Network 中确认应用 JS、CSS 来自所选域名的 `/s2a/<buildId>/assets/`。登录、`/api/v1/`、网关、SSE、WebSocket 仍走主站。检查两地正式域名时使用其对应的实际版本目录。
5. 出现异常时，先打开 `/admin/settings?__asset_try=local`，按地区切回本站或关闭总开关。正常保存会立即清除本实例模板缓存，其他实例在下次缓存过期时更新，缓存期为 60 秒。已经打开的页面在下次重新加载时切换。

### 只有一个站点反复回退时，检查主站 CSP

打开浏览器开发者工具的 Network，勾选保留日志，重新访问不带 `__asset_try=local` 的 `/login`。先检查首次 HTML 响应的 `Content-Security-Policy` 和最早失败的资源。回退页的策略只用于本地加载。在控制台用 `fetch()` 重发脚本请求会检查 `connect-src`，原本的脚本和样式加载则分别受 `script-src`、`style-src` 或对应的 `-elem` 指令约束。

浏览器会[同时执行多条强制 CSP](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy#multiple_content_security_policies)。若应用已按版本放行资源，而反代又追加一条固定策略，仍可能触发回退。看到 `Unrecognized Content-Security-Policy directive 'Content-Security-Policy'` 时，检查响应头的值是否重复包含了头名。

- 保留带每次请求独立 nonce 的应用策略。检查反代、站点面板和边缘的响应头配置。若额外策略没有独立用途，备份后停用该条追加规则，保留仍需执行的站点限制。不要隐藏应用的 CSP。
- 若必须保留额外策略，响应头值只填策略内容。将两个已批准静态站的 `https://域名/s2a/` 路径分别追加到现有脚本、样式、图片、字体和连接来源列表。已有 `script-src-elem` 或 `style-src-elem` 时也要检查。不要重复声明同名指令。静态资源的跨域读取无需放宽主站 API 的 CORS。
- 保存并重载代理后，在选中外部来源的请求上复查。确认入口 JS、CSS 和动态分包都来自对应版本目录，没有再次跳转到本地回退地址。

### 地区识别

[Go 前端服务](../backend/internal/transport/webassets/frontend_assets.go) 只使用[客户端 IP 解析器](../backend/internal/shared/ip/resolver.go)判定可信的直接对端。优先读取 `CF-IPCountry`，缺失时读取 `X-Country-Code`。中国大陆使用 `CN`，其他常规两字母地区码使用海外设置。重复、格式错误、`XX`、`ZZ`、不可信或无地域头时走未知地区设置。未配置地域来源时，默认所有人都使用本地。

在反代上清除访客自带的地域头，再由可信边缘服务或本机 GeoIP 设置。Cloudflare 可用 [IP Geolocation](https://developers.cloudflare.com/network/ip-geolocation/) 提供国家码。部署在私网反代后时，需要按[入口指南](../deploy/EDGE_SECURITY.md)配置可信代理。不要为了测试信任所有 IP。地区判断不涉及用户权限。

## 同一份文件如何发布到两个站点

```text
站点根目录
├── index.html、404.html、hashmap.json、logo.svg  文档原文件
├── guide/、api/、clients/、admin/、develop/               文档页面
├── assets/                                     VitePress 资源和搜索索引
└── s2a/
    ├── <当前 buildId>/
    │   ├── ready.txt                            版本标记
    │   └── assets/                              应用哈希文件
    └── <旧 buildId>/                           旧标签页和回滚所需文件
```

[构建配置](../frontend/vite.config.ts) 将 Vite 实际输出的哈希文件路径排序，逐文件计算 SHA-384，生成 `frontend-assets.json`。该清单原始字节的 SHA-256 是 `buildId`。Go 按内嵌清单读取，在首次启用时验证本地文件。镜像与站点即使版本号相同，文件不同也不会共用目录。

[合并脚本](../tools/assemble-pages.mjs) 在 VitePress 完成后追加资源，校验文件名、摘要、目录、容量和旧版本，拒绝覆盖文档预先占用的 `s2a/`。应用的 HTML、运行时设置、源文件、sourcemap 和历史索引均不复制到公共目录。脚本保留至多 10 个不同构建，优先保留最近一次主线和正式版构建。按实际文件数、单文件大小及总大小检查后再交付。

### GitHub Actions

- [主线镜像](../.github/workflows/docker-image.yml) 先导出 [Dockerfile](../Dockerfile) 的 `frontend-export` 阶段，再将导出的同一目录作为编译镜像的 [BuildKit 命名上下文](https://docs.docker.com/build/ci/github-actions/named-contexts/) 和 Pages 输入。两种架构共用这份产物。
- [正式版工作流](../.github/workflows/release.yml) 复用各平台二进制已经使用的 `frontend-dist`。两个站点的文档都从默认分支编译，腾讯生产站只随发版更新。其他仓库如需启用自动调用，需显式设置仓库变量 `PAGES_ENABLED=true`。
- GitHub Pages 沿用当前仓库，Source 选择 GitHub Actions，根路径 `DOCS_BASE=/`。合并时从同仓库 GHCR 的 `pages-history-v1` 标签恢复静态资源历史。首次不存在时初始化，拉取或校验错误会停止，防止直接发布缺失旧文件的快照。该标签只存前端文件及清单，不能作为业务镜像运行。需授予该仓库工作流关联包的读写权限。
- [Docs Site](../.github/workflows/docs-site.yml) 将站点组装与发布串行排队，避免新提交取消排队中的正式版站点更新。腾讯和 GitHub Pages 使用同一份合并快照，各自执行部署。

| 入口 | GitHub Pages | EdgeOne 直传项目 |
| --- | --- | --- |
| PR | 验证构建 | 跳过 |
| 推送 `main` 或手动构建主线镜像 | 镜像成功后更新 | 跳过 |
| 单独运行 Docs Site，留空发布编号 | 从默认分支重建 | 跳过 |
| 在 `main` 手动运行 Release | 发版成功后更新 | 复用该次发版的前端文件 |
| 推送 `v*` 标签触发 Release | Release 成功后从默认分支接续 | 按原工作流运行编号下载对应前端文件 |
| 在 GitHub Releases 页面直接发布 | 收到 `release.published` 后从默认分支重建 | 复核发布编号后更新，保留历史正式版文件 |

默认入口是 **Actions → Release → Run workflow → main**。签名、发布步骤与自动生成版本号的方式不变。在该次运行里查看 `publish-docs / build`、`assemble`、`deploy` 和 `edgeone`。通过 [Release documentation](../.github/workflows/release-docs.yml) 接续的标签或网页发布，请另查对应运行。网页发布不会重签二进制，也无法为旧标签追补从未生成过的资源清单。GitHub 使用 [GITHUB_TOKEN 发布时不会再次触发普通发布事件](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/trigger-a-workflow)，因此正式版工作流保留直接调用。

### 配置腾讯官方直传

在[腾讯云中国站](https://console.cloud.tencent.com/edgeone/makers)选择**直接上传**项目。[上传脚本](../tools/deploy-edgeone.mjs)使用[官方 Makers SDK](https://www.npmjs.com/package/@edgeone/makers-sdk)，显式指定 `region: 'china'`。项目查询、上传授权、创建部署和状态查询都使用 `https://pages-api.cloud.tencent.com/v1`，失败时不会探测国际站。站点选择与项目加速区域是两个设置，脚本不新建项目，也不修改加速区域、域名或远端环境变量。绑定 Git 的项目会自行监听推送，解除仓库关联后仍可能保留 Git 项目类型。不要给直传项目配置 Git 自动构建或部署钩子。

| GitHub 配置项 | 类型 | 用途 |
| --- | --- | --- |
| `EDGEONE_PROJECT` | 仓库 Actions 变量 | 已创建的直传项目名。留空跳过腾讯发布 |
| `EDGEONE_ENVIRONMENT` | 仓库 Actions 变量 | 默认 `preview`，只有明确设置为 `production` 才部署到生产环境 |
| `EDGEONE_PROJECT_ID` | 部署环境变量 | 按 ID 查询已有项目，同时核对 ID、名称和 `Upload` 类型 |
| `EDGEONE_API_TOKEN` | 部署环境 Secret | 仅腾讯上传步骤使用，按[中国站说明](https://cloud.tencent.com/document/product/1552/127422)签发限期令牌。不得写入前端或仓库 |

在仓库 **Settings → Environments** 中将 `edgeone-production` 的可部署分支限制为 `main`，预览使用独立的 `edgeone-preview`。将对应的项目 ID 和令牌放到目标环境。无需设置 CLI 区域变量。可在仓库根目录运行以下测试，使用模拟接口，无需令牌。

```sh
npm ci --prefix tools --ignore-scripts --no-audit --no-fund
node --test tools/assemble-pages.test.mjs tools/deploy-edgeone.test.mjs
```

脚本只在目标项目、环境和部署编号均匹配且状态为 `Success` 后报告成功。失败时日志保留阶段、错误类别和可用的 HTTP 状态码，不输出原始错误、凭据或签名链接。

- `project lookup` 和 `status` 的只读查询遇到 HTTP 522 等 5xx、408、429、网络中断或超时，分别等待 5、10、20、40 秒后重试。每轮最多请求 5 次，单次超时 30 秒，不叠加 SDK 重试。日志只记录脱敏后的错误与等待时间。状态轮询只查本次返回的部署 ID，最长 10 分钟，并在脚本运行 18 分钟后停止发起查询。
- `project lookup` 阶段失败说明尚未提交部署。出现 `NOT_FOUND`、`AUTHENTICATION_FAILED` 或 `ACCESS_DENIED` 时，检查中国站项目 ID、令牌有效期和所属工作区。项目名、ID 或直传类型不匹配会终止发布。
- `upload` 阶段依次涉及 SDK 内部的项目复核、直传授权和 COS 上传。只有项目复核使用 SDK 的查询重试，最多请求 5 次。脚本只调用一次部署方法，不重放上传授权、整包上传或创建请求。
- `create deployment` 或 `status` 阶段失败时，先在中国站控制台核对该次部署，避免重复发布。相邻版本可能复用相同的前端构建，除了 `ready.txt`，还应比对站点首页与本次产物的 `index.html`。

确认尚未发布且没有更新的发版后，在原 Release 运行中仅重跑失败的 `publish-docs / edgeone` 作业，复用该次的 `edgeone-site` 产物（保留 7 天）。旧运行沿用原工作流，即使安装了旧 CLI，脚本也会从同一检出补齐 SDK 锁文件，使用中国站 SDK 完成部署。无需重新创建版本。

正式国内域名应绑定对应环境并完成平台要求的备案。默认项目域及部署域在中国大陆网络下依赖会过期的签名预览链接，跨域模块需要匿名读取，建议用[自定义域名](https://makers.edgeone.link/document/custom-domain)。参见[域名管理](https://makers.edgeone.link/document/domain-overview)、[套餐限制](https://makers.edgeone.link/document/billing-plan-comparison)和[用途说明](https://makers.edgeone.link/document/faqs)。文档和应用共用 [GitHub Pages 的站点与带宽配额](https://docs.github.com/zh/pages/getting-started-with-github-pages/github-pages-limits)，还应核对商业用途限制。拆分子目录不改变平台条款。

### 手动生成可上传站点

从仓库根目录执行。以下命令使用全新输出目录。已有已发布的应用产物时，优先直接使用与镜像匹配的原始 `dist`，省略重复构建。

```sh
mkdir -p artifacts
work=$(mktemp -d "$PWD/artifacts/pages.XXXXXX")
docker build --target frontend-export --output "type=local,dest=$work/app" .
pnpm --dir docs-site install --frozen-lockfile
pnpm --dir docs-site run build
node tools/assemble-pages.mjs docs-site/.vitepress/dist "$work/app" "$work/combined"
cp -R "$work/combined/site" "$work/edgeone"
cp docs-site/edgeone.json "$work/edgeone/"
printf 'GitHub Pages %s\nEdgeOne Pages %s\n' "$work/combined/site" "$work/edgeone"
```

下一次合并时，把上次的 `combined/history` 目录作为第四个路径参数传给脚本，避免破坏旧标签页。EdgeOne 直接上传文件夹或 ZIP，根目录须直接包含文档的 `index.html` 及 [edgeone.json](../docs-site/edgeone.json)，不要多套一层目录。GitHub Pages 使用未加入腾讯专用配置的 `combined/site`。这两个站点都无需反向代理业务接口。

## 加载和回退

| 阶段 | 处理方式 |
| --- | --- |
| 合格来源 | [后台设置](../backend/internal/application/settings/setting_frontend_assets.go)只允许部署批准的来源，读取时再次校验。完整管理员会话可修改，机器凭据或委派账号不得修改。隐藏域名列表不会写入公开设置 JSON |
| 版本可用性 | [异步校验](../backend/internal/transport/webassets/asset_readiness.go)在对应地区首次访问和到期后的下一次请求触发。匿名读取 `/s2a/<buildId>/ready.txt`，要求 200、唯一通配 CORS 头、正文匹配。5 秒超时，不跟随重定向。成功缓存 5 分钟，失败后 30 秒再试。同一来源合并并发检查，刷新期间沿用上次结果 |
| 当前页面 | 入口、预加载和主样式使用匿名跨域与 SHA-384 [SRI](https://developer.mozilla.org/en-US/docs/Web/Security/Defenses/Subresource_Integrity)。Vite 使用相对模块路径，懒加载、词典和 CSS 跟随同一构建。浏览器路由保留根路径。HTML 按请求替换 nonce，禁止共享缓存。CSP 只为所选版本目录增加权限 |
| 首次打开失败 | [引导脚本](../backend/internal/transport/webassets/asset_recovery.js)处理入口、样式或首次分包失败。前台资源加载阶段 6 秒超时，等待刷新登录态和业务接口时暂停计时。自动整页切回本地最多一次，保留路由、查询与锚点。本地失败或离线时提供手动重试。支付、OAuth 回调、安装和重置密码等特殊页面直接使用本地资源 |
| 打开后失败 | [导航恢复](../frontend/src/core/services/frontendAssets.ts)只提示用户保存草稿后从本站重新加载。空闲预取失败不强制刷新。省流量、2G 网络及回退页面不主动预取相邻路由 |
| 本地差异 | 内嵌清单缺失、损坏，或有 `data/public/assets/` 覆盖目录时保留本地。缺失的本地哈希文件返回 404 和 `no-store`，普通 SPA 深链接仍返回 HTML |

**信任范围。** 外域 JS 能在主站页面里执行。HTML 上的 SRI 只覆盖显式带摘要的标签，动态导入、异步 CSS 仍依赖受信任的发布流程。合并后，文档站的发布权限也会影响应用。只把受控域名加入列表，不为静态站共享父域会话 Cookie。保留业务端原有的 [CORS 与凭证约束](FRONTEND_CORS_DEPLOYMENT_CN.md)。

**缓存差异。** 本地哈希文件继续缓存一年。EdgeOne 使用[响应头规则](https://makers.edgeone.link/document/edgeone-json)让文档重新验证，标记 `no-store`，应用文件缓存 1 小时。实测 EdgeOne 对相同路径下的 404 也应用这条规则，因此选择较短缓存期。修复缺失文件后应复核客户端缓存。GitHub Pages 的实际缓存时间看响应头。

### 保护 VPS 的可选参数

在 [config.yaml 示例](../deploy/config.example.yaml) 或 [Compose 环境变量](../deploy/.env.example)中设置。两个参数独立于管理员开关，默认均为 0，即不限。只作用于每个正常运行实例的本地内嵌哈希文件 GET，不影响 HTML、HEAD、API、长连接或首次安装。

| 环境变量 | 配置文件键 | 含义 |
| --- | --- | --- |
| `SERVER_LOCAL_ASSET_KIB_PER_SECOND` | `server.local_asset_kib_per_second` | 每秒允许的原始文件 KiB。短时突发额度取两 MiB、一秒预算和最大分包的最大值 |
| `SERVER_LOCAL_ASSET_MAX_INFLIGHT` | `server.local_asset_max_inflight` | 同时提供的本地哈希文件 GET 数 |

这是发送前的准入预算，按未压缩整文件估算，包括范围请求，不能等同于网卡限速。超出预算返回 503、`Retry-After: 2` 和 `no-store`。先观察主站峰值再逐步配置。过低的值会影响正常首次加载。域名不可达、HTML 超时、网关或模型流量仍需按[边缘部署指南](../deploy/EDGE_SECURITY.md)独立处理。

## 2026-12-15 验证结果

基线提交 `0fad01cef`，测试在 Linux arm64 Docker 容器内进行。预览使用临时主站、PostgreSQL、Redis、测试管理员和腾讯 Preview 环境。使用实际主站入口和浏览器 Network 记录资源数量。字节数是中文冷访问所需文件逐个 gzip 6 的大小，不含 HTML、Logo、API、响应头与连接成本。

| 场景 | 主站哈希请求 | 外域哈希请求 | JS/CSS 合计 |
| --- | ---: | ---: | ---: |
| 原首页 | 14 | 0 | 285.1 KiB |
| 仅替换 HTML 地址的对照实验 | 10 | 12 | 470.6 KiB |
| 最终首页使用预览域 | 0 | 12 | 196.9 KiB |
| 最终登录页使用预览域 | 0 | 17 | 206.5 KiB |
| 关闭开关后的首页 | 12 | 0 | 196.9 KiB |

原构建只改 HTML 地址会使 Vite 的预加载与实际导入指向两个来源。最终构建修正依赖路径，并将仅用于自定义 HTML 与 iframe 的内容处理逻辑延后加载，默认首页减少约 30.9%。自定义内容仍经过原有清洗及 iframe 限制。按省流量设置暂停路由预取。

- 新旧两个版本与 93 个文档文件合并后共有 739 个站点文件。新版本 322 个应用文件全部比对，连同两个标记、旧版代表文件和文档共 334 项通过。文档首页和概览未下载应用分包。单独更新文档和恢复历史镜像的本地测试均保留原构建。
- 两种打包路径排除测试目录后输出的清单完全相同。Go 完整单测、嵌入资源和相关中间件竞态检查、前端 lint、类型检查、两片 Vitest 共 2,982 项及打包检查通过。
- Chromium 验证了首次开启、保存和读取、登录与刷新、桌面及手机布局、15 项加载故障、6 条特殊路由和关闭回退。单独将登录态刷新延迟 7.3 秒，未触发静态切换。地区分支使用测试配置和模拟可信代理，未测真实运营商分布。
- 本机 Docker 默认 DNS 返回保留网段。为验证生产校验逻辑，仅在临时应用容器中使用预览域的实际公网 DNS 解析结果，保留 TLS 和公网地址验证。正式部署不应长期固定 CDN IP。
- 首轮联调使用 EdgeOne 预览环境。PR #288 合并后，[主线运行](https://github.com/DR-lin-eng/sub2api-no2api/actions/runs/49420796654)向 GitHub Pages 发布了 93 个文档文件、322 个应用文件和 1 个标记。相同快照加入腾讯配置后，已用官方 CLI 验证直传项目的生产部署。尚未为测试创建正式软件版本，真实生产流量和跨区域延迟未测。
