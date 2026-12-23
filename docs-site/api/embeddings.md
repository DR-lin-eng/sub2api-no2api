# Embeddings

<Endpoint method="POST" path="/v1/embeddings" />

OpenAI Embeddings 兼容接口，把文本转换为向量。

需要 OpenAI 分组或目标为 OpenAI 的组合路由，并有开放向量能力的上游 API Key 账号。其他平台可返回 404。核对[账号端点能力](/admin/providers/openai)。

<ol class="steps">
  <li><strong>准备文本</strong><br>为每条输入保留序号</li>
  <li><strong>向量化</strong><br>使用固定的模型和版本</li>
  <li><strong>保存结果</strong><br>按 index 与原文对应</li>
</ol>

## 请求

::: code-group

```bash [curl]
curl -sS "https://api.example.com/v1/embeddings" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-embedding-model",
    "input": "Sub2API 是一个 AI API 网关"
  }'
```

```python [Python]
import os
from openai import OpenAI

client = OpenAI(
    base_url="https://api.example.com/v1",
    api_key=os.environ["SUB2API_API_KEY"],
)

result = client.embeddings.create(
    model="your-embedding-model",
    input="Sub2API 是一个 AI API 网关",
)
print(len(result.data[0].embedding))
```

:::

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `model` | string | 必填。分组中可用的向量模型 ID |
| `input` | string 或 array | 必填。一段文本或文本数组 |

## 响应

```json
{
  "object": "list",
  "data": [{"object": "embedding", "index": 0, "embedding": [0.0123, -0.0456]}],
  "model": "your-embedding-model",
  "usage": {"prompt_tokens": 9, "total_tokens": 9}
}
```

## 批量输入与结果校验

把 `input` 换成 `["第一段","第二段"]` 即可一次提交两条文本。逐项检查 `data[].index`，按索引还原输入顺序，再记录实际向量长度。上面的两维数组仅展示结构。索引和查询要用相同模型与维度。更换映射目标前，先用少量语料检查维度和检索结果，再决定是否重建向量库。
