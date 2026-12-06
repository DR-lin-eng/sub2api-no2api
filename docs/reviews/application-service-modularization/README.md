# application/service 渐进拆包记录

基线为本次工作区的 `216e0f84f`，实际有 948 个根目录生产 Go 文件；用户提供指南中的 939 为较早基线。本次已完成全部批次、网关核心及后续账号、管理、媒体、集群等剩余用例迁移。本文保存本地验证时的结果与边界；提交、合并及远端 CI 状态以对应 Git/PR 记录为准。本地验证镜像没有用于生产部署。

## 归属与完成范围

| 范围 | 实际 owner |
| --- | --- |
| 共享实体、错误、用量与纯规则 | `internal/domain` |
| 仓储、HTTP/TLS、缓存、集群与锁端口 | `internal/ports`、`shared/leaderlock` |
| 备份、监控、批量生图、审核 | `application/backup`、`channelmonitor`、`batchimage`、`content` |
| 支付 | `modules/payment/usecase`，原支付领域规则仍在 payment 模块 |
| 运维、计费、认证 | `application/ops`、`billing`、`identity` |
| 上游适配与凭据 | `application/upstream/{grok,antigravity,gemini,openai,claude,refresh}` |
| WS 传输 | `application/openaiws`，旧 v2 子包位于 `openaiws/v2` |
| 快照、默认选择器、并发、限流 | `application/scheduler` |
| 核心 HTTP/SSE/WS 编排 | `application/gateway` |
| 账号生命周期、测试、用量、质量与巡检 | `application/accounts` |
| 管理端、分组与代理 | `application/admin`、`groups`、`proxy` |
| 集群、发布、本机更新与版本同步 | `application/cluster`、`update`、`clientidentity` |
| 媒体工作区、异步图片任务与对象存储 | `application/media` |
| 公告、审计、用户属性、仪表盘与被动健康 | `application/announcement`、`auditlog`、`userattrs`、`dashboard`、`modelhealth` |
| 客服维护、数据管理与入口设置 | `application/supportchat`、`datamanagement`、`edgeconfig` |
| CRS 导入、国内平台与 Ollama 探测 | `application/crssync`、`upstream/cnprovider`、`upstream/ollama` |
| 活动奖励与兑换膨胀接入 | `modules/activitycenter/usecase` |
| 必要的依赖闭包 | `settings`、`notification`、`subscription`、`affiliate`、`redeem`、`idempotency`、`errorpolicy`、`accounttransport`、`clientidentity`、`routing`、`sessions`、`background`、`tokenrefresh`、`catalog`、`protocol` |

有运行服务的 owner 提供 ProviderSet，组合根绑定消费方接口；纯协议和数据支持包直接依赖其低层契约。旧 transport/repository 调用通过同名别名和构造器转发继续编译。新子包不导入 `application/service`，domain/ports 不依赖应用实现，公共测试夹具不依赖业务实现。

## 兼容性与状态

迁移保留相同缓存、设置快照、全局计数器、后台任务和锁。WebSocket 连接/租约由 openaiws 拥有；请求身份、重试、准入、续链和逐轮可靠结算仍在 gateway 同一流程内。默认调度器、槽位释放、失败排除与粘性会话没有另建替代实现。

接口构造边界规范化 typed nil。原指针接收者允许 nil 的方法继续通过同一实现分派，避免 nil 接口调用改变默认行为；相关适配集中在 gateway 的依赖边界。跨包状态不通过公开字段或测试专用生产接口暴露，原始私有状态测试迁到 owner；跨域测试使用正式构造器。

AccountTest 的 App 图片流程通过消费接口、明确依赖和原事件回调复用同一网关操作，MediaStudio 通过业务能力接口查询原网关与 API Key 服务。核心清理状态在网关单测验证，组合根测试验证清理调用和其他 owner 的失效。

未新增 SQL/schema、配置开关或产品功能，不改变 API JSON、SSE、WebSocket 与计费规则。并行测试对 Gin 全局 TestMode 的写入收口到 TestMain；独立并发请求的测试使用各自的可变 Account 快照。没有把模型映射缓存改成共享并发容器。

## 水位线与剩余边界

根目录生产文件从 948 降为 66（约减少 93%），其中 65 个为兼容文件、1 个为组合装配文件 `wire.go`。生产业务实现和运行状态已由实际 owner 持有，达到指南的“总文件小于 150”目标。少量兼容构造器和上游工厂注册保留在别名文件中，以维持原参数与装配调用方式。

架构门禁限制总数 66，旧实现文件名许可仅保留 `wire.go`；禁止新增根目录实现及已迁 owner 反向导入门面，同时检查 domain、ports 和 testutil 的依赖方向。新增支付与活动 usecase 也受门禁约束。CI 与 backend Makefile 已接入；既有基础设施装配、Ops 和 HTTP/2 例外只跟随原职责迁移。

外部 transport/repository 和既有模块仍可通过兼容门面调用。移除这些别名属于后续独立机械迁移，不影响本次业务实现拆包的完成；不能直接删除别名破坏现有调用。

