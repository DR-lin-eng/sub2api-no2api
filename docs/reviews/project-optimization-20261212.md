# Sub2API v0.1.256 问题评估与优化计划

2026-12-12 复核，基线为本地 `main` 和 `origin/main` 指向的 `c28c51dbd`。范围包括管理端费率、网关计费、模型目录、上游连接池和账号列表。本文记录现状、实施结果和验证边界。实现已在当前工作区完成，尚未部署到生产。

## 验收结论

八个批次的改动和隔离验证已完成。基线中的三项计费错误、两条计数路径的超限问题和两项前端失败都已加入回归。下面的测试数据来自 Docker，未向真实账号扣款，未部署到生产。

| 批次 | 实现 | 验证结果 |
| --- | --- | --- |
| 1 | 分组 DELETE 和空列表 PUT 共用倍率同步事务 | PostgreSQL 连续清空两次，保留 RPM 的 0、42 和其他分组，移除双空记录 |
| 2 | 用户资料、允许分组与倍率差异共用 Ent 事务 | 清除后插入失败可回滚，重试后保留并发更新的其他字段。提交错误不发成功通知，弹窗保留草稿 |
| 3 | 鉴权时保存已知倍率，按请求和 WS 轮次取快照。无覆盖时按调用者自己的默认值计费 | 两套网关 × 余额或订阅 × 流式或非流式共 8 组实库对账。每组倍率依次为 1、2、1，3 次独立请求各重试一次，均只有 3 条幂等记录 |
| 4 | 清单组件校验完整顺序、去重和保留旧选项，独立清单测试校验具体 ID。两组加入 CI 关键集合 | Docker 中 ESLint、类型检查和 329 项关键测试通过。Vitest 全量 487 个文件、2,943 项通过 |
| 5 | 两条计数接口遵守现有读取配置。对原 28 处直接读取和 10 处直接解码分类设限 | 上限前后各 1 字节、缺少长度、解压后超限、取消和中断回归通过。计数超限保持各自 502 格式，旧价卡与本地哈希保持可用 |
| 6 | 组合目录按请求只读一次账号，账号用量页内共享缓存和进行中的请求 | 组合组首次读取从 16 次降至 1 次，空组相同。25 行用量重挂载后的累计调用从 50 降至 25 |
| 7 | 普通与 TLS 端共用按键分段构建锁、账号和虚拟客户端索引、按使用时间排序的最小堆。写锁外构建与关闭空闲连接 | 同键并发、全忙拒绝、过期、LRU、IPv6 切换、传统代理共存、HTTP/2、取消和早关回归通过 |
| 8 | 计费提交等待仓储确认。分离首帧处理、透传准备和粘性选择。限制缓存容量、保留实际探测任务计数并复用扫描缓冲 | 恢复演练、探测上限、日志字段和两种 JSON 构建回归通过。生产文件直接导入兼容门面的上限从实测 179 / 239 收紧为基础设施 172、传输层 237 |

### 读取和缓存限制

计数接口使用 `gateway.upstream_response_read_max_bytes`，程序内置 128 MiB，部署示例显式覆盖为 8 MiB。小型登录、额度及批量任务元数据响应采用 1 MiB，账号探测错误正文和 Claude 额度错误正文为 64 KiB，GitHub 发布元数据为 4 MiB，价格文件为 32 MiB，价格哈希为 4 KiB。内部生成的 SIWC 探测请求预处理限 8 MiB。超限或中断时不使用部分 JSON 更新数据。前端用量缓存有效期 5 分钟，已完成和进行中的请求索引上限各 512 项。

### 计费和恢复边界

[迁移 388](../../backend/migrations/388_rate_auth_invalidation.sql) 在倍率事务中写入持久失效事件，覆盖主分组、次分组和图片、视频独立倍率。相同事务只追加一次倍率缓存的全局失效标记。管理端提交后再通知 Redis。旧查询无法用原版本回填新的倍率查询，鉴权查询也按版本隔离。TTL 保留为漏通知时的兜底。

在两个独立服务对象、共用 PostgreSQL 18 与 Redis 的一次测试中，即时通知后约 1.3 ms 可见，跳过即时通知后约 536 ms 经后台事件恢复。跨节点存在传播窗口。这两个数包含轮询和测试调度时间，不能作为线上时限。旧快照、查价失败等没有已知倍率的路径仍使用兼容解析器。

