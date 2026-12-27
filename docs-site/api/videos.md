# 视频生成

视频生成分三步。先提交任务，再按原任务号查询，最后下载。需要上传素材时请看[参考图片和视频直链](#references)。要分析已有视频请用[视频理解](/api/video-input)。

<ol class="steps">
  <li><strong>POST 提交</strong><br>保存返回的 id</li>
  <li><strong>GET 查询</strong><br>queued / in_progress</li>
  <li><strong>完成后下载</strong><br>completed → content</li>
</ol>

常见来源为 Grok 或多模态分组。组合组能否使用取决于实际路由和任务归属。平台或来源不支持时会返回 404。方舟原生客户端另见 [Seedance 任务协议](/api/ark)。

管理员可查看 [Grok 媒体资格](/admin/providers/grok#文本成功-媒体仍失败)和[多模态视频价格配置](/admin/providers/media)。

## 提交任务

<Endpoint method="POST" path="/v1/videos/generations" />

```bash
curl -sS "https://api.example.com/v1/videos/generations" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-video-model",
    "prompt": "镜头缓缓靠近海边灯塔",
    "duration": 8,
    "resolution": "720p",
    "aspect_ratio": "16:9"
  }'
```

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `model` | string | 必填。视频模型 ID |
| `prompt` | string | 必填。画面描述 |
| `duration` | integer | 时长，单位秒。可选范围取决于模型 |
| `resolution` | string | 分辨率，例如 `480p`、`720p`、`1080p` |
| `aspect_ratio` | string | 画面比例，例如 `16:9` |
| `images` | array | 可选。图生视频的参考图 URL |

响应中的 `id` 是任务号，请原样保存。余额计费时，回执里的 `cost` 是冻结金额，任务完成后的 `cost` 是实际结算金额，单位见 `currency`。

::: warning 不要重复提交
网络中断后用已保存的任务号继续查询。重新 POST 会创建并计费另一个任务。
:::

## 第三方视频供应商

<Endpoint method="POST" path="/v1/videos" />

这个 JSON 入口优先选择 **第三方视频供应商**。首次没有可调度的第三方账号时，可把相同请求转给[方舟 Seedance](/api/ark)。两个方向都沿用 Videos 的任务号、状态和下载方式。`/v1/videos/generations` 继续按原分组和模型配置选账号。

```bash
curl -sS "https://api.example.com/v1/videos" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-video-model",
    "prompt": "镜头从海面向上移动",
    "aspect_ratio": "16:9",
    "seconds": "8",
    "resolution": "720p"
  }'
```

时长选用 `seconds` 或 `duration` 其中之一，按模型要求填写，通用第三方型号默认最长 30 秒，渠道明确配置并且模型支持时最长 45 秒。可传 `images`、`videos`、`audios` 公网链接数组。也支持 `reference_image_urls`、`reference_videos`、`reference_audios`。可选 `stream:true` 从 SSE 事件中读取同一个任务号。

可在媒体工坊选择分组和视频模型，查看素材数量、提示词和时长限制及管理员公开的说明。网关还会校验 API 请求。[渠道视频模型规则](/admin/channels#video-rules)可以进一步限制附件来源、允许的格式、各类数量、生成时长、分辨率和画幅。第三方视频供应商只接受公网直链，每个链接计为一个素材。网关检查可识别的文件后缀，远端文件的实际格式、大小和编码由供应商检查。

转给方舟时，`size` 会拆成分辨率和画幅，例如 `1280x720` 对应 `720p`、`16:9`。`images` 和 `reference_image_urls` 作为参考图。指定单张首帧用 `first_frame`，不要同时传其他素材。参考视频和音频用 HTTPS。方舟不支持此入口的 `quality`、`client_request_id` 和 `Idempotency-Key`，提供这些参数时会返回字段错误。

如果上游查询暂时没有结果或尚未返回成片地址，网关会继续显示 `in_progress`。完成后请向网关请求 `/content`，用创建时的 Key 直接读取视频字节。支持单段 `Range` 和最多 256 MiB 的视频，网关不会把上游签名地址发给调用方。

## 图生视频与参考素材 {#references}

如果素材只有本地文件，推荐使用 [file.sang.pub 图片和视频图床](https://file.sang.pub/)。仅上传允许公开的素材，复制能在无痕窗口直接访问原文件的 HTTPS 地址。文件大小、分辨率和时长还须符合模型要求。媒体工坊可直接选取的本地参考素材最多 20 MiB/个、总计 32 MiB，允许的扩展名/MIME 和数量由所选模型限制。详细步骤见[图床使用与直链检查](/guide/studio#links)。

<DocShot name="add-link" width="1270" height="162" caption="工坊使用的「图片」直链对应 API 的 images 数组。不要直接填写图床首页、Markdown 语法或带登录验证的分享页。" />

在本地终端[设置环境变量](/guide/quickstart)，把示例的模型和图片地址换成自己的，提交以下请求会创建一笔任务。

```bash
curl -sS "$SUB2API_BASE_URL/v1/videos" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model":"your-video-model",
    "prompt":"保持原图构图，镜头慢慢向前，海浪拍打礁石。",
    "images":["https://media.example.com/lighthouse.png"],
    "aspect_ratio":"16:9",
    "duration":6,
    "resolution":"720p"
  }'
```

- 参考视频用 `videos`，例如 `["https://media.example.com/clip.mp4"]`。音频用 `audios`。按所选型号添加。同一类素材只用一套字段名，避免发送重复内容。带 `nv` 的型号不允许参考视频，`2img` 要求至少两张图。
- 如果上游提供独立的业务编号，可按通道约定设置 `client_request_id`（最多 191 字符）。重复时可能返回 409。若响应提供本站原任务的 `Location`，核对归属后继续查询。业务编号不能保证跨账号去重。
- 通用 `/v1/videos/generations` 转到方舟时，一张 `images` 可作首帧，两张按首尾帧处理。只作风格参考可明确用 `reference_images`。这些规则不能套给所有第三方供应商。

## 查询任务

<Endpoint method="GET" path="/v1/videos/{request_id}" />

先把 `TASK_ID` 设为创建响应中的完整 `id`，查询和下载都用这个值。

```bash
curl -sS "https://api.example.com/v1/videos/$TASK_ID" \
  -H "Authorization: Bearer $SUB2API_API_KEY"
```

| `status` | 含义 |
| --- | --- |
| `queued` | 排队中 |
| `in_progress` | 生成中 |
| `completed` | 已完成，可以下载 |
| `failed` | 失败。上游取消或过期的任务也归为此状态 |

```json
{
  "id": "example-task",
  "status": "completed",
  "progress": 100,
  "seconds": 8,
  "url": "/v1/videos/example-task/content"
}
```

建议每 5 秒查询一次，并设置总超时。超时后保存任务号，之后可以继续查询。查询必须使用提交任务的同一把 Key。

## 下载成片

<Endpoint method="GET" path="/v1/videos/{request_id}/content" />

任务完成后调用。网关核对任务归属后返回视频内容，或以 302 跳转到带签名的下载地址。

```bash
curl -sS -L "https://api.example.com/v1/videos/$TASK_ID/content" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -o video.mp4
```

::: tip 避免把 Key 发给第三方
`curl -L` 在跳转到其他域名时默认不会转发 `Authorization` 请求头。自己实现下载时请保持同样的行为：先取跳转地址，再用不带 Key 的请求下载。
:::

取片返回 `409 video_not_ready` 时先 GET 查看状态，只有排队中或处理中才继续轮询。用 `/v1/videos/generations` 提交给方舟的任务可用 `?response_format=url` 获取临时签名地址，下载时不带本站认证信息。用 `/v1/videos` 提交的任务始终通过本站认证端点读取视频字节。

## 编辑与延长

<Endpoint method="POST" path="/v1/videos/edits" />
<Endpoint method="POST" path="/v1/videos/extensions" />

对已有视频做编辑或延长。两者同样返回任务号，查询和下载方式与生成任务相同。可用的字段取决于上游模型。

## 常见问题

| 现象 | 处理 |
| --- | --- |
| `401` 或 `403` | 检查 Key、分组的媒体生成权限和账户余额 |
| 查询返回 `404` | 核对任务号，并确认使用的是提交任务的那把 Key |
| `503` 提示模型或分辨率缺少价格 | 请管理员为该模型和分辨率档位配置价格 |

更完整的调用脚本见仓库的[生图与视频 API 调用指南](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/MEDIA_API.md)。
