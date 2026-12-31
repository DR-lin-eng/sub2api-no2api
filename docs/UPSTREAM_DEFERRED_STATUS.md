# 历史上游差异处理台账（2026-11-15）

后续同步先读本页和[机器台账](reviews/upstream-deferred-20261115/UPSTREAM_PRS.json)。历史批次说明保留原样，本页追加当前决策，避免旧文档中的“暂缓”覆盖后来已经完成的实现。

本轮冻结本项目 `39ea4774671a5035ea996ef0553a8b31be67fb3b`，上游 main 为 `530c5e3a4f9c73ca2b0881191d0ef8e0d82c5484`。上游冻结点已经是本项目祖先，没有新主线区间需要再做 tracking merge。审查范围来自 2026-08 至 2026-11 的原始记录，按 PR 编号去重为 198 项。

## 当前决策

| 数量 | 决策 | 含义 |
| --- | --- | --- |
| 54 | 本轮适配或重构 | 在当前 application / infrastructure / shared / feature owner 实现并验证 |
| 46 | 复用当前实现或当前运行面 | 其中部分上游依赖的独立运行面不存在；机器台账仍明确标出能力是否完整 |
| 98 | 保留本地契约或明确不采用 | 包含插件运行面、默认账单变化、新持久流程及替换既有调度/传输的方案；不声称这些新能力已实现 |

`diff_review_closed=true` 表示这份冻结补丁的处理决策已经记录。`capability_complete=false` 明确表示功能未完整实现或采用本地不同范围，不能据此宣传上游功能已合入。它们可以在新的能力设计被明确要求时重开；原补丁未变且当前 owner 无回归时，不重复扫描或再次移植已完成的子项。

每项保存原审查文档、固定 merge SHA、原始净 diff SHA-256、当前 owner、理由和重开条件。`RESOLUTIONS.json` 按同一契约归组，`HISTORICAL_INPUT.json` 保存发现来源，`build_ledger.py` 可复核无遗漏、无重复及源补丁摘要。Git 祖先关系不作为功能覆盖证明。

## 本轮实现

- 订阅退款兑换在原事务内锁定并重读订阅；日历扣减后仍剩数小时的订阅继续有效。代理到期 UPDATE 复核有效期、状态和回退配置；禁用的备用节点不可被选择；恢复原出口时清除旧出口的探测快照。
- OpenAI 流错误接受 `status` / `status_code` 两种字段，保持本站错误映射和安全重放约束。有效 access token 或旧额度快照不能自动清除 refresh-token 错误。非法 Codex UA 回到独立解析的同步版本，有效 Desktop 双版本保留；turn metadata 输出 ASCII JSON，Unicode 和大整数的值不变。
- Coding Plan 配额耗尽 403 不再永久禁用账号；仅使用已耗尽窗口的有效未来重置点。Gemini 补 RPC RetryInfo，保留真实日配额和 Vertex 共享容量策略。Antigravity 三种入口统一选择裸 Gemini 思考变体，显式映射和自映射优先；go/python GenAI SDK 不再接收其无法解析的注释心跳。Grok 冷却期间仍可诊断额度，模型调度状态不由诊断恢复。
- 工具 schema 补 `required:null`、Messages `input_schema`、Gemini 元组数组和 Anthropic 对象根联合。清洗只沿 schema 边遍历，不改默认值/常量或同名用户属性。根联合改为收集分支后一次编码，最多 512 分支和 16 层，超限保留原 schema。对象根联合不能保留所有跨属性的分支关联，沿用上游工具兼容的属性合并目的；不作为本站参数授权或执行校验。
- 前端修复用户/账号/监控切换后的旧响应覆盖、公告跨会话返回、设置失败重试、未加载分组即保存、IME 提前搜索/提交标签、上传读取竞态、卸载后启动 TOTP timer、日期跨午夜和取消编辑、RPM/倍率校验、科学计数 token 边界、回调斜杠及日历到期标签。

## 性能审查

