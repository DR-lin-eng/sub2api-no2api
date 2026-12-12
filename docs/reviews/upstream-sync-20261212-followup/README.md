# 2026-12-12 上游主线追加审查

项目基线为 `f8ae555707b3f500aa825b9cd30dab34a3077197`。上游 `b87e267281b2be14ae63535719a7eae2e24a28b1..b0d97176144fddc6e860a011bb43e10397650165` 共 13 个提交，按首父拆成两个 PR 和一个版本提交。[冻结台账](UPSTREAM_PRS.json)记录了 65 个文件、各补丁 SHA-256、实现位置及重开条件。复用[上一批审查](../upstream-sync-20261212/README.md)和[计费能力台账](../upstream-billing-capabilities-20261201/UPSTREAM_PRS.json)，原始文件未改动。

## 本次同步的功能

### [#9367 自定义中转计费](https://github.com/Wei-Shaw/sub2api/pull/9367)

OpenAI API Key 账号可在创建、编辑及批量编辑中选择忽略中转的 `service_tier=default` 回显。批量默认不修改。只有生效的 HTTP(S) 自定义地址允许启用，官方 API 始终按实际档位结算。服务端校验类型和地址，覆盖普通更新、复制、导入、增量 Extra、批量写入和 CRS 同步。更换地址时清除旧选择，同一请求明确为新地址启用时重新校验。批量清理合并到原 PostgreSQL UPDATE，保留其他 Extra 字段。

缺省沿用终止事件的实际档位。启用后使用 Fast 策略执行完毕的出站档位，已过滤的 Fast 不额外收费，明确的 flex 降级继续生效。用量对象保留实际回显。影子账号以凭据账号判断，收费和日志使用同一结果。没有新增结算队列、按请求查询或后台任务。

### [#9376 GPT-6.3 Astra](https://github.com/Wei-Shaw/sub2api/pull/9376)

