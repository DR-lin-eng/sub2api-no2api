# 搜索与检索

网关有两种独立搜索入口。Codex 使用 Alpha Search 命令，Grok 可以直接查 X 上的来源。若应用已经通过 [Responses](/api/responses) 传递工具，要先确认该上游支持的工具类型，无需为了同一问题再额外请求独立搜索。

<ol class="steps">
  <li><strong>确定分组</strong><br>OpenAI 或 Grok</li>
  <li><strong>选择请求体</strong><br>commands 或 query</li>
  <li><strong>读取结果</strong><br>原生输出或来源列表</li>
  <li><strong>核对用量</strong><br>搜索次数和模型费用</li>
</ol>

## Codex Alpha Search

<Endpoint method="POST" path="/v1/alpha/search" />

用于 OpenAI 分组，或解析到 OpenAI 的组合分组。需要可调度且支持此能力的账号。使用模型公开名，正文包含 `model`，将检索词放入 `commands.search_query`。下列示例均在本地终端运行，先[设置网关 Key](/guide/quickstart)。

```bash
curl -sS 'https://api.example.com/v1/alpha/search' \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "id": "example-search-01",
    "model": "your-model",
    "commands": {"search_query": [{"q": "海岸灯塔的透镜原理"}]}
  }'
```

读取此协议的 `output`，部分通道还可能返回 `encrypted_output` 等原生字段。不要按照 Chat 的 `choices` 或 X Search 的 `results` 处理。`id` 可用于关联会话，不能依靠它避免重复计费。客户端兼容入口还有 `/alpha/search` 和 `/backend-api/codex/alpha/search`。

## Grok X Search

<Endpoint method="POST" path="/v1/x_search" />

使用 Grok 分组 Key，别名为 `/x_search`。网关选择 Grok 文本模型，组装强制使用 X 搜索工具的非流式请求。用户给出检索词即可。

```bash
curl -sS 'https://api.example.com/v1/x_search' \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"query":"海洋观测站开放日","max_results":3}'
```

| 字段 | 说明 |
| --- | --- |
| `query` | 非空检索词。缺少或为空时也可用字符串 `input` |
| `max_results` | 结果上限，默认 5，非正数按默认处理，超过 20 按 20 处理 |
| `allowed_x_handles`、`excluded_x_handles` | 允许或排除的账号名称数组，按上游要求选择 |
| `from_date`、`to_date` | 可选日期范围，由实际工具处理 |
| `enable_image_understanding`、`enable_video_understanding` | 可选布尔值。先确认当前模型和账号允许相应能力 |

返回对象包含 `query`、`provider`、`max_results` 与 `results`。示例只说明字段结构。

```json
{
  "query": "海洋观测站开放日",
  "provider": "grok-native",
  "max_results": 3,
  "results": [{"url":"https://example.com/post/1","title":"开放日安排","snippet":"预约与参观安排"}]
}
```

按来源链接去重后可能少于上限，缺少有效来源时要能处理空结果。客户端只显示真实返回的引用，不从摘要猜测 URL。

## 有模型却搜不到

先看 `400` 是缺少 `model` 还是缺少 `query`。`404` 先核对 Key 平台和账号的端点能力。`429` 看限速和时间窗口，`502` 或 `503` 再查真实上游响应及候选账号。管理员在 **网关服务 → Web Search 模拟** 配置的搜索提供方和账号开关，属于另一种工具适配流程。搜索调用可能产生成本，请在[明细](/admin/usage)确认搜索分项与模型用量。
