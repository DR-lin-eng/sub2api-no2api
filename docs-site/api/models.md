# 模型列表

<Endpoint method="GET" path="/v1/models" />

返回当前 Key 经分组与渠道筛选后可见的模型。模型 ID 由站点管理员配置，不同站点、不同分组的结果不同，请以这个接口的返回为准。

<DocShot name="compare" width="1600" height="541" caption="网页中的模型广场可以横向比价。程序必须用当前密钥实际取回可见列表，再选择完整的模型 ID。" />

## 请求

```bash
curl -sS "https://api.example.com/v1/models" \
  -H "Authorization: Bearer $SUB2API_API_KEY"
```

## 响应

```json
{
  "object": "list",
  "data": [
    {"id": "your-model", "object": "model", "owned_by": "openai"}
  ]
}
```

每个条目至少包含 `id`。其余字段随分组平台变化，可能带有显示名称和能力信息。

## 查询单个模型

<Endpoint method="GET" path="/v1/models/{model}" />

返回列表中对应的完整条目。模型不存在或当前分组不可用时返回 404：

```json
{
  "error": {
    "type": "invalid_request_error",
    "code": "model_not_found",
    "param": "model",
    "message": "Model \"foo\" does not exist or is not available for this group"
  }
}
```

## Gemini 格式

<Endpoint method="GET" path="/v1beta/models" />

Gemini 客户端使用这组路径，返回 Gemini API 的模型列表结构，顶层字段为 `models`。单个模型用 `GET /v1beta/models/{model}` 查询。

```bash
curl -sS "https://api.example.com/v1beta/models" \
  -H "x-goog-api-key: $SUB2API_API_KEY"
```

## Codex 模型目录 {#codex}

```bash
curl -sS 'https://api.example.com/v1/models?format=codex' \
  -H "Authorization: Bearer $SUB2API_API_KEY"
```

需要 Codex 格式时显式设置 `format=codex`。专用客户端也可请求 `GET /backend-api/codex/models`。该目录使用客户端的模型描述结构，不能直接按普通列表的 `data[].id` 处理。固定目录、渠道限制与账号能力快照都会影响结果。遇到名称不一致时，用同一把 Key 对照普通列表、Codex 目录和一次实际 [Responses 调用](/api/responses)。

## 模型别名

管理员可以通过[渠道映射](/admin/channels)配置对外别名。[组合分组](/admin/composite)还会根据模型名和端点选择平台。配置映射不会自动创建完整的模型目录条目。

列表表示当前可见范围。分组允许清单和渠道模型限制都可能裁剪目录，实际请求还要检查账号能力、额度和调度状态。如果列表为空或显示了模型却不能使用，请按[网关排查步骤](/admin/troubleshooting)核对。
