# DeepSeek、Kimi、智谱 GLM 与 MiniMax

这四个厂商都有独立的平台选项。先在 **分组管理** 创建对应平台的测试组，再从 **账号管理 → 添加账号** 选同名厂商。用本页核对 **接入模式**、**上游协议** 和 **Base URL**，最后填写该厂商的 API Key 并勾选测试组。

## 先选协议

「上游协议」决定网关如何访问供应商。用户发来的请求格式由本站端点决定。先让一个协议通过，再增加其他入口。

| 表单选项 | 什么时候用 | 要检查的字段 |
| --- | --- | --- |
| Chat Completions | 兼容聊天，或保持旧账号行为 | Chat 的基础地址 |
| 按入站 API 自适应 | 同一账号需要兼顾不同客户端 | 逐项核对「协议端点」，保留各自路径 |
| Anthropic Messages | 明确提供 Messages 接口的服务 | 使用 Anthropic 兼容基址 |
| Responses API | 已核实对应模型支持原生 Responses | 只在表单提供该选项时使用 |

以下是本版本界面预置地址。切换套餐或协议后务必检查是否保留了旧的自定义地址。请勿将本站地址粘到供应商地址栏。

## DeepSeek {#deepseek}

<DocShot name="deepseek" width="951" height="1040" narrow caption="按入站 API 自适应时，Chat、Messages、Responses 分别有自己的地址栏。" />

1. 选 **DeepSeek**，按上游凭证用途选择按量付费或 Coding Plan。只需聊天可先保留 Chat Completions。
2. Chat 和 Responses 的默认基址是 `https://api.deepseek.com`，Messages 是 `https://api.deepseek.com/anthropic`。自适应模式下分栏填写。
3. 保存后用供应商允许的真实模型做账号测试。在 DeepSeek 渠道添加该模型的价格，用[Chat 请求](/api/chat-completions)测试，再用同一公开名验证[Messages](/api/messages)。
4. 若只有推理模型多轮失败，保留协议要求的历史和工具结果做两轮复测，区分请求体问题和上游认证问题。

## Kimi {#kimi}

<DocShot name="kimi" width="951" height="790" narrow caption="Kimi 切换到 Coding Plan 后，Chat 地址包含 coding/v1。" />

| 接入模式 | Chat / Responses 基址 | Messages 基址 |
| --- | --- | --- |
| 按量付费 | `https://api.moonshot.cn/v1` | `https://api.moonshot.cn/anthropic` |
| Coding Plan | `https://api.kimi.com/coding/v1` | `https://api.kimi.com/coding` |

为两种套餐各建一个账号。核对 Key 和模式的对应关系，再检查白名单。若打算给编程客户端单独限额，给 Coding Plan 关联独立分组，在 Kimi 渠道按该组的实际模型配置价格。遇到 401 或 404，先对照整行地址，确认没有把按量地址与套餐凭证混用。

## 智谱 GLM {#zhipu}

<DocShot name="zhipu" width="951" height="973" narrow caption="智谱 Coding Plan 下的组织 ID、项目 ID 和专用 Chat 地址。" />

1. 按量 Chat 基址为 `https://open.bigmodel.cn/api/paas/v4`。Coding Plan 使用 `https://open.bigmodel.cn/api/coding/paas/v4`。Messages 使用 `https://open.bigmodel.cn/api/anthropic`。
2. 团队版 Coding Plan 必须填**组织 ID**，指定项目时再填**项目 ID**。确认 Key 有权访问该组织和项目。
3. 本平台的上游协议选项为 Chat、自适应和 Messages。需要服务 Responses 客户端时，请实际验证转换后的请求和工具调用，避免手填未经验证的 Responses 端点。
4. 先测一个精确 GLM 模型，再把验证过的名称加入智谱渠道定价，最后按需启用限制。

## MiniMax {#minimax}

<DocShot name="minimax" width="951" height="780" narrow caption="按量付费账号使用 Chat Completions 的基础地址。切换 Messages 时要一起核对路径。" />

选择 **MiniMax**，按凭证选择模式。Chat / Responses 默认 `https://api.minimaxi.com/v1`，Messages 默认 `https://api.minimaxi.com/anthropic`。检查保存后的模型大小写和版本，先用模型原名验证。兼容中转如果另有前缀，在账号级处理，便于保持用户端公开名一致。

## 保存后逐项验证

在[渠道管理](/admin/channels)选实际厂商，将刚才的分组关联到渠道。输入模型全名并回车，核对定价单位和计费基准。先关闭「限制模型」，分别发送你对外提供的请求。将成功的端点、模型和用量记录下来，再决定是否开放其他模型。

额度一栏显示「无公开额度接口」时，回到供应商侧核对实际剩余额度。不要把读不到余额等同于余额为零。
