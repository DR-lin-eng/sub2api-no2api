# 视频理解与文件管理

想让模型分析**已有视频**，用 [Responses](/api/responses) 的 `video_read`。想让模型根据参考图或视频**制作新片**，用[图生视频](/guide/studio#links)。两种任务的输入不能互换。

| 选择 | 谁读取原片 | 传给模型请求的引用 | 支持方式 |
| --- | --- | --- | --- |
| 客户端读取 | 你的应用 | 应用自己的 `video_id` | HTTP JSON 或 SSE，应用处理工具循环 |
| 服务端读取 | 网关暂存，上游按协议处理 | 本站上传得到的 `file_id` | HTTP 非流式，单个 MP4 |
| 制作新视频 | 视频生成服务 | 按该协议提供参考素材 | 生成后按任务 ID 查询 |

## 客户端读取，不暂存原片

需要原生 Responses 且具备所选模型和工具能力的 OpenAI API Key 账号。将以下 JSON 作为 `POST /v1/responses` 正文，`clip-01` 是本地应用用来查找自己视频的标识。网关不会用它下载视频，模型只会得到调用方后续提交的帧和音频。

```json
{
  "model":"gpt-6.3-astra",
  "store":false,
  "include":["reasoning.encrypted_content"],
  "tools":[{"type":"video_read","execution":"client"}],
  "input":[{"role":"user","content":[
    {"type":"input_video_reference","execution":"client","video_id":"clip-01"},
    {"type":"input_text","text":"标出画面从远景切到近景的时间点。"}
  ]}]
}
```

<ol class="steps">
  <li><strong>发起分析</strong><br>本地 ID 和问题</li>
  <li><strong>收齐本轮输出</strong><br>区分元数据与读取请求</li>
  <li><strong>返回工具结果</strong><br>原 call_id 和所需帧</li>
  <li><strong>继续或结束</strong><br>得到答案，或处理下一轮</li>
</ol>

1. 使用自己有权读取的文件。模型询问元数据时，返回对应 `call_id` 的 `video_metadata_call_output`，附时长、尺寸、帧率与音频情况。
2. 收到 `video_read_call` 时按指定区间、裁剪和帧率提取内容。通过对应的 `video_read_call_output` 返回内嵌图像及音频，保留时间戳顺序和要求的压缩设置。每次请求连同历史最多 64 帧 JPEG 或 PNG。
3. 保留本轮完整 `output`，按顺序把它和工具结果加入下一轮 `input`。不传 `previous_response_id`。每轮都可能计费，设置总轮数、字节和时间预算。若使用流式，先收齐一轮再执行工具。

## 兼容服务端读取

管理员需允许暂存并为相应通道开启读取桥接。以下示例在含 `clip.mp4` 的本地目录执行，需 Bash、curl 和 jq，先[设置两个环境变量](/guide/quickstart)。上传时使用的原始文件会暂存在该进程内，推理时可能发往选中的上游，请先核实素材授权和处理范围。

<Endpoint method="POST" path="/v1/files" />

```bash
FILE_ID=$(curl -fsS "$SUB2API_BASE_URL/v1/files" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -F 'purpose=user_data' -F 'file=@clip.mp4;type=video/mp4' | jq -er '.id')
```

上传成功后取返回的 `id`，作为下一个请求的 `file_id`。如果上传失败或变量为空，暂停后续请求，先排查上传问题。工具和引用的 `execution` **都改为 server**，不要混入 `video_id`、后台任务、其他工具或历史续接。

```bash
jq -n --arg file "$FILE_ID" '{
  model:"gpt-6.3-astra",stream:false,
  tools:[{type:"video_read",execution:"server"}],
  input:[{role:"user",content:[
    {type:"input_video_reference",execution:"server",file_id:$file},
    {type:"input_text",text:"概括画面的变化"}
  ]}]
}' | curl -sS "$SUB2API_BASE_URL/v1/responses" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' --data-binary @-
```

<Endpoint method="DELETE" path="/v1/files/{file_id}" />

无论推理成功还是失败，结束使用后都用原 Key 删除本站暂存。应用代码应把这一步放在清理逻辑里。`deleted: true` 说明本机文件已删除，不证明其他服务的副本同步删除。

```bash
curl -fsS -X DELETE "$SUB2API_BASE_URL/v1/files/$FILE_ID" \
  -H "Authorization: Bearer $SUB2API_API_KEY"
```

### 限制与排查

单文件 32 MiB，单用户累计 64 MiB、最多 64 份，每实例暂存预算 128 MiB，默认 15 分钟过期。上传、推理、删除需要**同一用户、Key 和实例**。重启或蓝绿切换可能丢失本机文件。部署禁用暂存时，客户端读取仍可用。

- `404 Files API is not enabled`　核对部署、组和账号开关。直接配置的 API Key 中继还需逐账号明确启用，仅开启全局或渠道不够。
- `file_not_found`　先查归属、上传节点和有效期。`/files` 和 `/files/{file_id}` 为根路径别名。
- `422`　可能没有支持视频工具的账号，先核对工作区资格。上传到上游后失败不会任意换号重放，已发生的用量仍可能结算。详见[视频理解与部署约束](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/VIDEO_UNDERSTANDING.md)。
