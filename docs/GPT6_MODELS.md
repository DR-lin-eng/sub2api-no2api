# GPT-6 模型目录与价格

## 官方资料

- [Models](https://developers.openai.com/api/docs/models)
- [GPT-6.3 Astra](https://developers.openai.com/api/docs/models/gpt-6.3-astra)
- [GPT-6.2 Astra](https://developers.openai.com/api/docs/models/gpt-6.2-astra)
- [GPT-6.2 Sol](https://developers.openai.com/api/docs/models/gpt-6.2-sol)
- [GPT-6.2 迁移指南](https://developers.openai.com/api/docs/guides/latest-model)
- [GPT-6.1 Sol](https://developers.openai.com/api/docs/models/gpt-6.1-sol)
- [GPT-6.1 Terra](https://developers.openai.com/api/docs/models/gpt-6.1-terra)
- [GPT-6 Sol](https://developers.openai.com/api/docs/models/gpt-6-sol)
- [GPT-6 Luna](https://developers.openai.com/api/docs/models/gpt-6-luna)
- [Pricing](https://developers.openai.com/api/docs/pricing)

截至 2026-12-12，内置 OpenAI 目录新增 `gpt-6.3-astra`，并包含 `gpt-6.2-astra`、`gpt-6.2-sol`、`gpt-6-astra`、`gpt-6.1-sol`、
`gpt-6.1-terra`、`gpt-6-sol` 和 `gpt-6-luna`。本次更新不改变账号测试默认值或已有
分组的默认映射。

## 能力

| 模型 | Model ID | 推理强度 | 上下文窗口 | 最大输入 | 最大输出 |
| --- | --- | --- | ---: | ---: | ---: |
| GPT-6.3 Astra | `gpt-6.3-astra` | low、medium、high、xhigh、max | 1,050,000 | 922,000 | 128,000 |
| GPT-6.2 Astra | `gpt-6.2-astra` | low、medium、high、xhigh、max | 1,050,000 | 922,000 | 128,000 |
| GPT-6.2 Sol | `gpt-6.2-sol` | low、medium、high、xhigh、max | 1,050,000 | 922,000 | 128,000 |
| GPT-6 Astra | `gpt-6-astra` | low、medium、high、xhigh、max | 1,050,000 | 922,000 | 128,000 |
| GPT-6.1 Sol | `gpt-6.1-sol` | low、medium、high、xhigh、max | 1,050,000 | 922,000 | 128,000 |
| GPT-6.1 Terra | `gpt-6.1-terra` | none、low、medium、high、xhigh、max | 1,050,000 | 922,000 | 128,000 |
| GPT-6 Sol | `gpt-6-sol` | none、low、medium、high、xhigh、max | 1,050,000 | 922,000 | 128,000 |
| GPT-6 Luna | `gpt-6-luna` | none、low、medium、high、xhigh、max | 1,050,000 | 922,000 | 128,000 |

七个模型均支持 text/image 输入、text 输出、Responses、Chat Completions、Batch、流式、
structured outputs、web search 和 prompt caching。GPT-6.2 Astra/Sol 和 GPT-6.1 Sol/Terra 的工具调用必须使用
Responses API；仅支持 Chat Completions 的账号在最终模型映射后拒绝这些工具请求。
GPT-6 Sol/Luna/Terra 的官方模型页明确列出 `none`；Astra、GPT-6.1 Sol 和两个 GPT-6.2 模型对不支持的 `none`/`minimal` 按兼容逻辑
降为 `low`。

GPT-6.2 的原生 Responses 路径移除 `temperature`、`top_p`、`top_logprobs` 和
`include` 中的 `message.output_text.logprobs`；Chat Completions 路径同时移除 `logprobs`。
保留其它 `include` 项、加密推理内容和 `max` 强度。模型发现补齐图片输入、工具和上下文元数据；
管理端白名单、身份映射预设及 OpenCode 配置包含这两个模型。显式账号映射和分组白名单仍决定实际可用范围。

## 标准价格

单位为 USD / 1M tokens。下表缓存写入采用 30 分钟保留期，为输入标准价的 1.25 倍；超过 272K 输入 token 的
请求，输入和缓存价格乘 2，输出价格乘 1.5；Fast（兼容 `priority`）乘 2，
Batch 乘 0.5。GPT-6.2 的官方价卡未列出 Flex，不从旧模型推断其可用性。

| 模型 | 输入 | 缓存读取 | 缓存写入 | 输出 |
| --- | ---: | ---: | ---: | ---: |
| GPT-6.3 Astra | 8.00 | 0.40 | 10.00 | 40.00 |
| GPT-6.2 Astra | 8.00 | 0.40 | 10.00 | 40.00 |
| GPT-6.2 Sol | 2.00 | 0.10 | 2.50 | 10.00 |
| GPT-6 Astra | 10.00 | 1.00 | 12.50 | 50.00 |
| GPT-6.1 Sol | 2.00 | 0.10 | 2.50 | 10.00 |
| GPT-6.1 Terra | 1.00 | 0.05 | 1.25 | 5.00 |
| GPT-6 Sol | 2.00 | 0.20 | 2.50 | 10.00 |
| GPT-6 Luna | 0.10 | 0.01 | 0.125 | 0.50 |

官方 Ultrafast 价卡覆盖 GPT-6 Astra、GPT-6.1 Sol 和两个 GPT-6.2 模型。
旧模型为 Standard 的 6 倍；GPT-6.2 在 2027-02-28（Pacific time）结束前为 3 倍，
自 2027-03-01 00:00 Pacific（08:00 UTC，北京时间 16:00）起自动切换为 6 倍。
切换使用既有计费时间参数，不依赖进程启动时间或价格目录刷新；叠加长上下文倍率，
并应用于输入、输出、缓存读取和缓存写入。
请求及用量记录保留 `service_tier=ultrafast`；模型专属计费策略也应用于渠道的 Standard
自定义价格，且不修改共享价格快照。未列出 Ultrafast 官方价卡的模型不推断此倍率。
JSON 或终止 SSE 事件附带实际 `service_tier` 时，以该值结算并记录用量；未返回时
沿用请求档位。请求 Ultrafast 后上游降为 Standard 的响应因此按 Standard 收费。

官方同时列出 12 小时缓存写入价格：GPT-6.2 Astra 为 20.00、GPT-6.2 Sol 为 5.00、Terra 为 2.50 USD / 1M tokens。
当前计费支持 OpenAI 30m/12h 独立写入用量桶；两桶合计必须等于聚合写入量，否则沿用聚合的 30 分钟单价，避免重复计费。
官方新增的 2/8 小时 background completion window 折扣也未接入当前同步计费。
Batch 价卡为模型元数据，不代表本次新增 Batch 提交、异步轮询或多代理协议入口。

内置 `backend/resources/model-pricing/model_prices_and_context_window.json` 与
`BillingService`/`PricingService` 的静态兜底都使用上述价格；远端价格目录存在时仍以
远端精确条目优先。

## 实现位置

- `backend/internal/shared/openai/constants.go`：`/models` 默认目录
- `backend/internal/application/service/openai_model_alias.go`：GPT-6 别名归一化和未知模型拒绝
- `backend/internal/application/service/openai_codex_transform.go`：Codex 模型映射
- `backend/internal/application/service/openai_gpt62_request.go`：保留对话前缀的 GPT-6.2 参数补丁
- `backend/internal/application/service/openai_compat_tool_model.go`：Responses 工具调用限制
- `backend/internal/application/service/openai_codex_models_service.go`：图片输入/Fast 能力补全；有 Ultrafast 价卡的模型同时声明 `ultrafast` 档位
- `backend/internal/application/service/openai_routing_hint.go`：Codex 路由提示保留 `priority`/`flex`/`ultrafast` 档位
- `backend/internal/application/service/billing_service.go`：统一计费静态兜底
- `backend/internal/application/service/billing_openai_ultrafast.go`：模型专属 Ultrafast 倍率
- `backend/internal/application/service/pricing_service.go`：动态目录缺失时的静态兜底
- `frontend/src/features/admin-accounts/presentation/composables/useModelWhitelist.ts`：管理端白名单
- `frontend/src/features/keys/presentation/resolvers/openCodeModelCatalogs.ts`：OpenCode 配置目录

## GPT-6.3 补充

`gpt-6.3-astra` 与已公布同价的 `gpt-6.3-astra-healthcare` 支持现有 Standard/Fast、长上下文和 30m/12h 独立写入桶计费；Healthcare 只登记价卡并保留出站 ID，不加入通用默认目录。6.3 不支持 Ultrafast/Flex，不继承 6.2 的促销倍率。12h 用量桶复用后续已补齐的计费能力。完整来源、验收和升级边界见[补充记录](reviews/gpt63-billing-20261212.md)。

### 持续模式

GPT-6.3 Astra 的 API Key 账号需要上游支持 [Responses 持续推理](https://developers.openai.com/api/docs/guides/persistent-reasoning)。直接调用 `POST /v1/responses` 时可使用以下请求。

```json
{
  "model": "gpt-6.3-astra",
  "input": "检查这份计划的时间冲突。",
  "reasoning": {"experimental": {"persistent": {"deadline": "24h"}}},
  "tools": [{"type": "clock"}],
  "store": false,
  "include": ["reasoning.encrypted_content"]
}
```

- 网关将 Astra 的 Codex `effort: "disabled"` 和兼容值 `"persistent"` 转成上面的公开参数。已有的 `clock.sleep` 命名空间保留。托管工具按 `type: "clock"` 识别。OAuth 账号保留 Codex 格式。
- 固定推理档位与持续推理互斥。分组配置了推理上限时，持续模式按策略拒绝或降到上限。策略检查顶层设置和最后一条有效的 `configuration_update`，也适用于模型映射后才确定为 Astra 的请求。
- 工具回传时重复发送原有推理设置和工具。无状态 HTTP 续接须依次带上此前的输入、完整输出和新结果。使用 WS 续接可在同一连接引用前一响应。网关不会为了工具回传自动续期。
- [WS 的 `response.create`](https://developers.openai.com/api/reference/resources/responses/websocket-events#response.create) 默认流式传输。持续模式下 API Key 出站帧省略 `stream`，保留预热字段 `generate: false`，拒绝 `background: true`。WS 转 HTTP 时，桥接层会给上游 POST 设置 `stream: true`。
- 只支持 Chat Completions 的上游无法执行持续模式。自定义中转还需确认其 Responses 实现支持该功能。24 小时是模型的推理期限，客户端和代理的超时仍然生效。
