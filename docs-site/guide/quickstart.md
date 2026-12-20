# 快速开始

本页用三步发出第一个 Chat Completions 请求。需要一把可以调用聊天模型的站点密钥。仅有媒体或 TypeSafe 分组时，分别查看[图片与视频](/api/images)或[结构化判断](/api/decisions#systemone)。

## 1. 创建 API Key

登录你的 Sub2API 站点，按[创建密钥图解](/guide/keys)选择分组并设置限额。完整的 Key 请妥善保存，不要写进前端代码或提交到 Git。

<DocShot name="key-page" width="1760" height="373" caption="① 创建密钥　② 核对 API 端点　③ 已有密钥可点「使用密钥」生成客户端配置" />

## 2. 设置环境变量

在本地终端使用下列示例。将地址换成你信任的站点根地址，密钥使用站点签发的网关 Key。侧栏只需要地址，切勿填写密钥。

::: code-group

```bash [macOS / Linux]
export SUB2API_BASE_URL="https://api.example.com"
export SUB2API_API_KEY="sk-your-api-key"
```

```powershell [Windows PowerShell]
$env:SUB2API_BASE_URL="https://api.example.com"
$env:SUB2API_API_KEY="sk-your-api-key"
```

:::

## 3. 发送请求

先列出这把 Key 可用的模型，再选一个模型名填入请求。

```bash
curl -sS "$SUB2API_BASE_URL/v1/models" \
  -H "Authorization: Bearer $SUB2API_API_KEY"
```

下面的示例把 `your-model` 换成上一步返回的模型 ID。

::: code-group

```bash [curl]
curl -sS "$SUB2API_BASE_URL/v1/chat/completions" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-model",
    "messages": [{"role": "user", "content": "用一句话介绍你自己"}]
  }'
```

```python [Python]
import os
from openai import OpenAI

client = OpenAI(
    base_url=os.environ["SUB2API_BASE_URL"] + "/v1",
    api_key=os.environ["SUB2API_API_KEY"],
)

completion = client.chat.completions.create(
    model="your-model",
    messages=[{"role": "user", "content": "用一句话介绍你自己"}],
)
print(completion.choices[0].message.content)
```

```javascript [Node.js]
import OpenAI from 'openai'

const client = new OpenAI({
  baseURL: `${process.env.SUB2API_BASE_URL}/v1`,
  apiKey: process.env.SUB2API_API_KEY,
})

const completion = await client.chat.completions.create({
  model: 'your-model',
  messages: [{ role: 'user', content: '用一句话介绍你自己' }],
})
console.log(completion.choices[0].message.content)
```

:::

收到包含 `choices` 的 JSON 即表示调用成功。若返回错误，请对照[错误处理](/guide/errors)。

## 接下来

- 想用 Claude Code、Codex CLI 或 Gemini CLI：见[客户端接入](/clients/claude-code)。
- 使用 Cherry Studio、Chatbox 或编辑器插件，可查看[桌面客户端与 IDE 图解](/clients/tools)。
- 想用 Anthropic 或 Gemini 的官方 SDK：见[官方 SDK](/clients/sdks)。
- 想生成图片或视频：见[图片生成与编辑](/api/images)和[视频生成](/api/videos)。