[计费任务池](../../backend/internal/application/billing/usage_record_worker_pool.go) 让网关调用方等到仓储确认入队、直接结算或幂等命中。失败、异常和未走该仓储的路径在任务退出时结束等待。日志和后续缓存更新可继续异步完成。此改动可能增加请求结束和下一轮 WS 的等待时间。**进程在提交前被强杀时，已输出的流式内容仍可能没有对应持久账务。** 演练通过替换仓储实例、撤销未确认的请求、断开 Redis 及恢复投影模拟中断，没有强杀生产进程。提交前数据库有 0 条任务，测试保留原指令并按原 ID 重试。模拟提交后未收到确认时先核对指纹，恢复后余额 100 → 98.75，剩余任务 0、幂等记录 1。没有原始指令的历史缺口不能凭零金额日志自动补扣。

[压力测试](../../backend/internal/infrastructure/repository/usage_billing_cluster_performance_integration_test.go) 使用 3,000 个模拟用户、64 个生产者协程、每个逻辑节点 4 个消费者。各场景独立投递 50,000 笔，核对用户余额、账号额度与待结算投影。三轮共 150,000 笔对账通过。

| 逻辑节点 | 入队速率（笔/秒） | 入队 P95 | 生产结束后排空 | 总耗时 |
| --- | ---: | ---: | ---: | ---: |
| 1 | 5,970 | 42.82 ms | 18.38 s | 26.75 s |
| 2 | 8,923 | 10.12 ms | 51.62 s | 57.23 s |
| 4 | 6,219 | 17.25 ms | 24.88 s | 32.92 s |

双节点出现最长积压，四节点消费份额约为 40%、41%、10%、9%。这些结果来自同一台机器上的逻辑节点，不能据此推断水平扩展收益。

### 性能对照

Docker Linux arm64、Go 1.26.12、4 CPU，固定 5,000 项，命中和轮换路径各运行 5 次、每次 250 ms。下表为基线和最终实现的中位数。包含归一化、查找、在途计数及释放，未建立真实上游连接。并发延时每 17 次采一次样，锁等待由 Go 运行时的进程级互斥等待指标估算。

| 场景 | 基线 ns/op | 当前 ns/op | 基线 → 当前 B/op | 采样 P99 基线 → 当前 |
| --- | ---: | ---: | ---: | ---: |
| 普通命中 | 375.6 | 346.1 | 136 → 120 | — |
| 普通满池轮换 | 120,482 | 1,301 | 1,008 → 1,279 | — |
| TLS 命中 | 879.2 | 833.2 | 992 → 952 | — |
| TLS 满池轮换 | 123,443 | 2,036 | 2,216 → 2,464 | — |
| 并发全命中 | 155.6 | 140.3 | 139 → 123 | 1.54 → 1.50 µs |
| 并发 99% 命中 | 1,574 | 379.9 | 147 → 134 | 144.71 → 31.58 µs |
| 并发连续轮换 | 125,349 | 1,623 | 1,012 → 1,283 | 2,130.58 → 3.71 µs |

普通轮换耗时降约 98.9%，索引和堆使新建时单次多分配约 271 字节。混合负载互斥等待从每次 1,745 ns 降至 31 ns。满池大量活跃请求仍可能触发扫描以确定是否存在空闲项。线上首个有效输出延迟未测量。

- 默认和标准库构建的 Chat 转 Responses 中位耗时分别为 436 和 1,352 µs，Responses 流转 Chat 为 331 和 888 µs。保留非零目标和失败路径的标准库回退。没有替换 WebSocket 库或日志库。
- 批量图片与 BPS 只复用 64 KiB 初始缓冲，归还前清零，16 MiB 行上限保持。短行夹具三次中位耗时从 10.82 降至 1.65 µs，分配从 65,568 降至 176 B/op，分配次数从 2 增至 3。
- 每个倍率解析器和模型目录分别限制为 4,096 项，用量日志近期去重限制为 8,192 项。容量按条目计，超过容量后仍可回源，数据库幂等逻辑保留。模拟探测目标替换时峰值为 32 个目标、128 次并行尝试，取消测试使用阻塞替身，没有访问真实上游或测量线上 429。
- Chromium 用真实用量单元格、页面缓存和模拟查询验证滚动。1280 像素桌面和 390 像素移动端首屏分别请求 25 次和 6 次。滚完整页、重挂载、更新一行、手动刷新、切换用户后的累计次数在两端均为 25、25、26、51、76。未测整站渲染帧率。

