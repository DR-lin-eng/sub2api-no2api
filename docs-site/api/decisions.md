# 决策与分类

这两个端点都接收 JSON，但参数结构不同。选择与分组匹配的一个示例，用[网关 API Key](/guide/keys)调用。

## OpenAI Decisions

<Endpoint method="POST" path="/v1/decisions" />

需要支持 Decisions 的 OpenAI API Key 账号。管理员应在[账号端点能力](/admin/providers/openai)中确认该项。也可用 `/decisions` 别名。下面的问题要求把一条反馈分到对应部门，请替换为站点开放的模型。

```bash
curl -sS "https://api.example.com/v1/decisions" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-model",
    "input": "我收到两笔相同的扣款通知。",
    "questions": [{
      "type": "choice",
      "name": "department",
      "instructions": "选择处理部门",
      "choices": [{"value":"billing"},{"value":"support"}]
    }]
  }'
```

从 `answers` 中按问题名称和类型解析结果。返回的 `usage` 可能包含输入用量。例如下面是一条示意响应。

```json
{"answers":[{"type":"choice","name":"department","choice":"billing"}],"usage":{"input_tokens":17}}
```

## TypeSafe SystemOne {#systemone}

<Endpoint method="POST" path="/v1/systemone" />

使用 [TypeSafe / Jev](/admin/providers/typesafe) 分组或兼容的组合分组。本版要求 `model` 为 `jev-latest`。`state` 可以是字符串、对象或数组，`questions` 必须是非空对象。请求不支持流式。

```bash
curl -sS "https://api.example.com/v1/systemone" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model":"jev-latest",
    "state":"我收到两笔相同的扣款通知。",
    "questions":{"billing":{"type":"noul","instructions":"是否涉及账单？"}},
    "stream":false
  }'
```

返回的是该协议的原生 JSON。不要按 Chat 的 `choices` 读取。若返回 400，优先检查固定模型名、字段大小写、问题对象和 `stream`。若返回 404，先确认分组平台。
