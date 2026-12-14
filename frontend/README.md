# Frontend

本目录是 Sub2API 的 Vue 3 管理与用户界面，使用 TypeScript、Vite、Pinia、Vue Router、Tailwind CSS 和 Vitest。依赖统一由 pnpm 管理。

## 启动与构建

```sh
cd frontend
pnpm install --frozen-lockfile
pnpm run dev
```

Vite 默认监听 `3000`，后端代理默认指向 `http://localhost:8080`。可通过 `VITE_DEV_PORT` 和 `VITE_DEV_PROXY_TARGET` 覆盖。

```sh
pnpm run lint:check
pnpm run typecheck
pnpm run test:run
pnpm run build
```

生产构建输出到 `../backend/internal/transport/webassets/dist/`，由后端嵌入。不要直接编辑该生成目录。`vite.config.ts` 是唯一的 Vite 配置事实源；package scripts 会显式选择它，忽略 TypeScript 增量编译可能留下的 `vite.config.js`。

## 源码索引

全部 feature、公共页面的功能入口及目录 README 见 [功能总览与文档索引](../docs/FEATURES.md)。新增 feature 或公共 owner 时同步维护该索引与同目录 README。

| 路径 | 作用 |
| --- | --- |
| `src/main.ts` | 应用启动、Pinia、公开设置、i18n 和 Router 初始化 |
| `src/App.vue` | 全局壳层和应用生命周期 |
| `src/core/` | 应用级基础能力：Router、HTTP/session、i18n、全局 Store、主题、服务、常量和工具 |
| `src/common/` | 跨功能复用的页面、组件、composable 和 UI 类型 |
| `src/features/<domain>/` | 业务垂直切片；包含 datasource、页面、组件、composable、领域 Store 和相邻测试 |
| `src/features/<domain>/data/datasources/` | 对应功能的请求协议、响应类型和 API 调用 |
| `src/features/<domain>/presentation/` | 对应功能的页面、组件、交互逻辑和 Store |
| `src/types/` | 仍被多个功能共享的协议类型和全局类型声明 |
| `src/assets/`, `src/core/themes/` | 静态资源、全局样式和专题样式 |

真实的应用级入口如下：

- Router：`src/core/routes/index.ts`
- HTTP client 与 session：`src/core/networks/client.ts`, `tokenStore.ts`, `sessionRefresh.ts`
- 全局 Store：`src/core/stores/`；领域 Store：对应 `src/features/<domain>/presentation/stores/`
- i18n：`src/core/i18n/index.ts` 与 `src/core/i18n/locales/`
- 主题：`src/core/themes/style.css` 及同目录专题样式

## 首屏与按需加载

[分区静态加速](../docs/FRONTEND_STATIC_ACCELERATION_PLAN.md)保持路由根路径，JS 预加载和异步 CSS 跟随入口模块所在目录。构建时生成 `frontend-assets.json`，发布时将经过校验的文件与文档站合并。自定义首页内容只在需要时导入 `CustomHomeContent.vue`，仍必须经过原清洗和 iframe 隔离。