1200 行为检查阈值。原超长文件例外按 owner 重映射，删除已失效条目。基线已有、此次未修改的 `api_key_repo.go` 为 1234 行，补登记其原有超限；Ollama 并发测试按职责独立，兼容别名按领域归组。

## 验证与机械证据

全部 Go 构建与测试在 Docker 的 Go 1.26.11 环境执行；前端验证也在独立容器内执行。这里的结果属于本地验证，尚未推送至远端 CI。

| 验证 | 结果 |
| --- | --- |
| 后端完整 default、unit | 通过；unit 包含当前组合根 642 项与 handler 830 项分片测试、官方 MCP Go SDK 互操作测试 |
| `unit,benchmark,schedulerfixture` 应用包编译 | 通过，保留各 build tag 需要的测试夹具 |
| 各迁移批次 race、最终网关与模型目录 race | 通过；最终网关 race 200.961s，计费/调度及其他 owner 的批次记录见机器台账 |
| PostgreSQL 18.7、Redis 8.12.0 集成 | 通过；最终使用全新专用测试库 sub2api_test，repository 16.382s，含 Redis Testcontainers 路由测试 |
| golangci-lint v2.9.0 完整检查 | 通过，`0 issues` |
| Wire 生成、检查、`go build ./cmd/...` | 通过；生成前、两次生成后摘要一致 |
| 架构门禁及其 race 测试、源码布局检查 | 通过，根目录水位线 66/66，无禁止方向的依赖 |
| SSE、WS 分类/信封、请求改写、计价 benchmark 冒烟 | 通过；只确认基准可运行，不宣称性能提升 |
| 前端 lint、typecheck、生产构建 | 通过 |
| 前端完整 Vitest | 485 个文件、2933 项测试通过 |
| 实际 Dockerfile 源码镜像 | linux/arm64 构建及版本检查通过，包含生产前端和 embed 资源 |
| 最终镜像隔离启动/退出 | 新库迁移、完整 Wire 启动、`/ready`、`/health`、公开设置和静态前端通过；优雅退出码 0 |
| 文档链接、仓库卫生、`git diff --check` | 通过 |

另已完成最终镜像的[生产流量模拟](TRAFFIC_SIMULATION.md)：18,206 次正常 HTTP 生成、48 个 WebSocket turn、瞬态错误/取消/幂等/重启/在途停止，并对 18,294 笔计费用量完成精确对账。真实供应商和生产流量未参与。

最终镜像为本地 `sub2api-service-refactor:verification`，身份与构建参数记录于 [VALIDATION.json](VALIDATION.json)。启动验证使用专用 Docker 网络、数据库和 Redis DB 15，没有发布宿主机端口。

一次集成复跑复用了前轮测试库，导致列表断言读到旧夹具；改用全新测试库后通过，没有放宽断言。另一次本地 TLS 测试遇到宿主机代理 DNS 返回保留网段，仅在测试容器内固定经过公开 DNS 核验的目标地址；生产 SSRF 校验保持原样。

默认构建不使用、但 unit/benchmark 使用的夹具已移入相应 build tag 的测试文件。最终 94 条 unused 诊断均来自这种情况，对应 25 个辅助声明与父类型，迁入 4 个测试文件，未删除这些夹具或关闭检查。重复包导入以 AST 合并，只改包选择器，不改 URL、协议或其他字符串。

前端完整 lint/typecheck/build 和 485 文件、2933 项 Vitest 属于此前同一轮迁移；其运行、构建和测试输入摘要与当前一致，后续仅更新 README 链接。最终实际 Dockerfile 也已重新构建生产前端。

[TEST_INVENTORY.json](TEST_INVENTORY.json) 对照 8484 个原测试、benchmark、fuzz 和 example 声明：8483 个保留同名，原先混合网关与设置私有缓存断言的 1 个测试按 owner 拆为 2 个，原断言保留，无未解释的缺失。名称清单不证明测试体相同或实际执行范围，执行证据以完整测试矩阵为准。

[FILE_OWNERS.json](FILE_OWNERS.json) 记录基线 2073 个 Go 文件的同名目标位置及 54 个应用及支付/活动 usecase 包（含 service 过渡层和 WS v2）的文件数；分拆或改名文件需要结合源码审查，清单不等同于逐声明迁移证明。[NORMALIZED_BODIES.json](NORMALIZED_BODIES.json) 对 10353 个原生产函数体做机械规范化，其中 9996 个匹配、357 个属于改写或抽取后的待人工对照集合。规范化忽略内部包限定、记录的符号改名及 nil 适配，且不比较签名；摘要匹配不证明完整语义等价，接口、初始化、状态归属仍以源码与测试为据。

原始命令、日志、快照和临时迁移脚本位于本机 `/private/tmp/sub2api-service-refactor/`，未加入 Git；机器验收记录保存日志摘要。这里仅保存维护所需决策、文件归属和规范化对照。

本次未连接生产数据库或实际模型推理上游；启动与接口验证不能证明真实模型推理成功。没有 schema、配置或持久化格式变更，工作区可整体丢弃或提交后按完整变更回退；部署和真实流量验收需另行执行。
