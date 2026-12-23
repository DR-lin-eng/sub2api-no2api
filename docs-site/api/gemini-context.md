# Gemini Interactions 与上下文缓存

**续接上轮交互** 使用 `previous_interaction_id`。**让多个请求复用一段固定资料** 使用 `cachedContents`。两者有不同的标识和生命周期。基础的 `generateContent` 和 `countTokens` 见 [Gemini 原生接口](/api/gemini)。

<ol class="steps">
  <li><strong>连续问答</strong><br>发送 input</li>
  <li><strong>保存交互 ID</strong><br>成功后下一轮续接</li>
</ol>
<ol class="steps">
  <li><strong>重复资料</strong><br>创建缓存，记录 name</li>
  <li><strong>多次引用</strong><br>同一把 Key 和模型</li>
  <li><strong>结束复用</strong><br>删除或等到过期</li>
</ol>

## 发送和续接互动会话

<Endpoint method="POST" path="/v1beta/interactions" />

使用支持此协议的 Gemini AI Studio 或 Vertex 账号。Code Assist 项目 OAuth 不参与该入口。先[准备环境变量](/guide/quickstart)，将下列 `your-model` 换成当前组的可用模型，在本地终端发起首轮。

```bash
curl -sS 'https://api.example.com/v1beta/interactions' \
  -H "x-goog-api-key: $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-model","input":"列出三种海浪观测方法","stream":false}'
```

确认首轮成功后，保留原生响应中的交互 ID。用同一把 Key 发起第二轮，将 `int_example` 替换成真实 ID。流式用 `curl -N` 读取事件，`stream` 必须是 JSON 布尔值，不可传字符串 `"true"`。

```bash
curl -sS -N 'https://api.example.com/v1beta/interactions' \
  -H "x-goog-api-key: $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model":"your-model",
    "previous_interaction_id":"int_example",
    "input":"把第二种方法改写成三步操作",
    "stream":true
  }'
```

网关在成功后按 Key 隔离续接关联。请根据最终完成事件确认结果，再保存新的 ID。流内失败不更新续接关联。模型白名单、图像权限、额度和审核仍逐次检查。未出现完成事件时，先核对原请求结果，不要把中途出现的 ID 当作成功结果。

## 创建显式缓存 {#create}

<Endpoint method="POST" path="/v1beta/cachedContents" />

默认关闭。管理员在部署配置 `gateway.gemini_cached_content.enabled` 启用并确认[账号支持](/admin/providers/google#gemini)后使用。AI Studio API Key、Vertex 服务账号以及显式允许缓存的第三方 Gemini Key 分别受上游能力限制。

<DocShot name="gemini" width="951" height="915" caption="Gemini 账号编辑区域中的显式上下文缓存选项。第三方服务必须实际支持这套端点。" />

用可复用且有权提供给模型的材料替换下列短文本。上游可能要求最低输入长度。创建时模型可写成 `models/your-model`，`ttl` 使用字符串秒数；也可用未来的 `expireTime`，二选一。

```bash
curl -sS 'https://api.example.com/v1beta/cachedContents' \
  -H "x-goog-api-key: $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model":"models/your-model",
    "displayName":"manual-demo",
    "contents":[{"role":"user","parts":[{"text":"在此放入需要反复引用的长文档"}]}],
    "ttl":"3600s"
  }'
```

保存返回的 `name`（形如 `cachedContents/…`）、`model`、`expireTime` 与 `usageMetadata.totalTokenCount`。省略 TTL 时通常取一小时，受站点和账号上限影响。站点默认最大 86,400 秒，每把 Key 最多 100 条未过期缓存，管理员可调整。

## 在生成请求里引用

复制上一步的**完整 name** 到 `cachedContent`。路径使用同一模型。示例中的 `example-id` 仅为占位，不能直接使用。不要写成 `cached_content` 或在嵌套请求中提供相互冲突的引用。

```bash
curl -sS 'https://api.example.com/v1beta/models/your-model:generateContent' \
  -H "x-goog-api-key: $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "cachedContent":"cachedContents/example-id",
    "contents":[{"role":"user","parts":[{"text":"请概括文档的第二节"}]}]
  }'
```

引用绑定原用户、Key、组和持有缓存的上游账号。该账号不可用时不能随意改到另一个账号。查看上游是否回报 `cachedContentTokenCount`，并按实际缓存读写费用核算。

## 列表、延长及删除 {#manage}

| 操作 | 路径 | 要点 |
| --- | --- | --- |
| GET | `/v1beta/cachedContents` | 可用 `pageSize` 和 `pageToken`，下一页读 `nextPageToken`，空列表可能省略 `cachedContents` |
| GET | `/v1beta/cachedContents/{cacheID}` | 使用原 Key 读取过期时间和元数据 |
| PATCH | `/v1beta/cachedContents/{cacheID}?updateMask=ttl` | 正文例如 `{"ttl":"7200s"}`。只能改过期时间，不能改模型或材料 |
| DELETE | `/v1beta/cachedContents/{cacheID}` | 删除确实不用的缓存。成功返回空 JSON 对象 |

路径里的 `{cacheID}` 只取 `name` 在 `cachedContents/` 后面的部分。创建会产生缓存写入费用。若开启 `storage_billing_enabled`，有相应价格的模型还预收存储费，延长只计算新增时长，缩短或提前删除不退还已收费用。

**常见错误**　404 先查功能是否启用，403 检查缓存是否仍属于当前 Key，409 表示操作冲突，429 检查未过期缓存数量和常规限流，503 检查原持有账号是否可用。