- i18n 启动只加载 `base`。管理路由复用 `user` 和 `admin`，账号、设置、运维另有 `adminAccounts`、`adminSettings`、`adminOps`，被其他功能复用的词条也按实际消费路由加载。`src/core/i18n/index.ts` 定义加载映射，`routeLocaleCoverage.spec.ts` 用实际加载器检查每条路由及异步组件的静态文案。
- 跨用户端和管理端复用的组件必须使用所有消费路由都能加载的词表 owner。`routeLocaleCoverage.spec.ts` 会按每条路由的实际 scope 扫描静态组件依赖，关键共享组件还应使用真实 runtime message 在中英文和用户/管理员权限组合下验证，禁止把 `admin.*` 等未加载 key 原样渲染到界面。
- 公告、管理员合规等非必现的全局对话框使用 `defineAsyncComponent` 并只在状态需要时挂载。不要把低频弹窗或它们的重依赖静态导入应用壳层。
- `vite.config.ts` 将 Markdown、二维码、表格虚拟化、引导、支付和导出等低频依赖拆为独立 chunk。新增重依赖后检查生产 `index.html` 的 `modulepreload`，避免它重新进入匿名用户首屏。
- `index.html` 中的 `#app-logo-preload` 是登录页 Logo 的高优先级预加载入口。修改其结构时同步检查 Vite 开发态 branding 注入和后端 `internal/transport/webassets` 的生产 HTML 注入，确保自定义 Logo 使用同一 URL。
- 公共首页的 `home_content` HTML 必须经过展示型 allowlist 清洗；脚本、事件属性、表单和嵌入对象不得进入同源 DOM。URL 模式只接受绝对 HTTP(S)，默认在无同源权限、无 referrer 的 sandbox iframe 中运行；仅 HTTPS、端口一致且同注册域的可信子域或兄弟子域保留自身 origin 和弹窗能力。
- 运行时 `v-html` 和直接 `innerHTML` 受 `src/__tests__/dynamicHtmlSecurity.spec.ts` 精确清单约束。新增动态 HTML sink 必须先建立明确 sanitizer/常量 owner，不得通过扩大基线绕过。
- 自定义 Markdown 中的 iframe 必须经过 URL 协议校验，并强制无同源权限 sandbox、`no-referrer`、懒加载和本地化标题；非法、`srcdoc` 或事件处理器 iframe 必须被删除。
- 后端状态、模式和类型枚举不得直接拼接翻译 key。共享或可扩展枚举必须通过显式 resolver 映射，并对未来值回退到本地化“未知”，相邻测试需覆盖中英文与异常值。
- 动态翻译 key 受 `src/__tests__/dynamicLocaleMapping.spec.ts` 精确清单约束；新增插值或字符串拼接前必须确认值来自本地闭合集合，API/持久化枚举必须先进入显式 resolver。所有 `/admin` 路由同时受 `adminRouteAccess.spec.ts` 的管理员 meta 门禁约束。

## 模块分层

推荐依赖方向：

```text
main / core routes
  -> feature presentation (page / widget / composable / store)
  -> feature data datasource
  -> core networks
  -> backend

feature presentation -> common widgets/composables + core services/stores/utils
```

- `features/<domain>` 是业务代码的默认 owner。页面放 `presentation/pages/`，领域组件放 `presentation/widgets/`，领域交互放 `presentation/composables/`，API 放 `data/datasources/`。
- `common` 只保存不属于单一业务的复用能力。业务协议、管理端 API 和领域 Store 不应下沉到 `common`。
- `core` 保存应用级运行能力和组合入口。统一认证头、401 刷新、URL 处理和错误拦截集中在 `core/networks`。
- Store 只保存跨页面共享、需要缓存或具备明确启动/停止生命周期的状态；领域 Store 跟随所属 feature。
- 跨 feature 协作应导入明确的 owner 文件，避免新增无归属的顶层聚合模块。
- 认证状态通过 `features/auth/index.ts` 的稳定入口复用，敏感操作弹窗通过 `features/auth/totpStepUpDialog.ts` 单独公开；其他 feature 不得直接导入 `features/auth/presentation/`。access token 仅驻留内存，持久 refresh 凭据继续由后端 HttpOnly cookie 管理。
- 支付协议和展示规则分别由 `features/billing/paymentContracts.ts` 与 `paymentDisplay.ts` 持有；订单/Provider 组件通过同目录的逐组件公开入口复用。其他 feature 不得直接导入 `features/billing/presentation/`。
- 导入明确的 feature 数据源、公开组件入口或 Store。顶层 `@/api`、`@/api/admin` 和 `@/stores` 已删除。

复杂页面采用稳定的三段式边界：page 负责路由级加载、保存和对话框编排；feature-private widget 负责表单、表格和 tab/panel；composable/resolver 负责可测试的交互状态与纯转换。源码组织拆分使用静态 import，使子模块继续归入原路由 chunk；只有现有路由懒加载和明确的按需重依赖可以使用动态 import。