### 检查与发布

后端结构检查、完整单测、7 个包的重点竞态检查通过。仓储集成包在全新临时库中通过 1,867 项测试及子测试，跳过 10 项。多节点压力场景另行显式运行。前端使用 Node 24、pnpm 冻结锁文件和 4 GiB 堆。后端服务编译和前端生产构建通过。Vite 提示部分分块超过 500 kB，账号页和设置页经最小化后分别为 955.79 kB 和 592.33 kB，gzip 后分别为 220.24 kB 和 123.35 kB。文档、仓库卫生和差异空白检查通过。

上线时随版本应用迁移 388，核对失效事件积压、双节点倍率、请求结束耗时、数据库锁等待和首个有效输出。混跑期间旧节点的独立倍率缓存可能等至过期。遇到重复扣款、跨组改动、费率不符、已输出后换号或槽位未释放时暂停发布。回退应用不会还原历史账务或被旧版本删除的 RPM 配置。

## 原始评估与验收目标

以下保留基线复现数据和最初建议，描述的是 `c28c51dbd` 的行为。当前实现与实测结果见上文。

**基线优先级**　 本次复现了保存失败仍返回成功、调价后按旧值生成结算指令、清空倍率连带删除每分钟请求数（RPM）设置三种行为。它们分别发生在写入、读取和清除环节，需要独立验证。性能方面，先合并组合分组的重复查询，再缩短连接池写锁持有时间。

**仅适用于未升级的旧版本**　需要清空整组专属倍率且保留 RPM 时，使用当前管理网页的分组倍率弹窗，清空后保存。自动化调用可使用同一路径的 `PUT` 并发送 `{"entries":[]}`。暂避 `DELETE /api/v1/admin/groups/:id/rate-multipliers`。清空前保留现有配置，已经删除的 RPM 值需要从可信历史记录核对恢复。

| 顺序 | 优先级 | 负责模块与工作 | 验收条件 |
| --- | --- | --- | --- |
| 1 | P0 | 管理端和仓储统一清空倍率的语义 | 清空后所有 RPM 值原样保留，重复操作结果相同 |
| 2 | P0 | 管理端保证用户资料与倍率一起保存 | 任一写入失败，整次保存回滚，前端保留草稿并提示失败 |
| 3 | P0 | 计费与两套网关统一倍率解析和失效 | 同一请求按固定快照计费，新请求不复用旧默认值，跨实例变更可追踪 |
| 4 | P1，可并行 | 前端修正模型选择器测试并纳入 CI | 当前 2 项失败清零，保留顺序、去重和旧选项检查 |
| 5 | P1 | 网关与外部客户端分类型限制响应大小 | 超限明确报错，协议兼容，旧价卡可继续使用 |
| 6 | P1 | 网关合并模型目录加载，前端合并重复用量查询 | 每个组合分组每请求至多读一次账号，未变更的 25 行重挂载不再新增 25 次查询 |
| 7 | P1 | 基础设施补测真实缓存路径，分步优化淘汰 | 5,000 项满容量未命中耗时下降，命中、隔离、并发释放通过回归 |
| 8 | P2 | 演练计费恢复，按证据拆分协议代码、治理缓存与依赖 | 故障演练可对账，后续改动有基准和兼容测试 |

## 一、倍率的三个问题

### 1. 清空倍率可能连带删除 RPM