DeepSeek 原实现对每条 assistant 消息在完整请求上执行一次 JSON set，历史越长复制越多。候选只改目标消息对象，随后一次拼接请求；非目标请求和已有明文 reasoning 保留。

| 固定 Docker linux/arm64 输入 | 主线中位耗时 | 候选中位耗时 | 主线 B/op | 候选 B/op |
| --- | --- | --- | --- | --- |
| 100 条 assistant 历史 | 448112 ns | 36778 ns | 1058712 | 51288 |
| 1000 条 assistant 历史 | 37215433 ns | 357461 ns | 88746865 | 501400 |

相同 Go 1.26.11、2 CPU、输入和 benchmark，各运行三次。原始样本见 [performance 记录](REPOSITORY_ARTIFACTS.md#历史产物)（`diagnostics/upstream-deferred-20261115/records/performance.json`）。这些数字不代表生产吞吐。schema、元数据与分组校验不新增外部 I/O、逐请求数据库查询、worker 或 timer；前端竞态保护是常数时间的请求版本比较。

未采用的性能方案也记录了原因：余额预占不能叠加每流续期和 Lua 全集合求和；调度 memo 不能共享可变嵌套对象、无容量上限或忽略旧写入节点；上游按 hash 无条件释放 session 不能清除另一并行请求的租约。新的 token TTL、免费 Fast、资源授权和显式 Gemini cache 需要独立契约，不能只移植默认价或迁移编号。

## 平滑升级与回退

本轮不新增数据库 migration、Ent/Wire 生成结果、持久账单字段、Redis key 或序列化队列格式；两个二进制共用原数据库和缓存。旧账号显式模型映射继续优先，历史费用不重算。

先让处理负数订阅兑换和代理到期任务的节点升级，再恢复这些操作的并发执行。混合版本中的旧兑换节点和旧扫描 worker 仍有原竞态，不能用新节点的单元测试宣称整组已经具备保证。需要回退时，先暂停这些并发写入或把相应操作路由到仍保留修复的节点；回退二进制不执行 Down SQL。

裸 Gemini 模型在未显式映射时新增思考变体解析。对需要跨版本保持完全相同目标的分组，可先保存明确的目标变体映射，再滚动替换网关节点。上游 OAuth、真实模型吞吐与生产数据不在本地假上游夹具的验证范围内。

## 验证与发布

命令、退出码、原始 gzip 日志及后续镜像/同库四阶段记录集中于[验证目录](reviews/upstream-deferred-20261115/README.md)。首次失败保留，不把修正后的成功覆盖为“从未失败”。前端基线的 8 个失败已在同镜像复现；本轮修正了权限/Pinia/确认密码测试夹具和中英文模板文案转义。

推送后以 PR 的精确 head SHA 跟踪 CI；合并后另以 main 的精确 merge SHA 核对工作流。发布结果以验证目录的实际记录为准。

## 后续增量范围

2026-12-02 的上游主线增量 `f53641e53..4f41f253f`（31 个 PR 与 2 个直接提交）见[增量审查](UPSTREAM_SYNC_20261202.md)及[机器台账](reviews/upstream-sync-20261202/UPSTREAM_PRS.json)。沿用已有队列和依赖，WS 历史及调度批写采用本地实现。对于更改重放、审核、目录、停调阈值或发布策略的差异，复用同一净补丁的关闭决定与明确的重开条件。

同日后续增量 `4f41f253f..667902572` 已适配 #9162 至当前快照与候选索引。[冻结差异与处理台账](reviews/upstream-sync-20261202-pr9162/UPSTREAM_PRS.json)

2026-12-03 的增量 `667902572..874e1b337`（16 个 PR）见[增量审查](UPSTREAM_SYNC_20261203.md)及[机器台账](reviews/upstream-sync-20261203/UPSTREAM_PRS.json)。补齐 #267 原 PR 的默认 Claude 自动缓存、WS 排队和按账号保留握手消息上限。

2026-11-16 的 61 个新主线 PR 由[增量审查](UPSTREAM_SYNC_20261116.md)及其机器台账单独关闭。
本页 198 项历史冻结决策保持不变；后续先检查各增量台账的 PR 与净 diff hash，不把能力未采用误报为功能已实现。

同日后续 7 个 PR 和 1 个直接提交由[后续增量台账](UPSTREAM_SYNC_20261116_FOLLOWUP.md)单独关闭；
上述 198 项与 61 项台账保持原始字节摘要，不重复移植已重构的结算、调度或 schema 子项。

2026-11-17 的 2 个新 PR 和版本提交见[增量审查](UPSTREAM_SYNC_20261117.md)。
复用当前 Astra/Sol Ultra Fast 6× 计费；#6443/#6444 的分组强制与免费 Fast 边界保持原决定。
新台账保存三份继承台账的原始摘要，关闭审查不代表新增分组强制能力。

2026-11-18 的 8 个新 PR 与版本提交见[增量审查](UPSTREAM_SYNC_20261118.md)。
四份继承台账原始字节保持不变；DeepSeek 线性改写和本项目 #219 的 GPT-6.2 适配复用当前 owner。
未采用的预占系统、渠道独立倍率与额外 TTL 单价不因关闭新补丁而被视为已经实现。

2026-11-20 的 39 个 PR、直接合并和版本提交见[增量审查](UPSTREAM_SYNC_20261120.md)。继承五份台账的 276 个历史 PR，按净补丁和当前能力边界继续跟踪。

项目内 PR #231 的网关热路径性能审查见[审查记录](PR231_GATEWAY_HOTPATH_REVIEW.md)。该 head 已完成性能、Docker、升级回退和 CI 核对，并标记 `diff_review_closed=true`、`capability_complete=true`。同一 head 和同一范围不重复检查，只有 head、owner 或能力边界变化时重开。

项目内 PR #269 恢复 JSON 校验、Responses 转 Anthropic 和嵌套解码的原编解码范围。见[冻结差异台账](reviews/protocol-json-codec-20261203/DIFF_REVIEW.json)。

项目内 PR #271 的 SSE 读取泵复用已有缓冲池，维持同步读取、背压和断线排水契约。冻结差异和重开条件见[审查台账](reviews/sse-stream-pump-20261204/DIFF_REVIEW.json)。

项目内 PR #272 恢复覆盖索引、默认开启、随短窗口更新六小时趋势和 HTTP 冷快照回源，部署开关与 API 节点分工见[审查台账](reviews/model-plaza-health-20261204/DIFF_REVIEW.json)。

项目内 PR #273 恢复全平台 Codex 和媒体组文本模板。模板适用的网关权限及七份 PR 的复核依据见[逐项复核](reviews/original-pr-reconciliation-20261204/README.md)。


2026-11-24 的上游增量审查见[审查记录](UPSTREAM_SYNC_20261124.md)及[机器台账](reviews/upstream-sync-20261124/UPSTREAM_PRS.json)。#9045 在当前 application owner 中补齐 `response.error` 非流式 400 字段保留，重复的 gorilla/websocket 依赖升级只应用一次。#9008 的自动分组写回和 #9052 的身份变量/WS 分桶保留本地契约，待独立能力设计后重开；上游版本号 0.2.25 不写入本项目。

2026-11-27 的 22 个上游主线 PR（`0f6671457..81ce8356d`）见[增量审查](UPSTREAM_SYNC_20261127.md)及[机器台账](reviews/upstream-sync-20261127/UPSTREAM_PRS.json)。19 项在当前分层 owner 适配并完成流式工具名还原、内容审核惰性环形队列与跨时区错误统计优化，#9046 复用当前秒级 429 冷却，#9084（Command Code 与分组扫描合成目录）和 #9085（硬编码 OpenCode UA 版本覆写）保留本地契约并标记 `capability_complete=false`。

2026-11-28 的上游增量 `81ce8356d..f53641e53` 涉及 104 个提交，按 35 个 PR、1 个回退和 1 个版本提交冻结。处理记录见[增量审查](UPSTREAM_SYNC_20261128.md)及[机器台账](reviews/upstream-sync-20261128/UPSTREAM_PRS.json)。

2026-11-30 对上游仍为 open 的 #9014 做了[专项审查](UPSTREAM_SYNC_20261130_PR9014.md)，[机器台账](reviews/upstream-pr9014-20261130/UPSTREAM_PRS.json)按 head `63f83b1e1` 和净补丁摘要关闭。Codex 请求自带 developer 基础提示词时不再合成第二份，判定在已解码请求上完成。该 PR 合入上游主线后，补丁摘要未变则沿用本决定，不重复移植。

2026-12-01 重新打开 15 个历史计费 PR，见[能力补齐记录](UPSTREAM_SYNC_20261201.md)及[机器台账](reviews/upstream-billing-capabilities-20261201/UPSTREAM_PRS.json)。分组强制 Fast/Ultrafast、免费 Fast、推理超限降档/拒绝与前后缀映射、OpenAI 30m/12h 缓存写入、渠道 1h/12h 单价与档位倍率、仅工作日分时及模型广场展示已实现。该台账对同 PR 的 `capability_complete` 生效；#7412 推理独立倍率和 #8825 文件价覆盖仍为 `false`。

2026-12-01 另重新打开 27 个小型暂缓 PR，见[补齐记录](UPSTREAM_SYNC_20261201_DEFERRED.md)及[机器台账](reviews/upstream-deferred-reopen-20261201/UPSTREAM_PRS.json)。#6473、#6542、#7304、#7361、#7294、#7395 已实现；#6320、#7308、#7540、#7613 由当前 owner 覆盖。A2 追加 14 项：#7303 已实现，#7811、#8287、#8352、#8373、#8390、#8837、#8962 由当前 owner 覆盖，#8736 保留本地通配符，#7473、#8596、#8598、#8610、#8790 不适用。B1 追加 #7448、#7442、#7609 已按本地 owner 实现。B2 追加 #7380、#7427 已按本地契约实现，#7526 由当前 owner 覆盖。B3 追加 #7615、#7643 已按本地契约实现。B4 追加 #6434、#7038 已按本地契约实现。B5 追加 #7579、#6254 已按本地契约实现。B6 追加 #6590、#7595 已按本地契约实现。B7 追加 #7646 已按本地 snapshot owner 实现。B8 追加 #7752 已按本地事务锁实现。B9 追加 #7378 已补齐 WS 组合路由，#7478 已按缓存准入实现简易模式 Key 金额窗口。B10 追加 #7684/#7726 Claude 重置次数查询与手动兑换。B11 追加 #7212 用户兑换记录分页（SQL 计数与有界归并）。B12 追加 #6188 用量记录展示策略改写前的推理强度（新增可空列，仅改写时写入）。B13 追加 #6283 用量记录标记原生压缩 v2 请求并支持过滤（新增默认 false 列，不改 request_type）。B14 追加 #6555 用量记录保存账号指定响应头中的上游请求 ID（新增可空列、无索引，仅诊断）。B15 追加 #6691 用户 Key 批量编辑（前端按 Key 调用现有更新接口，最多 5 并发），#7091 管理端订阅批量操作（逐项事务、幂等且不受断开影响）。B16 复核关闭 #7160、#7782、#7793、#8893、#8932（当前 owner 覆盖）与 #9085（不适用）。B17 #7412 推理强度倍率计价（迁移 271），#6303 单用户公开分组限制（迁移 272，默认关闭），#9052 请求头覆写身份变量（仅 API Key 账号），#9008 探测上游分组并写回账号名称/备注（默认关闭，依赖自动探测）。C 批复核 97 项（调度快照、在途预留、计费覆盖文件、Gemini 显式缓存、线下提现、备份归档、可信用户白名单、Command Code/Cline、被动监控 v2 等），新增行为默认关闭，逐单元记录见 [C 批台账](reviews/upstream-c-batch-20261201/README.md)。D 批补齐 #8319 管理员 Key 资源范围与来源 IP（在现有 Key 记录上扩展，路由目录默认拒绝）及 #8476 全权模式与资源策略的组合语义。#7618、#7247、#8006、#7387 的剩余能力（余额与专用表单、方舟 DELETE 与 token 计价、显式缓存开关与存储计费、双引擎审核配置与 engine_meta 迁移 340）已补齐。D 批复核 23 个额度展示与产品小项：#6384、#6388、#6488、#8900、#9117、#7730 已实现，#8918、#7736、#8883、#6769 以默认关闭的开关实现，#5616、#8747、#8763、#8664、#8800 由当前 owner 覆盖，#7413、#7555、#6960 不适用；#7401（仅积分展示）、#9107（仅新增模型提示词，默认关闭）为部分实现，#6602、#7532、#5925 未实现，这五项保持 `capability_complete=false`。该台账对同 PR 的 `capability_complete` 生效。

2026-12-07 的主线增量 `874e1b337..aa5d53fe8` 见[审查与验证](reviews/upstream-sync-20261207/README.md)及[逐项台账](reviews/upstream-sync-20261207/UPSTREAM_PRS.json)。31 个 PR 与两个直接提交按首父净补丁冻结，旧台账不变；本批关闭状态以新台账为准。

2026-12-12 的主线增量 `aa5d53fe8..b87e26728`（3 个 PR、2 个赞助说明提交）见[审查记录](reviews/upstream-sync-20261212/README.md)和[冻结台账](reviews/upstream-sync-20261212/UPSTREAM_PRS.json)。#7924 补齐默认关闭的自动重置及独立窗口；必需的 #6121/#7555 因此前置依赖重开，能力状态以本轮 `prerequisite_reopenings` 为准。#9330 按当前出站模型识别冷却，保留无显式规则时的有界容量重试；#9361 的安全目的通过 Go 1.26.12 与完整 x/net v0.64.0 达成，保留本站 Go 主版本。相同净补丁与相同 owner 契约不重复处理。

2026-12-12 后续主线增量 `b87e26728..b0d971761` 共 13 个提交。见[审查与升级记录](reviews/upstream-sync-20261212-followup/README.md)和[冻结台账](reviews/upstream-sync-20261212-followup/UPSTREAM_PRS.json)。#9367 的自定义中转计费与 #9376 的 Astra 适配均已完成，保留本项目版本号。复用 #282 的价格与 #283 的网关和计费改造。按 PR 和首父净补丁摘要关闭，摘要或能力边界变化时才重开。

2026-12-16 的上游主线增量 `b0d971761..3e3708377` 共 58 个提交、26 个 PR。见[审查与升级记录](reviews/upstream-sync-20261216/README.md)和[冻结台账](reviews/upstream-sync-20261216/UPSTREAM_PRS.json)。按首父净补丁、当前 owner 和能力边界逐项适配；复用已有实现或保留本地契约的差异一并记录，后续仅在补丁摘要或能力边界变化时重开。

2026-12-17 按 #295 合入点重新核对 #296 和 #297。上游仍为 `3e3708377`，沿用 26 份冻结补丁。以[本次复审](reviews/upstream-sync-20261217/README.md)和[逐项台账](reviews/upstream-sync-20261217/UPSTREAM_PRS.json)作为该区间当前决定。修正 #9139、#9465、#9470、#9471、#9472、#9474、#9475 的缺口，优化 #9385，另外 18 项复用。原始补丁和历史台账摘要不变，后续从该冻结点继续。

2026-12-17 后续同步冻结 `3e3708377..bbdd6de93`，含 14 个 PR 和一个上游版本提交。见[审查记录](reviews/upstream-sync-20261217-followup/README.md)和[机器台账](reviews/upstream-sync-20261217-followup/UPSTREAM_PRS.json)。#9448 依赖的 #6602 固定账号来源已按现有 JSONB 和鉴权快照补齐，范围以本次 `prerequisite_reopenings` 为准。继承旧台账时保留原摘要，不重复处理相同净补丁和未变化的本地契约。

2026-12-18 冻结 `bbdd6de93..e1f344e18`，共 8 个提交。#9529 补齐 API Key 视频中继，#9523 修复 Grok 推理摘要和重试。只重开 #5888 中与推理记录解码有关的部分，保留既有协议和调度分层。两次赞助内容更新沿用本项目排除决定。见[审查记录](reviews/upstream-sync-20261218/README.md)和[机器台账](reviews/upstream-sync-20261218/UPSTREAM_PRS.json)。下次从 `e1f344e18` 继续，仅在净补丁、代码职责或兼容范围变化时重开。

2026-12-19 冻结 `e1f344e18..27119a9db`，共 29 个提交，14 个首父 PR。见[审查与升级记录](reviews/upstream-sync-20261219/README.md)和[机器台账](reviews/upstream-sync-20261219/UPSTREAM_PRS.json)。10 项适配、4 项优化。仅重开 #5925 的 Grok 输入空字段处理和 #7683 的 Bedrock 结构化输出内联，沿用 #9367 的计费规则及 #9523 的推理摘要处理。下次从 `27119a9db` 继续，按 PR、净补丁摘要及各项重开条件复用决定。

2026-12-19 第二批冻结 `27119a9db..fd2cd2e02`，共 7 个提交，首父链有 #9562 和 #9561 两个 PR。见[审查与升级记录](reviews/upstream-sync-20261219-followup/README.md)和[机器台账](reviews/upstream-sync-20261219-followup/UPSTREAM_PRS.json)。两个增量均完成适配和性能优化。复用 #8549 已关闭的显式会话边界，以及现有固定目录、调度快照和结算流程。下一批从 `fd2cd2e02` 继续，只在补丁、依赖契约或对应测试变化时重开。

2026-12-21 冻结 `fd2cd2e02..3b2c6b041`，共 6 个提交，首父链为 #9564 和 #9575。见[审查和同库升级](reviews/upstream-sync-20261221/README.md)及[机器台账](reviews/upstream-sync-20261221/UPSTREAM_PRS.json)。补齐视频工具预检与 System One 多模型支持。仅重开 #7425 的平台与固定模型范围，以及 #7114 的 Ollama 组合调度和旧缓存投影。下次从 `3b2c6b041` 继续，按冻结补丁摘要与重开条件复用原决定。

2026-12-21 第二批冻结 `3b2c6b041..675aeaaa4`，22 个提交、9 个首父 PR。见[审查和升级记录](reviews/upstream-sync-20261221-followup/README.md)及[机器台账](reviews/upstream-sync-20261221-followup/UPSTREAM_PRS.json)。5 项适配、3 项优化，#9593 复用现有测试。#9590 仅重开 #7060 的 Gemini 图片兼容入口，修复 API Key 中继在解析阶段被拒绝的问题。下次从 `675aeaaa4` 继续，仅在净补丁、依赖契约或回归证据变化时重开。

2026-12-21 第三批冻结 `675aeaaa4..eb78a3370`，31 个提交，首父链含 13 个 PR 和一次上游版本更新。见[审查与同库验证](reviews/upstream-sync-20261221-followup2/README.md)及[机器台账](reviews/upstream-sync-20261221-followup2/UPSTREAM_PRS.json)。#9604 只重开 #5888 的 OpenAI setup-token 推理路径。#7247 保留本地冻结与事务结算，#8804 保留客户端工具处理。#9573 隔离跨用户缓存，保留真实来源，不采纳第三方身份替换。本项目版本独立发布。下次从 `eb78a3370` 继续，按净补丁摘要与各项重开条件复用本批决定。

2026-12-22 冻结 `eb78a3370..22a447a4b`，共 4 个提交，首父链为 #9624。见[审查与同库验证](reviews/upstream-sync-20261222/README.md)及[机器台账](reviews/upstream-sync-20261222/UPSTREAM_PRS.json)。补齐 Claude Opus/Sonnet 5.6 的目录、参数、签名历史、Bedrock、计费与客户端导出，并锁定 parse5 修复版本。仅在新版所需的 OpenCode 模板、全局配置、effort 与工具集范围复核 #7509 和 #7683。复用 #9558 的结构化输出和 #8381 的旧型号缓存价。下一批从 `22a447a4b` 继续，按 PR、首父净补丁摘要和重开条件复用本次决定。

2026-12-22 第二批冻结 `22a447a4b..998890b2d`，共 29 个提交、12 个首父 PR 和一次版本更新。见[审查与升级验证](reviews/upstream-sync-20261222-followup/README.md)及[机器台账](reviews/upstream-sync-20261222-followup/UPSTREAM_PRS.json)。复用 #8355 计价、#9604 字段重试预算、#9586 付费套餐识别和现有 OAuth 状态存储。新增工具与模型处理、额度解析、诊断文本检查、组合分组错误规则、资料刷新与分页。保留项目版本。下一批从 `998890b2d` 继续，相同 PR 和净补丁按各项重开条件复用。

2026-12-23 冻结 `998890b2d..54ca3c4359`，31 个提交、三个首父 PR 和一次赞助更新。见[审查与升级记录](reviews/upstream-sync-20261223/README.md)及[机器台账](reviews/upstream-sync-20261223/UPSTREAM_PRS.json)。逐项核对 #9656 的批内 PR 与审计后续，仅补齐新版冷却依赖的 #6260 传输失败转移；复用现有分类、JSON 编辑、监控和结算。账号及模型兜底冷却采用原子延长。下一批从 `54ca3c4359` 继续，按冻结净补丁和具体重开条件复用本次决定。

2026-12-25 冻结 `54ca3c4359..5669c0e67c`，95 个提交、36 个合并 PR 和 4 个直接首父提交。见[独立复审与升级记录](reviews/upstream-sync-20261225/README.md)及[逐项台账](reviews/upstream-sync-20261225/UPSTREAM_PRS.json)。复用另一个工作树的稳定候选快照，补齐失效内容恢复、档位交集、旧版 Responses 字段、流式故障、累计用量、搜索配置及精确路由价格等缺口。历史台账保持原摘要，下一批从 `5669c0e67c` 继续，只按补丁、职责和能力边界的变化重开。

2026-12-26 冻结 `5669c0e67c..c14f577e87`，共 9 个提交、3 个合并 PR 和 2 个赞助更新。见[审查与升级记录](reviews/upstream-sync-20261226/README.md)及[逐项台账](reviews/upstream-sync-20261226/UPSTREAM_PRS.json)。#9722 增加重置前端白名单，#9725 仅重开 #9562 的分类、计次和通知，#9736 复用本项目已有的持续推理并补齐别名和多轮用量。宣传内容沿用项目约定。下一批从 `c14f577e87` 继续，按 PR、冻结净差异和重开条件复用决策。

2026-12-27 冻结 `c14f577e87..efc24fdc0b`，56 个提交、21 个合并 PR 和一次版本更新。见[审查与升级记录](reviews/upstream-sync-20261227/README.md)及[逐项台账](reviews/upstream-sync-20261227/UPSTREAM_PRS.json)。复用迁移 391 的 8K 用量约束及已有签名、缓存和可靠结算。#8309 的依赖只按本次范围重开。下一批从 `efc24fdc0b` 继续，按首父净补丁摘要与重开条件复用决定。

2026-12-29 冻结 `efc24fdc0b..920c2868da`，4 个提交，首父链包括 #9764 和一次赞助更新。见[审查与升级记录](reviews/upstream-sync-20261229/README.md)及[逐项台账](reviews/upstream-sync-20261229/UPSTREAM_PRS.json)。OpenAI 账号测试复用本地目录和 OAuth 图片选项，补齐透传发送模型名和手动输入。下一批从 `920c2868da` 继续。

2026-12-31 冻结 `920c2868da..73c6954c49`，42 个提交、18 个首父 PR、一次赞助更新和一次版本更新。见[审查和同库回退](reviews/upstream-sync-20261231/README.md)及[逐项台账](reviews/upstream-sync-20261231/UPSTREAM_PRS.json)。仅按新依赖重开 #7308、#9573、#9725、#5925 的相关部分。旧补丁及独立能力状态保持原值。下次从 `73c6954c49` 开始，按 PR、首父净补丁摘要和明确重开条件复用本轮决定。
