# Sub2API 架构总览

本文描述当前源码中的稳定架构边界，帮助二次开发者先判断“改动应该落在哪一层”。具体接口、字段和分支以源码与测试为准。

公开文档站的[交互式请求链路图](../docs-site/develop/architecture.md)可以切换模型调用、管理查询与视频任务。文档由独立的 VitePress 项目生成，构建和资源合并见[发布说明](../docs-site/develop/release.md)。

## 系统上下文

Sub2API 是一个 Go 模块化单体：同一后端进程同时提供浏览器管理 API、面向客户端的模型网关、后台任务和嵌入式前端资源。PostgreSQL 保存业务事实，Redis 承担缓存、并发协调、队列和短期运行状态。

```mermaid
flowchart LR
    Browser["浏览器 / 管理端"] --> Frontend["Vue 3 前端"]
    SDK["Claude / OpenAI / Gemini 客户端"] --> HTTP["Gin HTTP / SSE / WebSocket"]
    Frontend --> HTTP
    HTTP --> Transport["transport: 路由、鉴权、协议映射"]
    Transport --> Application["application: 用例、网关、调度、计费"]
    Application --> Domain["domain / modules: 领域规则"]
    Application --> Ports["internal/ports: 共享端口"]
    Ports --> Infrastructure["infrastructure: 端口实现"]
    Infrastructure --> PostgreSQL[(PostgreSQL)]
    Infrastructure --> Redis[(Redis)]
    Infrastructure --> Upstream["模型、支付、邮件等上游"]
```

前端生产构建输出到 `backend/internal/transport/webassets/dist/`，随后嵌入后端二进制。开发模式下，Vite 和 Go 服务可分别运行。站长可选用[分区静态加速](FRONTEND_STATIC_ACCELERATION_PLAN.md)，两地文档站额外发布与内嵌版本一致的哈希资源。后台开关默认关闭，主站一直负责页面配置、身份和业务数据。

## 后端层级

| 层级 | 路径 | 负责 | 不负责 |
| --- | --- | --- | --- |
| 启动与装配 | `backend/cmd/server/` | 启动模式、Wire 图、生命周期、优雅退出 | 业务规则 |
| Transport | `backend/internal/transport/` | 路由、中间件、DTO、HTTP/SSE/WS 响应 | SQL、Redis 细节 |
| Application | `backend/internal/application/` | 用例编排、网关流程、调度、计费、端口接口 | Gin 路由、具体存储客户端 |
| Domain | `backend/internal/domain/` | 纯领域值与规则 | 网络、数据库、运行配置读取 |
| Modules | `backend/internal/modules/` | 可独立演进的垂直领域 | 无边界的通用 helper |
| Infrastructure | `backend/internal/infrastructure/` | PostgreSQL、Redis、缓存和外部资源端口实现 | HTTP 响应格式 |
| Platform | `backend/internal/platform/` | 配置、安全、限流等运行平台能力 | 产品业务流程 |
| Shared | `backend/internal/shared/` | 低层协议适配和无业务状态工具 | 对上层业务的反向依赖 |
| Bootstrap | `backend/internal/bootstrap/` | 首次启动和升级引导 | 常驻请求逻辑 |

推荐依赖方向：

```text
transport -> application -> domain
                    ^
                    |
infrastructure implements application ports
```

具体实现只应在 `backend/cmd/server/wire.go`、各层 `wire.go` 和生成的 `wire_gen.go` 中完成绑定。`wire_gen.go` 是生成文件，不手工编辑。

## 应用包与兼容边界

核心请求链路归属 `application/gateway`，账号快照/默认选择器/限流归属 `application/scheduler`，WS 池与租约归属 `application/openaiws`，价格和可靠结算归属 `application/billing`。登录与 API Key 在 `application/identity`；设置在 `application/settings`，各平台凭据及额度在 `application/upstream`。其余子域见 [应用索引](../backend/internal/application/README.md)。

纯实体、值对象和共享错误在 `internal/domain`，仓储及基础设施契约在 `internal/ports`。应用包定义自己消费的能力接口，由 Wire 绑定实际对象。可选具体指针转成接口时规范化 nil；同一缓存、全局运行快照、锁和后台 worker 保持单一 owner。

各应用子包拥有自己的用例和 ProviderSet。`application/service` 保留跨域装配、兼容别名与构造器，根目录最多 64 个生产文件。传输层和基础设施层的生产代码直接导入所属子包、`domain` 或 `ports`。应用包通过接口使用运维租约、指标和近期日志，Redis 客户端在基础设施层装配。`backend/scripts/check-service-arch.sh` 包含带构建标签的应用代码。

迁移不更改数据库 schema、API JSON、SSE 或 WS 格式。连接/租约、单次尝试、请求和逐轮用量各自保留原生命周期；扣费仍经过原可靠队列与幂等落库。边界与验证见 [拆包审查记录](reviews/application-service-modularization/README.md)。

