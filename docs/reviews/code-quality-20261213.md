# v0.1.257 代码质量优化与 Docker 验证

审查附件使用 `f8ae55570`，本次改动基于 `2b64747a2`。下列结果来自本地 Docker Linux arm64、Go 1.26.12、Node 24、pnpm 11.17.0、PostgreSQL 18 与 Redis 8.4。测试数据为临时生成，未使用真实上游账号，未部署生产。

## 实施范围

| 领域 | 改动与边界 |
| --- | --- |
| 依赖审计 | 锁定官方 npm registry，保留 pnpm 退出码。拒绝空文件、错误对象、错误结构、摘要与明细矛盾及无对应项目的非零退出。删除过期的 node-forge 豁免。使用模拟 registry 测试解析和退出状态，未查询实时漏洞库。 |
| CI | 保留 `test` 和 `frontend` 汇总检查。生成 Ent、Wire 后检查差异和新增文件。站点迁移使用独立 PostgreSQL，迁移后准备随机测试密钥。限流测试使用单独的临时 Redis。增加竞态检测、全量 Vitest 两片和 Vite 构建清单检查。 |
| 离线传输 | HTTP/WS 测试在独立测试包内临时替换解析器，内存 DNS 和本地 CONNECT 不修改生产校验。进程内复用随机测试证书，允许重复验证。 |
| 管理端 | 账号页延迟加载抽屉和 11 个弹窗。设置页保留默认标签，其他 10 个标签和支付服务商弹窗按需加载。深链接等待异步节点，服务商表单挂载时初始化。账号用量查询合并同步异常并可重试。 |
| 文案和依赖 | 共享、账号、设置和运维词典分别加载。静态检查覆盖异步组件，完整中英文词典与改动前逐项一致。验证码组件单独分包，避免无关页面触发 WASM 下载。 |
| 连接池 | 只有空闲项进入最小堆。并发命中活动客户端共享读锁，末次释放检查缓存身份。全忙时提前返回，旧出口的迟到关闭不会覆盖新客户端。 |
| 可靠结算 | 原仓储已有 256 笔、3 毫秒批处理。改用同一队列聚合 64 笔或 1 毫秒，通过 `UNNEST` 和逐键索引查询写入。结果集读完后确认。同键竞争时只复核未确认项一次。消费侧合并领取标记与终态写入，按用户 ID 顺序批量更新余额，失败回滚到单笔处理。Redis 清理使用流水线并逐笔确认。 |
| 消费调度 | 保留 `FOR UPDATE SKIP LOCKED` 和按可用时间、ID 排序。根据本节点活跃批次调整领取量，主消费者按配置间隔的 80%–100% 随机轮询。保留独立清理与救援预算。没有新增按账号哈希过滤，避免热点账号阻塞某个分片。 |
| 后台探测 | 目标级 32 个任务和单目标最多 4 次尝试不变。HTTP、WS 和各出口共用进程上限，默认 64。连续两次 429 后减半并冷却 5 秒，最低 1。恢复后根据成功结果渐增。等待和请求共用原超时。只使用阻塞替身和模拟响应。 |
| Docker | 递归排除测试、文档站和工具目录，保留合规文档。源码与 GoReleaser 两个 Dockerfile 直接复制 PostgreSQL 客户端与单份 `libpq.so.5`。 |
| 前端依赖 | 原基线实际为 30 条旧汇总导入和 19 条跨功能私有引用。全部迁移并移除旧入口与豁免机制，保留跨模块公开接口。 |
| 后端依赖和拆分 | 传输层、基础设施层生产文件对 `application/service` 的直接导入从 237、172 降到 0、0。兼容包生产文件由 66 降到 64，保留装配和仍有调用方的声明。应用层没有 Redis 客户端直连豁免。拆分调度、计费、HTTP、WS 透传和调度缓存，超长文件清单从 82 减至 77。 |

