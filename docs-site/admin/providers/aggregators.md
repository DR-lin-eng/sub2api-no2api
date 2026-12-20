# OpenCode、Command Code 与 Cline

这些接入平台会根据**模型名**决定出站协议。即便两个客户端都调用本站的 `/v1/responses`，转给供应商的端点也可能不同。先选对应平台分组，再在「添加账号」选同名厂商。

## OpenCode Go 与 Zen {#opencode}

<DocShot name="opencode" width="951" height="1094" narrow caption="先选 Go 或 Zen，逐项核对协议端点，再向下检查模型协议分流的匹配顺序。" />

| 套餐 | Chat / Responses | Anthropic Messages |
| --- | --- | --- |
| Go 订阅 | `https://opencode.ai/zen/go/v1` | `https://opencode.ai/zen/go` |
| Zen 按量付费 | `https://opencode.ai/zen/v1` | `https://opencode.ai/zen` |

1. 选择购买的套餐，核对三栏地址。切换套餐后检查手改过的端点和规则。需要回到预置规则时先记录原值，再点 **恢复默认**。
2. **模型协议分流**按从上到下的顺序匹配。可写精确 ID 或末尾星号。未命中时使用 Chat Completions。
3. 例如本版 Zen 默认把 `qwen3.8-max` 送往 Chat，再让 `qwen*` 走 Messages。把宽规则放到上面会改变这条特例。Go 与 Zen 的规则有差异，不能只替换地址。
4. 填入平台 Key，关联同平台分组。按实际提供的模型核对账号白名单、渠道映射和计费。每种用到的协议各选一个模型验收。

## Command Code {#command}

<DocShot name="command" width="951" height="709" narrow caption="选择 Command Code 后核对 provider/v1 地址和表单中的模型分流说明。" />

使用 **Command Code** 签发的 API Key。本版 Chat 和 Responses 基址为 `https://api.commandcode.ai/provider/v1`。按下表核对账号实际使用的模型 ID。

| 名称示例 | 默认出口 |
| --- | --- |
| `claude-*` 或 `anthropic/claude-*` | Anthropic Messages |
| `gpt-*` 或 `openai/gpt-*` | Responses |
| 其他，例如 `deepseek/deepseek-v4-flash` | Chat Completions |

如果只验证过一个模型，不能据此判断另外两个端点可用。使用自定义中转时，连接、模型列表和余额查询可能有不同的支持范围。该平台不会拿自定义中转 Key 去官方地址查积分。

## Cline {#cline}

<DocShot name="cline" width="951" height="648" narrow caption="Cline 的内置目录包含带厂商前缀和 cline-pass 前缀的模型，填写时要保留完整 ID。" />

1. 选择 **Cline**，默认基址 `https://api.cline.bot/api/v1`，填写 Cline Key。通用凭证提示中出现 Claude 字样时仍以当前厂商为准。
2. 核对上游模型 ID。界面区分 `cline-pass/*` 订阅模型和其他按积分使用的付费模型，给用户设置别名前先确认实际目标。
3. 出口固定走 Chat Completions。用[聊天请求](/api/chat-completions)验收，再按客户端需要测试兼容转换。添加一条 Responses 规则不会让 Cline 提供原生 Responses。

## 排查某一类模型失败

记录客户端模型名、渠道映射目标和账号实际转发的 ID，再与对应平台的分流规则逐一比对。看到 404 时先检查协议地址和模型前缀。若所有模型都认证失败，先检查套餐和 Key 的对应关系。若只有别名被拒绝，检查[限制模型与查价名称](/admin/channels)。
