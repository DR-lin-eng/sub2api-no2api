# Responses

<Endpoint method="POST" path="/v1/responses" />

OpenAI Responses 兼容接口，也是 Codex CLI 使用的接口。OpenAI 类分组直接转发，其他分组由网关转换协议。

多模态和 TypeSafe 分组不支持此端点，返回 404。接入兼容中转时，管理员请核对[文本端点能力](/admin/providers/openai)。

<ol class="steps">
  <li><strong>提交 input</strong><br>选择模型与可用工具</li>
  <li><strong>读取 output</strong><br>文本、推理或工具调用</li>
  <li><strong>续接或结束</strong><br>按类型处理，检查 status</li>
</ol>

## 请求

::: code-group

```bash [curl]
curl -sS "https://api.example.com/v1/responses" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-model",
    "input": "用三个要点解释什么是 API 网关"
  }'
```

```python [Python]
import os
from openai import OpenAI

client = OpenAI(
    base_url="https://api.example.com/v1",
    api_key=os.environ["SUB2API_API_KEY"],
)

response = client.responses.create(
    model="your-model",
    input="用三个要点解释什么是 API 网关",
)
print(response.output_text)
```

```javascript [Node.js]
import OpenAI from 'openai'

const client = new OpenAI({
  baseURL: 'https://api.example.com/v1',
  apiKey: process.env.SUB2API_API_KEY,
})

const response = await client.responses.create({
  model: 'your-model',
  input: '用三个要点解释什么是 API 网关',
})
console.log(response.output_text)
```

:::

## 常用参数

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `model` | string | 必填。[模型列表](/api/models)返回的模型 ID |
| `input` | string 或 array | 必填。文本，或由消息和多模态内容组成的数组 |
| `instructions` | string | 系统指令 |
| `stream` | boolean | 为 `true` 时以 SSE 返回，见[流式响应](/guide/streaming) |
| `tools` | array | 工具定义 |
| `reasoning` | object | 推理设置，例如 `{"effort": "medium"}` |

## 响应

```json
{
  "id": "resp_abc123",
  "object": "response",
  "status": "completed",
  "model": "your-model",
  "output": [
    {
      "type": "message",
      "role": "assistant",
      "content": [{"type": "output_text", "text": "1. 统一入口……"}]
    }
  ],
  "usage": {"input_tokens": 18, "output_tokens": 64, "total_tokens": 82}
}
```

## 计数与输出限制 {#input-tokens}

<Endpoint method="POST" path="/v1/responses/input_tokens" />

使用 OpenAI 兼容通道时，可以先检查输入长度。发送与生成请求一致的模型和输入，读取 `input_tokens`。网关会校验 Key、模型和计费资格，计数请求不走普通内容生成流程。自定义中转、Grok 及部分多协议账号可使用本地估算，计数成功不能证明上游支持原生计数。实际扣费以生成请求的用量为准。

```bash
curl -sS 'https://api.example.com/v1/responses/input_tokens' \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-model","input":"我们需要多少输入 Token？"}'
```

要限制普通生成的最大输出，用 `max_output_tokens`。工具调用时先看 `output[]` 中各项的类型，只有 `output_text` 才是可直接显示的回答。保留函数调用对应的 `call_id`。处理流式输出时等参数完整后再执行工具，避免按每段增量重复调用。

## 子路径与其他传输方式

- `POST /v1/responses/compact` 供支持上下文压缩的客户端和账号使用。先核对账号的 Compact 能力，保留压缩结果供客户端续接，不要将其当成普通回答。
- `POST /v1/responses/{subpath}` 只转发网关支持的子路径，其余返回 `404 Unsupported responses subpath`。
- `GET /v1/responses` 需升级为 WebSocket。组合组首轮按 `response.create` 的模型解析，只支持 OpenAI 或 Grok 目标。换平台或需要重新映射时重新建立连接。
- `/responses` 和 `/backend-api/codex/responses` 是同一处理逻辑的别名，供只能填写根地址的客户端使用。

工具接入另见 [Codex 独立搜索](/api/search)、[视频理解](/api/video-input) 和 [Codex 实时语音](/api/voice)。