## 启动链路

1. `backend/cmd/server/main.go` 先分离 CLI、迁移和能力检查。Unix 单实例显式启用进程蓝绿切换时由 `internal/platform/graceful` 持有监听套接字并启动工作进程。工作进程或普通单进程再判断首次安装和正常服务模式。
2. `config.LoadForBootstrap` 读取运行配置，初始化日志。
3. `initializeApplication` 使用 Wire provider set 构造 repository、service、handler 和 HTTP server。
4. `backend/internal/transport/http/server/router.go` 安装全局中间件、嵌入式前端和各路由域。
5. Wire 将后台停调和最终清理分开。退出时先让就绪探测失败并停止后台调度，排空 HTTP 和网关 WebSocket，再完成结算和基础设施清理。启用蓝绿切换时，新进程就绪后才排空旧进程。两代共享 Redis 并发槽位，详见[部署说明](../deploy/README.md#进程蓝绿切换)。

查启动失败时按 `main.go -> wire.go/wire_gen.go -> provider set -> 具体构造器` 追踪。

## HTTP 边界

浏览器管理面和 API Key 网关是两类不同入口：

| 流量 | 典型路径 | 鉴权 | 路由事实源 |
| --- | --- | --- | --- |
| 公共/登录/用户/管理 API | `/api/v1/...` | 公共、JWT、Admin、step-up 等 | `routes/auth.go`, `user.go`, `admin.go`, `payment.go` |
| 模型网关 | `/v1/...`, `/responses`, `/v1beta/...`, 专用平台前缀 | API Key + 分组/订阅约束 | `routes/gateway.go` |
| 健康、就绪与首次设置 | `/health`, `/ready`, `/setup/...` | 依端点而定 | `routes/common.go` 与 bootstrap setup |

路由文件只组合路径、中间件和 handler。handler 负责协议边界；业务选择、调度、上游访问编排和计费进入 application service。

## 数据与状态边界

| 数据 | 事实源 | 说明 |
| --- | --- | --- |
| 用户、账号、分组、订阅、订单、用量 | PostgreSQL | Ent schema 在 `backend/ent/schema/`，版本迁移在 `backend/migrations/` |
| 余额、订阅和 API Key 鉴权投影 | PostgreSQL + Redis 缓存 | 数据库是持久事实，缓存更新必须防止旧快照覆盖新写入 |
| 并发槽位、限流、粘性会话、调度快照 | Redis/进程内短期状态 | 必须有过期、释放、容量上限和故障降级策略 |
| 用量结算队列 | PostgreSQL 持久作业 + 幂等落库 | 关键计费任务不能静默丢弃；Redis 仅保存额度投影，数据库提交后再更新缓存 |
| 前端运行设置 | 后端注入 + 管理 API | 浏览器状态不是权限或计费事实源 |
| OAuth 模型能力快照 | PostgreSQL `accounts.extra` + 调度快照 | OAuth 无显式 `model_mapping` 时由后台定时读取各平台上游模型列表（OpenAI 使用 Codex manifest）；同步失败保留上一次成功快照，显式映射/透传优先 |
| OAuth2 provider 客户端与授权 | PostgreSQL `settings` + Redis | 管理员配置和客户端 secret 摘要持久化在独立 setting key；一次性 authorization code 与 access token 摘要保存在 Redis，token 每次使用都重查全局/客户端/scope/用户状态 |
| 逻辑节点、候选/锁定版本与滚动发布 | PostgreSQL + 节点本地 identity file | PostgreSQL 保存节点别名、候选版本、锁定版本与发布任务；每个节点本地持久卷保存稳定 `node_id`，进程级 `runner_id` 只作为历史 |
| 账号 IPv6 出口池与绑定 | PostgreSQL + 进程内健康状态 | PostgreSQL 保存稳定地址和版本；已选账号携带绑定进入请求，出口健康由各进程本地预检 |

数据库变更必须同时考虑 Ent schema、迁移、repository、DTO/API 兼容和测试 fixture。只改 schema 或只写迁移都不完整。

OpenAI OAuth 额度由 `OpenAIUsageSyncService` 后台维护：实际模型调用激活 active 账号，近 10 分钟持续同步，空闲后释放；浏览器只观察共享或已持久化结果。全局可续租 owner 限制跨实例重复连接，初始化并发上限为 1000，退出前清理所有 WS。见 [额度同步](OPENAI_USAGE.md)。

## 前端结构

前端入口是 `frontend/src/main.ts`。它依次初始化主题、Pinia、后端注入设置、i18n 和 Router，再挂载应用。

| 路径 | 职责 |
| --- | --- |
| `frontend/src/core/routes/` | 路由定义、守卫、标题和 setup 重定向；`index.ts` 是路由事实源 |
| `frontend/src/core/networks/` | Axios client、内存 token、session 刷新、URL 和凭据传输能力 |
| `frontend/src/core/stores/` | 全应用共享的运行状态；当前包括 app 与 onboarding owner |
| `frontend/src/core/i18n/` | i18n 初始化、locale 懒加载和全部用户可见文案 |
| `frontend/src/core/themes/` | 全局样式入口和公告、引导等专题样式 |
| `frontend/src/core/services/`, `constants/`, `utils/` | 应用级服务、常量和无页面归属的基础工具 |
| `frontend/src/common/` | 跨功能复用的页面、widget、composable 和 UI 类型 |
| `frontend/src/features/<domain>/data/datasources/` | 领域请求协议、响应类型和 API 调用 |
| `frontend/src/features/<domain>/presentation/` | 领域 page、widget、composable 和 Pinia store |
| `frontend/src/types/` | 多个 feature 仍共享的协议类型与全局类型声明 |

前端的主调用方向是：

```text
main / core routes
  -> feature presentation
  -> feature data datasource
  -> core networks
  -> backend

feature presentation -> common + core services/stores/utils
```

页面、领域组件、交互、Store 和 API 默认跟随 `features/<domain>` 的 owner。跨业务的展示与交互能力进入 `common`；应用级组合与运行能力进入 `core`。Router 作为组合入口可以懒加载 feature page，`main.ts` 只连接 Pinia、公开设置、i18n、Router 和主题。

复杂页面按 `page -> widget -> composable/resolver` 分工。页面负责路由级加载、保存和生命周期。普通拆分保留静态导入。账号弹窗、设置页非默认标签和支付服务商弹窗按首次使用分包，访问过的设置标签保留挂载和草稿。管理词典分为共享、账号、设置和运维四部分，路由守卫在渲染前加载所需文案。

前端非测试运行时 TypeScript/Vue 模块执行 1500 有效行硬门禁。超限代码必须在所属 feature 内按职责拆分，不能通过格式压缩、跨层搬运或扩大兼容 barrel 绕过。

跨 feature 组件和状态通过所属功能的公开入口复用。`frontend/eslint/architecture-boundaries.cjs` 直接拒绝旧的顶层 API、Store 汇总导入和跨 feature 的私有 `presentation` 引用。

## 关键不变量

- 鉴权、余额、订阅和并发准入必须在后端执行；前端只做体验层提示。
- 等待并发槽位后要重新检查计费资格，避免排队期间状态变化造成越权请求。
- 所有已获取的用户/账号/图片并发槽位必须在成功、错误和客户端取消路径释放。
- 流式响应一旦写出状态或事件，错误必须使用对应协议格式，不能退回普通 JSON 状态码。
- 调度失败处理必须维护失败账号集合和最大切换次数，避免在坏账号上无限重试。
- 账号上游访问必须保留 `proxy_id` 优先级并携带完整出口路由；显式 IPv6 缺少绑定、AAAA 或路由时失败关闭，稳态请求不得为出口新增数据库查询。
- IPv6 运行开关由管理员持久设置控制（旧 `ipv6_egress_ui_enabled` 键兼容保留），不以 Compose 开关作为运行时事实；HE 隧道只允许专用 sidecar 在共享容器网络命名空间持有 `NET_ADMIN/NET_RAW`，主应用不得获得网络管理 capability，sidecar 不得挂载 Docker socket 或进入 host network/PID。
- 用量记录以 request ID/指纹保证幂等，结算成功后再更新相关缓存投影。
- 生产前端必须通过统一构建路径嵌入，不能手改 `webassets/dist/`。

## 扩展决策

新增功能前按以下顺序判断：

1. 只是新协议入口：在 routes/handler 增加适配，复用已有 application 用例。
2. 是现有业务的新用例：在对应 application service 前缀下按职责拆文件。
3. 有独立状态、策略和外部接口：建立 `internal/modules/<domain>`，通过小端口接入。
4. 是多个领域都需要的无状态协议工具：放入 `internal/shared/<topic>`。
5. 是存储或外部调用实现：在 infrastructure 实现 application 端口。

更具体的文件定位见 [代码地图](CODE_MAP.md)，运行顺序见 [关键请求链路](REQUEST_LIFECYCLES.md)。账号 IPv6 源地址和 Linux 网络命名空间边界见 [账号级 IPv6 出口](IPV6_EGRESS.md)。

站间迁移由主程序的 `migrate` 子命令、管理员页面和站点协议组成。页面后台执行任务，PostgreSQL 按发起人保存进度与加密报告，PostgreSQL 保存密文断点。完整恢复通过独立数据库交付，运行中两站的合并遵循业务关系映射。参见[双站迁移](SITE_MIGRATION.md)。
