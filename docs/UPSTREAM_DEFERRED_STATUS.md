# 历史上游差异处理台账（2026-11-15）

后续同步先读本页和[机器台账](../diagnostics/upstream-deferred-20261115/UPSTREAM_PRS.json)。历史批次说明保留原样，本页追加当前决策，避免旧文档中的“暂缓”覆盖后来已经完成的实现。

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

相同 Go 1.26.11、2 CPU、输入和 benchmark，各运行三次。原始样本见 [performance 记录](../diagnostics/upstream-deferred-20261115/records/performance.json)。这些数字不代表生产吞吐。schema、元数据与分组校验不新增外部 I/O、逐请求数据库查询、worker 或 timer；前端竞态保护是常数时间的请求版本比较。

未采用的性能方案也记录了原因：余额预占不能叠加每流续期和 Lua 全集合求和；调度 memo 不能共享可变嵌套对象、无容量上限或忽略旧写入节点；上游按 hash 无条件释放 session 不能清除另一并行请求的租约。新的 token TTL、免费 Fast、资源授权和显式 Gemini cache 需要独立契约，不能只移植默认价或迁移编号。

## 平滑升级与回退

本轮不新增数据库 migration、Ent/Wire 生成结果、持久账单字段、Redis key 或序列化队列格式；两个二进制共用原数据库和缓存。旧账号显式模型映射继续优先，历史费用不重算。

先让处理负数订阅兑换和代理到期任务的节点升级，再恢复这些操作的并发执行。混合版本中的旧兑换节点和旧扫描 worker 仍有原竞态，不能用新节点的单元测试宣称整组已经具备保证。需要回退时，先暂停这些并发写入或把相应操作路由到仍保留修复的节点；回退二进制不执行 Down SQL。

裸 Gemini 模型在未显式映射时新增思考变体解析。对需要跨版本保持完全相同目标的分组，可先保存明确的目标变体映射，再滚动替换网关节点。上游 OAuth、真实模型吞吐与生产数据不在本地假上游夹具的验证范围内。

## 验证与发布

命令、退出码、原始 gzip 日志及后续镜像/同库四阶段记录集中于[验证目录](../diagnostics/upstream-deferred-20261115/README.md)。首次失败保留，不把修正后的成功覆盖为“从未失败”。前端基线的 8 个失败已在同镜像复现；本轮修正了权限/Pinia/确认密码测试夹具和中英文模板文案转义。

推送后以 PR 的精确 head SHA 跟踪 CI；合并后另以 main 的精确 merge SHA 核对工作流。发布结果以验证目录的实际记录为准。

## 后续增量范围

2026-11-16 的 61 个新主线 PR 由[增量审查](UPSTREAM_SYNC_20261116.md)及其机器台账单独关闭。
本页 198 项历史冻结决策保持不变；后续先检查两个台账的 PR 与净 diff hash，不把能力未采用误报为功能已实现。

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


2026-11-24 的上游增量审查见[审查记录](UPSTREAM_SYNC_20261124.md)及[机器台账](../diagnostics/upstream-sync-20261124/UPSTREAM_PRS.json)。#9045 在当前 application owner 中补齐 `response.error` 非流式 400 字段保留，重复的 gorilla/websocket 依赖升级只应用一次。#9008 的自动分组写回和 #9052 的身份变量/WS 分桶保留本地契约，待独立能力设计后重开；上游版本号 0.2.25 不写入本项目。

2026-11-27 的 22 个上游主线 PR（`0f6671457..81ce8356d`）见[增量审查](UPSTREAM_SYNC_20261127.md)及[机器台账](../diagnostics/upstream-sync-20261127/UPSTREAM_PRS.json)。19 项在当前分层 owner 适配并完成流式工具名还原、内容审核惰性环形队列与跨时区错误统计优化，#9046 复用当前秒级 429 冷却，#9084（Command Code 与分组扫描合成目录）和 #9085（硬编码 OpenCode UA 版本覆写）保留本地契约并标记 `capability_complete=false`。

2026-11-28 的上游增量 `81ce8356d..f53641e53` 涉及 104 个提交，按 35 个 PR、1 个回退和 1 个版本提交冻结。处理记录见[增量审查](UPSTREAM_SYNC_20261128.md)及[机器台账](../diagnostics/upstream-sync-20261128/UPSTREAM_PRS.json)。

2026-11-30 对上游仍为 open 的 #9014 做了[专项审查](UPSTREAM_SYNC_20261130_PR9014.md)，[机器台账](../diagnostics/upstream-pr9014-20261130/UPSTREAM_PRS.json)按 head `63f83b1e1` 和净补丁摘要关闭。Codex 请求自带 developer 基础提示词时不再合成第二份，判定在已解码请求上完成。该 PR 合入上游主线后，补丁摘要未变则沿用本决定，不重复移植。

2026-12-01 重新打开 15 个历史计费 PR，见[能力补齐记录](UPSTREAM_SYNC_20261201.md)及[机器台账](../diagnostics/upstream-billing-capabilities-20261201/UPSTREAM_PRS.json)。分组强制 Fast/Ultrafast、免费 Fast、推理超限降档/拒绝与前后缀映射、OpenAI 30m/12h 缓存写入、渠道 1h/12h 单价与档位倍率、仅工作日分时及模型广场展示已实现。该台账对同 PR 的 `capability_complete` 生效；#7412 推理独立倍率和 #8825 文件价覆盖仍为 `false`。

2026-12-01 另重新打开 27 个小型暂缓 PR，见[补齐记录](UPSTREAM_SYNC_20261201_DEFERRED.md)及[机器台账](../diagnostics/upstream-deferred-reopen-20261201/UPSTREAM_PRS.json)。#6473、#6542、#7304、#7361、#7294、#7395 已实现；#6320、#7308、#7540、#7613 由当前 owner 覆盖。A2 追加 14 项：#7303 已实现，#7811、#8287、#8352、#8373、#8390、#8837、#8962 由当前 owner 覆盖，#8736 保留本地通配符，#7473、#8596、#8598、#8610、#8790 不适用。B1 追加 #7448、#7442、#7609 已按本地 owner 实现。B2 追加 #7380、#7427 已按本地契约实现，#7526 由当前 owner 覆盖。B3 追加 #7615、#7643 已按本地契约实现。B4 追加 #6434、#7038 已按本地契约实现。B5 追加 #7579、#6254 已按本地契约实现。B6 追加 #6590、#7595 已按本地契约实现。B7 追加 #7646 已按本地 snapshot owner 实现。B8 追加 #7752 已按本地事务锁实现。B9 追加 #7378 已补齐 WS 组合路由，#7478 已按缓存准入实现简易模式 Key 金额窗口。B10 追加 #7684/#7726 Claude 重置次数查询与手动兑换。B11 追加 #7212 用户兑换记录分页（SQL 计数与有界归并）。该台账对同 PR 的 `capability_complete` 生效。