首次拆分对比了 386 个 Go 声明。随后单独整理了调度分支、WS 结果映射和实际所属包的引用。调度只在需要模型路由时构造账号索引，单一粘性目标从后向前查找。候选排序在请求内复用临时切片，保留兜底排队需要的原集合。

## 性能对照

Vite 生产构建的页面 JS 文件大小，单位为十进制 kB。静态依赖合计从构建清单递归去重，扣除入口已加载的公共文件，不包括异步词典、空闲预取和网络耗时。

| 页面 | 主文件改动前 → 后 | 主文件 gzip 前 → 后 | 静态依赖含页面前 → 后 |
| --- | ---: | ---: | ---: |
| 账号管理 | 961.10 → 310.90 | 221.08 → 79.99 | 2,182.65 → 858.01 |
| 系统设置 | 592.33 → 173.56 | 123.35 → 44.22 | 994.81 → 445.20 |

管理端英语和中文通用词典含共享依赖分别为 167.55、162.23 kB，原整包为 406.86、391.14 kB。`vendor-xlsx` 仍约 500.06 kB，按导出操作加载。使用相同的 `FROM scratch` 和 `COPY . /` 导出构建上下文，文件总大小从 68.88 MB 降至 45.72 MB。该口径包括所有未忽略文件，与 BuildKit 增量传输字节数不同。

Go 基准使用 `GOMAXPROCS=4`，每例 250 毫秒、5 次取中位数。连接池容量为 5,000，调度场景为 64 个可参与筛选但槽位均满的候选账号。

| 场景 | 原版 ns/op | 优化后 ns/op |
| --- | ---: | ---: |
| 全忙拒绝 | 10,296 | 260 |
| 普通命中 | 341.4 | 329.3 |
| 并发全命中 | 157.0 | 160.7 |
| 并发 99% 命中 | 373.7 | 369.0 |
| TLS 轮换 | 2,135 | 1,960 |
| 调度连续尝试并返回等待计划 | 71,213 | 46,927 |

并发全命中慢约 2.4%。调度的内存分配从 198,477 B/op、347 次降至 127,131 B/op、216 次。测试不含真实上游网络。

### 计费对账

旧压测未设置清理批次，实际每轮只清理 1 笔，且将结算与清理的较大值当作节点消费量。对照时两版都用修正后的生产消费者循环，配置每节点 4 个消费者、清理批次 128、轮询 10 毫秒。节点份额只统计已提交的结算数。每轮模拟 3,000 个用户、64 个生产者，每种节点数各投递 50,000 笔，3 轮取各列中位数。

| 同机逻辑节点 | 入队笔/秒前 → 后 | 入队 P95 毫秒前 → 后 | 停止投递后排空毫秒前 → 后 | 总秒数前 → 后 |
| --- | ---: | ---: | ---: | ---: |
| 1 | 6,411 → 15,880 | 25.16 → 6.17 | 107 → 97 | 7.92 → 3.25 |
| 2 | 8,326 → 15,044 | 9.94 → 6.63 | 117 → 96 | 6.12 → 3.42 |
| 4 | 8,244 → 15,018 | 9.87 → 6.62 | 114 → 99 | 6.17 → 3.43 |

每版 45 万笔核对余额、账号额度、幂等数、队列和 Redis 待结算投影。另测 5 万笔同时提交，幂等数 50,000，待结算余额和活动标记均为 0。修正统计口径后，四节点各轮的单节点份额范围从 20.9%–29.7% 变为 18.8%–29.5%。没有复现附件中的严重倾斜，暂时不能证明分配更均匀。测试依赖同一机器和共享数据库，不能据此推断生产延迟或水平扩展收益。

同键重试回归覆盖待结算、已结算及已归档三种状态。修复前，金额不同的重试先到达时，会连带拒绝同批中与数据库指纹一致的重试。修复后仅首次插入由批首决定指纹，已有记录逐笔按数据库指纹判断。PostgreSQL 回归连续 10 次通过，每次从 100 扣至 98.75，无重复扣款。