所有运行时 TypeScript/Vue 模块受 ESLint 的 1500 有效行硬门禁约束，空行和注释不计入。接近上限时按领域职责拆分，不以新增全局 Store、无归属 barrel、一对一 DTO/反射层或把代码搬进 composable/datasource 来转移复杂度。

`eslint/architecture-boundaries.cjs` 禁止已移除的旧导入、访问其他 feature 的私有 `presentation` 以及违反分层方向的相对导入。静态导入、动态导入和重新导出都适用。

从仓库根目录运行 `pnpm --dir frontend exec vite build --config vite.config.ts --manifest`，再执行 `python3 tools/check_frontend_chunks.py`。该检查读取 Vite 构建结果，确保账号弹窗、非默认设置标签、服务商弹窗、管理端词典、验证码和表格导出按需加载。

## 认证和权限

短期 access token 保存在内存中，刷新凭据由后端 HttpOnly cookie 管理。`src/core/networks/client.ts` 会合并并发 401 刷新并重试请求。

Router guard 提供页面跳转和功能开关体验，但不是安全边界。管理员、step-up、用户身份和功能权限必须由后端再次验证。

修改登录/刷新流程时同时检查：

- `src/features/auth/presentation/stores/authStore.ts`
- `src/features/auth/data/datasources/authDatasource.ts`
- `src/core/networks/tokenStore.ts`, `sessionRefresh.ts`, `client.ts`
- `src/core/routes/index.ts`
- `src/features/auth/presentation/pages/`

## 添加页面

1. 选择或创建 `src/features/<domain>/`，页面放入 `presentation/pages/`，复杂 UI 拆入 `presentation/widgets/`。
2. 在 `src/core/routes/index.ts` 添加懒加载路由和准确 meta。
3. 在该 feature 的 `data/datasources/` 增加请求；只有真正跨 feature 的协议类型才放 `src/types/`。
4. 新增用户可见文案到 `src/core/i18n/locales/` 的所有受支持语言。
5. 更新导航可见性和后端权限。
6. 添加相邻 Vitest，并运行 lint/typecheck。

路由约定见 [src/core/routes/README.md](src/core/routes/README.md)。

## 状态选择

使用以下判断避免 store 膨胀：

| 状态范围 | 放置位置 |
| --- | --- |
| 单个组件内部 | 组件 `ref` / `computed` |
| 同一 feature 内多个组件 | `presentation/composables/` 或页面级状态 |
| 同一 feature 多页面共享、需要缓存 | `features/<domain>/presentation/stores/` |
| 全应用共享的运行状态 | `core/stores/` |
| URL 可表达的筛选/分页 | route query |
| 后端持久事实 | API + 后端数据库，不以 localStorage 作为事实源 |

Store 索引见 [src/core/stores/README.md](src/core/stores/README.md)。

## 测试

测试与源码相邻或放在同域 `__tests__/`。共享模块的风险高于单页面，应扩大测试范围。

```sh
# 单文件
pnpm exec vitest run src/features/admin-settings/__tests__/SettingsPage.spec.ts

# 全部前端测试
pnpm run test:run

# 静态检查
pnpm run lint:check
pnpm run typecheck
```

涉及路由、认证、API client、共享 store 或构建分包时，至少运行相关 spec、lint 和 typecheck。支付、图片、表格等交互页面还应验证 loading、empty、error 和权限受限状态。

`make test-frontend` 的关键测试集包含全路由词表 scope 检查与共享分组组件的跨权限渲染检查；修改共享组件文案、locale scope 或路由权限时必须保持两项通过。

## 维护规则

- 使用 `@/` 别名导入 `src/` 内容。
- 不混用 npm/yarn，不提交 `node_modules/` 和构建缓存。
- 不在页面中创建第二套 Axios client 或 token 刷新逻辑。
- 跨 feature 共享组件或状态时通过公开入口导入。
- 不把后端实体直接当作 UI 状态；通过类型和映射隔离可选字段与兼容字段。
- 大页面在所属 feature 内按 page 编排、widget 展示、composable 交互和 datasource 协议拆分；保持原路由 chunk、请求时序与局部状态 owner。
- 目录或公共约定变化时更新本 README 和最近的子目录 README。
