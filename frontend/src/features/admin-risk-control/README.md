# Admin Risk Control

风险控制 feature 负责审核配置、入口与边缘防护运行状态、命中记录和管理员解禁操作。

- `data/datasources/`: 风控配置、状态、日志和管理动作协议（`listLogs` 支持 `AbortSignal` 取消过期请求）。
- `presentation/pages/`: 路由级加载、保存、日志刷新、轮询与设置弹窗开关编排。
- `presentation/widgets/`: 运行概览、记录表格、通用卡片单选组 `OptionCardGroup.vue`，以及 `widgets/settings/` 下的设置弹窗容器与按 Tab 拆分的子表单（含独立审核测试沙盒 `AuditSandboxTab.vue`）。
- `presentation/composables/`: 轮询防重入与页面可见性暂停（`useRiskControlPolling`）、日志竞态保护（`useRiskControlLogs`）、已生效配置与编辑草稿隔离及校验（`useRiskControlConfig` / `riskControlValidation`）、API Key 池管理（`useRiskControlApiKeys`）、Flagged Hash 操作（`useFlaggedHashes`）、表单归一化与双引擎草稿切换。

页面是请求和状态 owner。主页概览卡、运行状态卡与记录面板的模型过滤摘要均由只读 `savedConfig` 驱动，弹窗内所有编辑作用于独立 `draftForm`，取消关闭不污染主视图并在存在未保存变更时二次确认。记录 widget 只展示并上抛筛选、分页和解禁动作；resolver 必须保持旧配置缺失字段的默认值。入口页同时管理 Cloudflare 持久配置和运行健康：Token 输入只上送、保存后清空，后端只回传 `api_token_configured`。Cloudflare 可选择逐条 Access Rule 或按多个主机名维护多个 WAF Rule 分片；WAF 区展示后端缓存的 24 小时请求与拦截合计及逐主机明细，不在页面刷新时直连 Cloudflare。已配置且启用时默认只显示配置摘要，主配置和高级参数分两级按需展开。健康字段仍必须兼容旧后端缺失字段。审核引擎默认 `openai`（`/v1/moderations`）；`typesafe` 调用 `/v1/systemone`，只审核文本。两种引擎各自保存 Base URL、密钥池、模型、超时、重试和阈值（后端 `engine_configs`），页面切换引擎只交换 `moderationEngineDrafts.ts` 中的草稿，保存时把非当前引擎的已编辑草稿放入 `engine_configs`；旧响应缺少 `engine`/`engine_configs` 时按 `openai` 和默认值展示。审核日志的 `engine_meta` 可为空（旧记录）。扩展配置时同步检查 load/save 双向转换，并保持唯一的 15 秒状态轮询（带 in-flight 互斥锁与 `visibilitychange` 暂停/恢复）及卸载清理。

验证入口：

```sh
pnpm exec vitest run src/features/admin-risk-control
pnpm run typecheck
```
