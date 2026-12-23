# 流式响应

常用文本生成端点可通过 Server-Sent Events（SSE）逐段返回。客户端按所用的**入站协议**解析。向量、System One 和独立 X Search 等接口使用各自的非流式格式。

<ol class="steps">
  <li><strong>收到响应头</strong><br>确认类型与状态</li>
  <li><strong>跳过心跳</strong><br>保留未完整的事件</li>
  <li><strong>合并增量</strong><br>按消息或工具索引组装</li>
  <li><strong>检查终态</strong><br>成功、失败或中途断开</li>
</ol>

## 开启方式

| 端点 | 开启方式 | 结束标志 |
| --- | --- | --- |
| `POST /v1/chat/completions` | 请求体 `"stream": true` | `data: [DONE]` |
| `POST /v1/responses` | 请求体 `"stream": true` | `response.completed` 事件 |
| `POST /v1/messages` | 请求体 `"stream": true` | `message_stop` 事件 |
| `POST /v1beta/models/{model}:streamGenerateContent` | 使用该动作，并加 `?alt=sse` | 查看最终候选、结束原因及错误，随后连接关闭 |
| `POST /v1beta/interactions` | 请求体 `"stream":true` | 核对交互完成或失败事件，见[续接说明](/api/gemini-context) |

## 示例

::: code-group

```bash [curl]
curl -sS -N "https://api.example.com/v1/chat/completions" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-model",
    "stream": true,
    "messages": [{"role": "user", "content": "写一首关于大海的短诗"}]
  }'
```

```python [Python]
import os
from openai import OpenAI

client = OpenAI(
    base_url="https://api.example.com/v1",
    api_key=os.environ["SUB2API_API_KEY"],
)

stream = client.chat.completions.create(
    model="your-model",
    stream=True,
    messages=[{"role": "user", "content": "写一首关于大海的短诗"}],
)
for chunk in stream:
    if chunk.choices and chunk.choices[0].delta.content:
        print(chunk.choices[0].delta.content, end="", flush=True)
```

:::

`curl` 需要 `-N` 关闭输出缓冲，才能逐块看到内容。

## 客户端注意事项

- **HTTP 200 不等于成功。** 流一旦开始，响应头已经以 200 发出，之后的失败会作为流内的错误事件到达。请同时处理 `error` 类事件。
- **反向代理要关闭缓冲。** 在网关前自建 Nginx 等代理时，需要关闭响应缓冲并调大读超时，否则内容会攒到最后一次性返回。
- **连接中断后先判断是否已有副作用。** 文本流不支持从原字节位置续传，重试前核对部分结果、工具是否已经执行和实际用量。
- **图片和视频端点的流式行为不同。** 详见[图片生成与编辑](/api/images#流式响应)和[视频生成](/api/videos)。

## 一段 Chat 流如何解析

```text
data: {"choices":[{"index":0,"delta":{"content":"海"}}]}

data: {"choices":[{"index":0,"delta":{"content":"浪"},"finish_reason":"stop"}]}

data: [DONE]
```

网络读取的一个分块可能只含半个 UTF-8 字符，也可能同时有多个事件。用支持 SSE 的解析器保留跨块状态，按空行切分事件，按顺序合并同一 `index` 的 `delta.content`。示例得到「海浪」。心跳没有正文，工具参数可能分多段出现。`response.failed` 和 `error` 应分支处理，不要在连接关闭时一律显示完成。

## WebSocket

`GET /v1/responses` 提供 Responses API 的 WebSocket 模式，供支持该传输方式的客户端（例如 Codex CLI）使用。普通集成使用 SSE 即可。