[管理 API](../../backend/internal/transport/http/handler/admin/group_handler.go#L833) 将清空操作交给 [ClearGroupRateMultipliers](../../backend/internal/application/admin/admin_group.go#L1131)，后者调用 [DeleteByGroupID](../../backend/internal/infrastructure/repository/user_group_rate_repo.go#L452) 删除整组记录。[迁移 127](../../backend/migrations/127_add_user_group_rpm_override.sql) 已让倍率与 RPM 两列独立可空。当前[网页保存](../../frontend/src/features/admin-groups/presentation/widgets/GroupRateMultipliersDialog.vue#L468)走批量更新，行为与 DELETE 有差异。

在隔离 PostgreSQL 18 中应用 047、127 的表定义，用真实 Gin handler、服务和仓储对三组相同临时数据做对照。每组各有一条仅设倍率、一条仅设 RPM、一条同时设置两者的记录。

| 操作 | 剩余记录 | 非空倍率数 | 剩余 RPM 值 |
| --- | ---: | ---: | --- |
| 未操作的对照组 | 3 | 2 | 0、42 |
| DELETE，返回 HTTP 200 | 0 | 0 | 无 |
| PUT 空列表，返回 HTTP 200 | 2 | 0 | 0、42 |

**改法**　复用已有事务 [SyncGroupRateMultipliers](../../backend/internal/infrastructure/repository/user_group_rate_repo.go#L291) 的空列表分支，只移除两列均为空的记录。整行删除留给删除分组的业务。修改[现有单测](../../backend/internal/application/admin/admin_service_group_rate_test.go#L138)对底层删除方法的断言，增加 PostgreSQL 最终状态断言，覆盖 RPM 为 0、正数、空值和其他分组。

### 2. 用户资料已保存，专属倍率写入失败仍返回成功

[UpdateUser](../../backend/internal/application/admin/admin_user.go#L375) 先更新用户，再调用 [SyncUserGroupRates](../../backend/internal/infrastructure/repository/user_group_rate_repo.go#L221)。后一调用出错只记日志。混合清除与新增倍率还会执行多条独立 SQL。模拟倍率仓储返回错误时，用户资料的更新已执行，服务仍返回用户对象和空错误。[用户分组弹窗](../../frontend/src/features/admin-users/presentation/widgets/UserAllowedGroupsDialog.vue#L355) 会按成功处理并关闭。

**改法**　通过应用层端口让仓储在同一事务内写入本次用户变更和倍率差异。保持原有按字段更新、未传不改、空映射清空、单个空值移除的语义。提交成功后再失效缓存和发送成功提示。补测清除后写入失败、提交失败、并发修改其他用户字段及失败后重试，确认旧资料和旧倍率一起保留。

### 3. 缓存把上一次的分组默认倍率带入下一笔结算

[倍率解析器](../../backend/internal/application/billing/user_group_rate_resolver.go#L45) 按用户和分组缓存最终数值，默认有效期 [30 秒](../../backend/internal/platform/config/defaults_gateway.go#L208)。仓储返回“无专属倍率”时，调用者传入的默认值也进入缓存。[普通网关](../../backend/internal/application/gateway/gateway_usage_billing.go#L547)和 [OpenAI 网关](../../backend/internal/application/gateway/openai_gateway_usage.go#L176) 在结算时都调用这一逻辑，各自持有本地缓存。[分组更新](../../backend/internal/application/admin/admin_group.go#L955)会清理鉴权缓存，本次未找到对应的倍率缓存失效调用。

在 OpenAI `RecordUsage` 测试中，模拟无专属倍率、同组、不同请求，固定 2,000 个输入和 500 个输出 token。下表为送入模拟仓储的结算指令，流式和非流式标记分别运行，结果一致。

| 请求 | 传入的分组默认倍率 | 用量记录倍率 | 指令中的 BalanceCost |
| --- | ---: | ---: | ---: |
| 用户 A 首笔 | 1 | 1 | 0.0125 |
| 用户 A 再次请求，缓存未到期 | 2 | 1 | 0.0125 |
| 用户 B 首笔，作为对照 | 2 | 2 | 0.0250 |

**先修默认倍率**　缓存和 `singleflight` 只共享专属倍率查询结果，区分“有覆盖”和“无覆盖”。无覆盖时由每个调用者使用自己的分组快照。数据库异常按现有降级策略处理，避免将异常缓存成“无覆盖”。分别测试 1→2、2→1 以及并发请求携带不同默认值的情形。

**再修专属倍率变更**　用户、分组两个写入口在提交后通知两个网关失效，多实例复用可靠变更事件，增加版本检查以防失效前启动的旧查询回填。建议以变更提交为新旧请求分界，在途请求和重试沿用原定价快照。记录跨节点传播延时和漏通知后的恢复时间，保留 TTL 兜底。不要为每次计费额外查询数据库。上线前用双实例分别核对余额、订阅、图片独立倍率和分时倍率，按请求 ID 对照结算指令与实际账务。

## 二、先减少重复工作，再优化单次开销

### 4. 组合模型目录对同一批账号重复查询

[组合模型列表](../../backend/internal/transport/http/handler/gateway_handler_models.go#L173) 先查询一次可调度平台，再逐一处理 15 个平台。[GetAvailableModels](../../backend/internal/application/gateway/gateway_model_catalog.go#L42) 在平台缓存未命中时重新取整组账号再过滤。当前空组直接返回，下一次仍会逐平台读取。

用仓库 [Models handler 测试](../../backend/internal/transport/http/handler/gateway_models_test.go#L448) 的构造方式，为 `ListSchedulableByGroupID` 增加计数。对同一组合组连续请求两次 `/v1/models`，并比对两次 JSON。

| 账号数据 | 首次请求 | 紧接着的第二次请求 |
| --- | ---: | ---: |
| OpenAI 和 Grok 各一个账号 | 16 次 | 1 次 |
| 空组 | 16 次 | 16 次 |

这些数字统计仓储方法调用，实际 SQL 次数和耗时需单独采集。建议在 gateway 提供一次读取、按平台归类的请求内快照，复用现有映射与筛选逻辑。缓存仅存派生目录，查询异常单独处理。验收要求空组和非空组每次每组最多读取一次账号，保持多组顺序、去重、白名单、OAuth 快照和 OpenAI 的空列表与缺省目录区别。

### 5. 账号用量单元格重挂载会重复取数

[表格](../../frontend/src/features/admin-accounts/presentation/widgets/AccountsTableView.vue#L119)已有虚拟化阈值，移动端也按可见性加载。[AccountUsageCell](../../frontend/src/features/admin-accounts/presentation/widgets/AccountUsageCell.vue#L578) 的 5 分钟缓存创建在单元格实例内，[enqueueUsageRequest](../../frontend/src/core/utils/usageLoadQueue.ts#L13) 直接执行传入函数。桌面模式下，用 Vitest 挂载 25 个 Antigravity OAuth 用量单元格，等请求完成后卸载，立即用同一组数据重挂载。模拟 `getUsage` 的累计调用数从 25 增至 50。该实验只统计前端调用，未测真实上游请求量或滚动帧率。

**改法**　在账号页复用有容量上限的短期缓存和进行中的同键请求。键包含账号、平台、数据版本和查询来源，手动刷新可跳过缓存。保留推送、移动端延迟加载及旧响应丢弃逻辑，切换用户和退出页面时清理。用相同夹具把两轮累计调用控制在 25 次，再测更新单行、批量刷新、切页及真实桌面和移动端滚动。

### 6. 连接池满容量未命中成本随规模增长

[普通客户端](../../backend/internal/infrastructure/repository/http_upstream.go#L981) 和 [TLS 客户端](../../backend/internal/infrastructure/repository/http_upstream.go#L746) 都有读锁命中路径。需要新建时，在同一写锁内前后两次检查空闲过期，还可能查找最老空闲项、扫描旧出口、构建 Transport 和[关闭空闲连接](../../backend/internal/infrastructure/repository/http_upstream.go#L1130)。构建 Transport 本身没有执行上游请求。[现有复用基准](../../backend/internal/infrastructure/repository/http_upstream_benchmark_test.go#L24) 在计时前已取出客户端，循环只给指针赋值，无法衡量这些操作。

临时 Go 基准采用普通直连、按账号和代理隔离、空闲过期 900 秒。计时前填满缓存，循环调用 `acquireClient`，命中组固定同一账号，未命中组每次换新账号。每次模拟释放在途计数并刷新使用时间。下表为串行执行 5 次的中位数，每次 250 ms，无真实套接字。

| 缓存容量 | 命中耗时（µs/次） | 满容量未命中并淘汰（µs/次） |
| ---: | ---: | ---: |
| 100 | 0.378 | 3.773 |
| 1,000 | 0.378 | 26.060 |
| 5,000 | 0.384 | 120.698 |

**分两步改**　先补真实查找基准，对普通和 TLS 路径共同消除重复扫描，锁内摘除、锁外关闭。再依据混合并发下的锁等待决定是否增加按账号和虚拟客户端索引、分批过期或按键合并建池。锁外构建需在发布时复核容量、路由和池配置，释放竞争失败的候选，每个获得客户端的调用者独立计数。精确 LRU 若使每次命中都需要写锁，可能抵消优化收益。

**建议验收**　用相同环境对比 100% 命中、99% 命中和连续轮换，记录分配、锁等待、并发吞吐和 P99。首轮目标为 5,000 项串行未命中中位数降低至少 30%，命中耗时回退不超过 5%。阈值用于评估候选改动。还要验证全忙拒绝、同键并发、配置变更、普通代理共存、IPv6 切换、HTTP/2、SSE 早关与取消。线上首个有效输出延迟仍需独立采样。

## 三、补齐响应边界和回归测试

### 7. 两条计数路径未执行已有响应上限

[Responses 输入计数](../../backend/internal/application/gateway/openai_gateway_count_tokens.go#L101) 和 [Anthropic 兼容计数](../../backend/internal/application/gateway/openai_gateway_count_tokens.go#L330) 直接读取响应。将 `gateway.upstream_response_read_max_bytes` 设为 32 字节，返回正常的 52 字节计数 JSON，两条路径均读完 52 字节并返回 HTTP 200。只验证了上限没有生效，未模拟内存耗尽。

1. 复用 [ReadUpstreamResponseBodyLimited](../../backend/internal/application/protocol/upstream_response_limit.go#L23)。计数接口先尊重现有配置，按正常响应分布再定更小的专用上限。超限时最多读取上限加一字节，关闭响应体，沿用各自的 502 错误格式。保留既有上游不支持计数时的本地估算逻辑。
2. 在 `backend/internal` 的非 `_test.go` 文件中，按字面匹配共有 28 处 `io.ReadAll(resp.Body)`。逐一检查账号测试、外部登录、额度、价卡和哈希下载的调用链，另查直接解码响应的路径。优先处理[钉钉客户端](../../backend/internal/transport/http/handler/auth_dingtalk_client.go#L59)忽略读取错误、[价格下载](../../backend/internal/infrastructure/repository/pricing_service.go#L58)和 [Claude 额度](../../backend/internal/infrastructure/repository/claude_usage_service.go#L109)的成功与错误分支。[SIWC 预处理](../../backend/internal/application/gateway/openai_siwc_probe.go#L20)读取的是请求体，单独评估。
3. 测试上限前后各一字节、无 Content-Length、压缩解码后超限、半途断开和取消。价卡异常不得覆盖可用版本。SSE、文件下载与小 JSON 各用自己的读取策略。跨层共用时仅将纯读取逻辑放在 shared，错误响应仍由协议层负责。

### 8. 前端全量测试暴露模型清单断言过期

[渠道默认清单](../../frontend/src/features/admin-accounts/presentation/composables/useModelWhitelist.ts#L28)已加入 `gpt-6.3-astra`。[组件测试](../../frontend/src/features/admin-accounts/__tests__/ModelWhitelistSelector.spec.ts#L97)仍期望 19 个默认项和 21 个合并项，实际为 20 和 22。全量 Vitest 的两项失败都在这里。[当前 CI](../../.github/workflows/backend-ci.yml#L124)调用的 [关键测试列表](../../Makefile#L3)未包含这组测试。

保留[清单单测](../../frontend/src/features/admin-accounts/presentation/composables/__tests__/useModelWhitelist.spec.ts#L30)对具体 ID 和顺序的独立期望。组件测试核对渲染结果、保留已有选择、去重顺序和输入不可变性，取消重复维护的固定总数。两组测试一起进入关键集合。修复后同时运行 `make test-frontend` 和前端全量 Vitest。

## 四、需要进一步测量的风险

- **结算持久化前的窗口**　[用量任务池](../../backend/internal/application/billing/usage_record_worker_pool.go#L154)有界，默认满队列施加背压，[handler](../../backend/internal/transport/http/handler/gateway_handler_support.go#L37)对拒绝提交有同步兜底。任务被进程内队列接收后，仍需执行计价和 [PostgreSQL 入队](../../backend/internal/infrastructure/repository/usage_billing_queue.go#L372)。建议在入池后、提交前后和 Redis 不可用时分别演练重启，核对请求 ID、指纹、持久任务、幂等记录和余额。对提交结果不明的请求先查持久状态，避免凭零金额日志直接补扣。若出现无法追溯的缺口，提升到 P0 处理。
- **JSON 与流式分配**　同一组[协议基准](../../backend/internal/shared/apicompat/protocol_json_benchmark_test.go#L188)中，默认构建与 `jsonx_std` 的 Chat 转 Responses 中位耗时分别为 424 和 1,581 µs，Responses 流转 Chat 为 329 和 871 µs。对照涵盖整个转换过程，不能分离 `IsZero` 的成本。[非零目标回退](../../backend/internal/shared/jsonx/backend_goccy.go#L33)保留字段合并和错误状态。只在 CPU 或分配采样证明收益后扩展。批量图片与 [BPS](../../backend/internal/shared/basispoints/stream.go#L283) 已有 16 MiB 行限制，先测 64 KiB 初始缓冲复用收益。
- **探测并发**　[目标调度](../../backend/internal/application/gateway/openai_codex_turn_state_probe.go#L237)按表内在途数限制 32 个目标，每目标至多 4 次并行尝试，目标表上限 4,096。常规单实例满载预算约 128 次尝试。补测目标替换、开关切换和多实例重叠，观测实际在途数、取消耗时与 429，再决定是否增加进程级总预算。
- **缓存和依赖**　倍率、模型目录和用量日志近期去重分别有 30、15、30 秒的默认有效期。记录峰值条目、内存、失效成本和回源量，优先为高基数缓存加容量约束。数据库幂等始终独立保留。[日志层](../../backend/internal/shared/logger/logger.go#L212)已有标准日志和 slog 到 Zap 的适配，先抽查请求字段、级别和输出一致性。Gorilla 的 4 个 handler 与 1 个共享工具只有在心跳、超时、断连和关闭码对照通过后再考虑迁移。
- **代码边界**　Go 语法树按函数首尾行统计，[WS 透传](../../backend/internal/application/gateway/openai_ws_v2_passthrough_adapter.go#L717) 984 行，[通用 Forward](../../backend/internal/application/gateway/gateway_forward.go#L99) 848 行，[组内调度](../../backend/internal/application/gateway/gateway_scheduling.go#L204) 722 行。参考[已分段的 OpenAI Forward](../../backend/internal/application/gateway/openai_gateway_forward.go#L12)，先拆纯判定，再动 I/O。逐项回归已输出后禁止换号、粘性会话、失败账号排除、槽位释放与逐轮结算。前端按[原计划](../FRONTEND_ARCHITECTURE_OPTIMIZATION_PLAN.md)拆职责，1,500 有效行门禁排除空行与注释。
- **兼容门面**　[架构检查](../../backend/scripts/servicearch/main.go#L24)已有 66 个非测试根文件上限。按语法树扫描非测试 Go 文件，当前有 1,487 个类型别名，transport 和 infrastructure 分别有 239 和 179 个直接导入门面的文件。新增导入做增量检查，按领域迁移到实际包和 ports，保留 Wire 装配。用增量编译时间验证收益。

### 复测入口

以下命令在隔离 Docker 环境运行。仓储测试与压力测试会重置队列表及 Redis 数据，仅可连接一次性测试实例。

```sh
# 仓库根目录
make check-docs check-repository-hygiene
make -C backend check-layout test-unit

# 在 backend 目录运行，配合相同 Go 版本和资源限制
cd backend
go test -tags=integration -count=1 ./internal/infrastructure/repository
SUB2API_RUN_CLUSTER_BILLING_STRESS=1 go test -tags=integration -timeout=15m -count=1 -run '^TestDurableUsageBillingQueueClusterPerformance$' ./internal/infrastructure/repository
go test -tags=unit -run '^$' -bench '^BenchmarkHTTPUpstreamAcquire$/^5000$' -benchmem -benchtime=250ms -count=5 ./internal/infrastructure/repository
go test -tags=unit -run '^$' -bench 'Benchmark(Scanner|CacheAdmission)' -benchmem -benchtime=250ms -count=3 ./internal/shared/linebuffer ./internal/shared/cachelimit
for tags in unit unit,jsonx_std
do
  GOMAXPROCS=4 go test -tags="$tags" -run '^$' \
    -bench '^BenchmarkProtocol(ChatToResponsesRequest|ResponsesStreamToChat)$' \
    -benchmem -benchtime=250ms -count=3 ./internal/shared/apicompat
done

# 前端需要先按锁文件安装依赖
cd ../frontend
pnpm install --frozen-lockfile
pnpm run lint:check
NODE_OPTIONS=--max-old-space-size=4096 pnpm run typecheck
pnpm exec vitest run --maxWorkers=3 --minWorkers=1
```