## 验证与复跑

- 后端默认与 unit 测试、结构检查、golangci-lint 2.9、Ent/Wire 二次生成核对通过。billing、identity、scheduler、ops、gateway 和 repository 的 unit 竞态检查通过。
- 集成测试 7 个包通过，含子测试 2,084 项。默认跳过的 10 个场景中，计费集群、计费突发和 Redis 突发单独运行通过。其余为本地套接字恢复专测、真实账号、三项 IPv6 环境和两项特殊 TLS 测试。两项常规公共 TLS 测试需要联网。站间迁移测试全部实际执行。
- 前端 ESLint、类型检查、两片 Vitest 共 488 个文件 2,967 项、生产构建通过。Chromium 使用本地模拟响应验证账号创建与编辑、设置页定位、支付表单、语言切换和备份标签。覆盖 1360 与 390 像素宽度。
- 工作流使用 actionlint 静态检查，未触发远端 CI。部署脚本的 Docker 检查及 macOS 上的 Apple container 模拟生命周期测试通过。源码镜像在空库上启动后，`/health`、`/ready`、`/`、`/admin/settings` 和 `/admin/accounts` 都返回 200。GoReleaser 打包路径使用同一已构建二进制验证。两份镜像分别使用自带的 `pg_dump` 和 `psql` 将测试表导出并恢复到新库，中文和小数值逐行一致。

从仓库根目录运行：

```sh
make check-docs check-repository-hygiene
make test-backend test-frontend
python3 -m unittest discover -s tools -p 'test_check_pnpm_audit_exceptions.py'
pnpm --dir frontend exec vitest run --shard=1/2
pnpm --dir frontend exec vitest run --shard=2/2
pnpm --dir frontend exec vite build --config vite.config.ts --manifest
python3 tools/check_frontend_chunks.py
```

在 `backend/` 执行 `make test-unit`、`make test-integration`。无 Docker socket 时，仓储测试读 `SUB2API_TEST_EXTERNAL_POSTGRES_DSN` 和 `SUB2API_TEST_EXTERNAL_REDIS_ADDR`，限流测试另用 `SUB2API_TEST_RATE_LIMIT_REDIS_ADDR`。站间迁移使用单独的 `SITE_MIGRATION_TEST_DSN` 和 `SITE_MIGRATION_TEST_BOOTSTRAP=1`。仅使用一次性空库，测试会清表。压力场景按需逐一设置 `SUB2API_RUN_CLUSTER_BILLING_STRESS=1`、`SUB2API_RUN_50K_BILLING_TEST=1` 或 `SUB2API_RUN_50K_REDIS_TEST=1` 后运行对应集成测试。

在配置好上述专用测试库的 Go 容器中，可以从 `backend/` 单独复跑计费场景。集群测试和突发测试会重置同一组表和 Redis 数据，需串行运行。

```sh
go test -tags=integration -count=10 -run '^TestDurableUsageBillingBatchUsesPersistedFingerprintForEachRetry$' ./internal/infrastructure/repository
SUB2API_RUN_CLUSTER_BILLING_STRESS=1 go test -tags=integration -v -count=3 -timeout=20m -run '^TestDurableUsageBillingQueueClusterPerformance$' ./internal/infrastructure/repository
SUB2API_RUN_50K_BILLING_TEST=1 go test -tags=integration -v -count=1 -timeout=15m -run '^TestDurableUsageBillingQueueConcurrent50000$' ./internal/infrastructure/repository
```

## 上线边界

本次不改表、价格规则或 HTTP/SSE/WS 协议。监测已开启的节点可用 `GATEWAY_CODEX_SIMULATION_PROBE_CONCURRENCY=128` 恢复旧并发上界，429 退避仍生效。部署前保留旧前端散列资源，避免已打开的标签页找不到异步模块。回退应用时保留持久队列和幂等表。进程在 PostgreSQL 提交前被强杀仍有未确认窗口，客户端已收到输出不代表结算完成。