- 内嵌上游模型描述和提示词。处理公开别名、日期快照、模型排序、缓存清单、旧版默认模板及缺失字段，保留自定义模板。API Key 关闭 Responses Lite。混合目录按可用账号的共同能力展示音频和 Lite，兼容 Chat 的出口不宣称支持音频。
- 原生 Responses、透传、Chat、Messages、回退及 WS 逐轮处理共用出站模型判断。清理不支持的采样参数，保留其他 include、加密历史和消息前缀。需要 Responses 的工具调用受原能力检查约束。组合池在选中 OpenAI 账号后应用 WS 分组策略。
- 分组上限覆盖公开的 `reasoning.experimental.persistent` 对象、Codex 的 `disabled` 以及最后一条有效的 `configuration_update`。超限可降档或拒绝，保留已被覆盖的记录，模型映射后只复核持久推理上限。已发出 SSE 心跳的 Responses 用 `response.failed` 收尾。已知旧模型继续将 max 转为 xhigh，新模型和自定义名称保留 max。
- 复用本项目 [#282 的 Astra、Healthcare 价格与缓存规则](../gpt63-billing-20261212.md)、现有模型白名单和 OpenCode 目录。Healthcare 保留独立 ID，Astra 公开目录只声明 Fast。保留 #283 的可靠结算、网关分层和缓冲复用。
- 上游 v0.2.29 只调整版本文件。本站保留独立发布版本 0.1.256。两条 PR 的能力均已适配，启用方式见下表。

## 兼容性与回退

| 选项 | 默认 | 启用后的变化 |
| --- | --- | --- |
| 账号 Extra 的 `openai_ignore_default_service_tier_downgrade` | 关闭 | 仅选定的自定义 API Key 中转忽略 default 回显 |
| `gateway.openai_codex_subscription_billing` | 关闭 | OpenAI OAuth 和 setup-token 忽略 default 回显，并按实际出站 Astra 免模型长上下文附加费 |
| `gateway.openai_gpt63_strict_reasoning` | 关闭 | 拒绝 Astra 的 none 和 minimal，默认保留原有兼容转换 |

所有节点先使用默认配置升级。待网关、管理端和结算节点版本一致，再按需启用。新目录、采样兼容、max 处理与已有分组上限修正直接生效。旧节点无法执行新的持久推理检查，混跑期间应将依赖新行为的流量固定到新版。启用严格模式前检查旧客户端。回退前关闭已启用选项，排空在途请求和结算任务，再切换镜像。无新迁移、Ent/Wire 变更或队列格式变化，历史账单不重算。

## 性能对照

Docker linux/arm64，Go 基准 `-cpu=2 -count=5 -benchtime=300ms -benchmem`。在干净基线中仅加入相同的长历史基准。下表为中位数，内存按每次操作计。

| 输入 | 主线 ns/op | 候选 ns/op | 主线 B/op | 候选 B/op |
| --- | ---: | ---: | ---: | ---: |
| 1,000 条普通历史消息 | 49,303 | 28,034 | 0 | 0 |
| 1,000 条历史消息后追加生效的持久推理更新 | 49,356 | 143,421 | 0 | 73,772 |
| 短请求显式超限降档 | 471.8 | 348.6 | 296 | 64 |
| 短请求无推理字段 | 153.9 | 35.03 | 0 | 0 |
| 单模型既有目录投影 | 15,459 | 16,842 | 12,148 | 13,068 |

主线忽略输入数组内的更新。完成相同改写的初版为 262,948 ns/op、8 次分配。优化后单次遍历顶层字段并复用已定位的字节位置，改写末尾一项时复制一次请求体，降至 3 次分配。多个字段同时改写时使用原补丁机制，避免复用过期位置。保留 Unicode 转义键检查，普通请求无策略字段时提前返回。目录投影夹具使用既有 6.1 Sol，额外分配已列出。以上数据仅衡量本地函数。

## 验证与追踪

[验证记录](VERIFICATION.json)列出日志摘要和五轮基准。Docker 全量后端单测、分层检查、8 包定向 race、后端 lint、PostgreSQL 18 和 Redis 8.4 完整仓储集成、前端 488 个文件 2,956 项测试、ESLint、类型检查和镜像构建均通过。首次只读挂载无法创建 Ent 临时目录，改用容器内可写副本。一次并行 lint 退出 137，单独以并发 2 重跑为零问题。

用同一临时数据库和缓存依次运行原版、混合版本、新版及回退原版，逐阶段检查 /health 和 /ready。346 条迁移的文件名与校验值完全相同。Playwright 使用实际 Vue 创建、编辑和批量设置组件与虚构账号，1280 和 390 像素宽度均无横向溢出。浏览器验证未登录管理后台。未接入生产、真实上游或支付服务。

[PR #284](https://github.com/DR-lin-eng/sub2api-no2api/pull/284) 的已验证提交 `874b66be217d6583c0b332662809380dee83f45e` 已通过 [GitHub CI](https://github.com/DR-lin-eng/sub2api-no2api/actions/runs/48996383878)、[安全扫描](https://github.com/DR-lin-eng/sub2api-no2api/actions/runs/48996383906)与 [Docker PR 镜像构建](https://github.com/DR-lin-eng/sub2api-no2api/actions/runs/48996383920)。相同 SHA 的 push 事件 CI 和安全扫描也通过。后续仅补录验证结果，最终合并 SHA 和主线检查以 PR 与 GitHub Actions 为准。CLA Assistant 在此 fork 未启动任何作业，工作流条件只允许上游仓库执行。

原始日志、脚本和截图位于 Git 忽略的 `artifacts/sync63/`，按[产物归档规范](../../REPOSITORY_ARTIFACTS.md)处理。语义适配单独提交，随后以 ours 合并冻结上游，保证跟踪提交不改变运行代码。PR 合并后检查 main 的精确合并 SHA。可用下列命令复核首父补丁与祖先关系。

```sh
python3 tools/verify-upstream-ledger.py --ledger docs/reviews/upstream-sync-20261212-followup/UPSTREAM_PRS.json --require-ancestry
```
