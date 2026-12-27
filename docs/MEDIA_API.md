# 生图与视频 API 调用指南

本文使用 Sub2API 的多模态分组，适用于火山方舟和 BytePlus ModelArk。客户端只需网关地址、网关 API Key 和分组公开的模型名。图片结果可以返回 URL 或 Base64，视频生成先返回任务号，再按任务号查询和下载。第三方视频供应商的直连格式与代理下载见[下方示例](#第三方视频供应商)。

**准备环境。** 示例使用 Bash、curl 7.82+ 和 jq。将下列值替换为你的站点、Key 和公开模型名。网关地址写到站点根路径，后面的命令已包含 `/v1`。管理员需为分组开通媒体生成权限并绑定账号。已识别的原生 Seedance 型号和第三方视频供应商的同名型号默认使用人民币价，支持切换为美元。其他模型需单独配置价格。[账号与价格配置说明](CUSTOM_MODELS_AND_MEDIA.md#多模态账号与火山方舟)

```bash
export SUB2API_BASE_URL='https://gateway.example.com'
export SUB2API_API_KEY='your-gateway-api-key'
export MEDIA_IMAGE_MODEL='my-image'
export MEDIA_VIDEO_MODEL='doubao-seedance-2-6-261215'

curl -fsS -H "Authorization: Bearer $SUB2API_API_KEY" \
  "$SUB2API_BASE_URL/v1/models" | jq -er '.data[].id'
```

从返回的模型中选择分组已启用的图片和视频模型。示例使用火山方舟的 Seedance 2.6，BytePlus 用户可以改用 `dreamina-seedance-2-6-261215` 或管理员配置的公开别名。提交、查询、取消和下载都使用同一把网关 Key。

**生成图片。** 调用 `POST /v1/images/generations`，从 `data[0].url` 读取图片地址。方舟通道单次请求支持 `n=1`，`size` 需符合目标模型规格。示例使用 2048 × 2048。

```bash
jq -n --arg model "$MEDIA_IMAGE_MODEL" \
  '{model:$model,prompt:"清晨的海边灯塔，水彩风格",size:"2048x2048",n:1,response_format:"url"}' |
  curl --fail-with-body -sS -H "Authorization: Bearer $SUB2API_API_KEY" \
    --json @- "$SUB2API_BASE_URL/v1/images/generations" |
  jq -er 'if .error then error(.error.message) else .data[0].url end'
```

**用参考图编辑。** 将本地 PNG 保存为 `reference.png`，通过 `POST /v1/images/edits` 发送 multipart 表单。让 curl 自动生成表单边界。也可以发 JSON，把参考图 URL 或 `data:image/...;base64,...` 放在 `image` 字段。方舟编辑至少需要一张参考图，遮罩编辑需要支持 `mask` 的其他通道。

```bash
curl --fail-with-body -sS -H "Authorization: Bearer $SUB2API_API_KEY" \
  --form-string "model=$MEDIA_IMAGE_MODEL" \
  --form-string 'prompt=保留灯塔构图，把天空改为日落' \
  --form-string 'size=2048x2048' --form-string 'response_format=b64_json' \
  -F 'image=@reference.png;type=image/png' "$SUB2API_BASE_URL/v1/images/edits" \
  -o edited.json &&
python3 - <<'PY'
import base64, json
from pathlib import Path

result = json.loads(Path("edited.json").read_bytes())
if result.get("error"):
    raise SystemExit(result["error"]["message"])
image = base64.b64decode(result["data"][0]["b64_json"], validate=True)
if not image:
    raise SystemExit("图片内容为空")
Path("edited-image").write_bytes(image)
PY
```

该示例用 Python 3 将 Base64 还原为文件 `edited-image`。输出图片的实际格式由模型决定。

**接收流式响应。** 在生成请求中加 `"stream":true`，用 `curl -N` 关闭客户端输出缓冲。下例显示方舟图片的 SSE 数据。

```bash
jq -n --arg model "$MEDIA_IMAGE_MODEL" \
  '{model:$model,prompt:"海边灯塔",size:"2048x2048",response_format:"url",stream:true}' |
  curl --fail-with-body -sS -N -H "Authorization: Bearer $SUB2API_API_KEY" \
    --json @- "$SUB2API_BASE_URL/v1/images/generations"
```

```text
data: {}

data: {"created":1700000000,"data":[{"url":"https://cdn.example.com/image.png"}]}

data: [DONE]

```

SSE 客户端以空行分隔事件，忽略 `data: {}` 心跳，从结果事件取图，遇到 `[DONE]` 结束。兼容中转也可能逐帧返回上游图片事件。方舟在完整结果及用量到齐后发送图片。非流式默认每 15 秒刷新一个换行，读取完整响应后按一个 JSON 对象解析。流式默认立即发送首拍，随后每 10 秒保活。**首拍会提交 HTTP 200**，所以还要检查 JSON 的 `error`，或 SSE 的 `upstream_error`、`proxy_error`、`error` 事件及其数据。连接在收到结果前中断时，结果仍未确认。

**提交视频。** 使用 `POST /v1/videos/generations`。下例生成 8 秒、720p 的视频，并保存网关返回的任务号。若设置 `stream:true`，从 SSE 数据事件读取同一份任务回执。`[DONE]` 表示提交响应结束，成片状态仍需查询。

```bash
MEDIA_TASK_ID=$(
  jq -n --arg model "$MEDIA_VIDEO_MODEL" \
    '{model:$model,prompt:"镜头缓缓靠近海边灯塔",duration:8,resolution:"720p",aspect_ratio:"16:9"}' |
    curl --fail-with-body -sS -H "Authorization: Bearer $SUB2API_API_KEY" \
      --json @- "$SUB2API_BASE_URL/v1/videos/generations" |
    jq -er 'if .error then error(.error.message) else .id end'
)
```

将 `MEDIA_TASK_ID` 原样保存。已识别的 Seedance 2.0 系列支持 4–15 秒，2.5 和 2.6 支持 4–30 秒。省略时长时网关发送 8 秒，`duration:-1` 由模型决定时长。分辨率默认 `720p`，按次计费需显式提供档位。可选档位与[价格表](CUSTOM_MODELS_AND_MEDIA.md#seedance-价格和币种)一致，4K 使用 `"resolution":"4k"`。余额模式下兼容接口回执中的 `cost` 表示冻结金额，完成后的 `cost` 表示实际结算金额，单位见 `currency`。自动时长、参考视频会提高预留，完成后退还差额。

**参考素材。** 向上面的请求加入 `images` 数组，一张图片作为首帧，两张依次作为首帧和尾帧。2.5、2.6 的首尾帧模式使用 `adaptive` 比例。多于两张或与视频、音频组合时，图片作为参考图。可用 `reference_images` 明确指定单张或多张参考图。图片支持 URL 或图片 data URL。参考视频使用 HTTPS 地址，音频支持 HTTPS 或 WAV、MP3 的 data URL。使用有权提供给该供应商的素材。下例展示完整的多模态请求体。

```json
{
  "model": "dreamina-seedance-2-0-260128",
  "prompt": "沿参考视频的运镜方式拍摄灯塔，使用参考图片的色调",
  "reference_images": ["https://media.example.com/palette.jpg"],
  "videos": ["https://media.example.com/motion.mp4"],
  "audios": ["https://media.example.com/waves.wav"],
  "duration": 6,
  "resolution": "720p",
  "generate_audio": true,
  "watermark": false
}
```

**查询任务。** 按下面的命令查询一次。状态为 `queued` 或 `in_progress` 时，稍后用相同的任务号和 Key 再查。收到 `completed` 后即可下载；`failed` 是终态，可从返回体读取错误详情。方舟取消或过期的任务也映射为 `failed`。网络中断后可用已保存的任务号续查，重新 POST 会创建另一份任务。

```bash
curl --fail-with-body -sS -H "Authorization: Bearer $SUB2API_API_KEY" \
  "$SUB2API_BASE_URL/v1/videos/$MEDIA_TASK_ID" |
  jq '{id,status,progress,seconds,url,cost,currency,error}'
```

完成后的典型字段如下，`url` 是网关内的相对路径。程序可以给轮询设置 5 秒间隔和总超时，超时后保存任务号供下次恢复。

```json
{"id":"example-task","status":"completed","progress":100,"seconds":8,"url":"/v1/videos/example-task/content"}
```

**下载成片。** 方舟的 `/content` 在核对任务归属、完成结算后返回 302。先向网关取签名地址，再用独立请求下载。这样站点 Key 只发给网关，签名地址本身足以读取文件。

```bash
MEDIA_DOWNLOAD_URL=$(curl -fsS -o /dev/null -w '%{redirect_url}' \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  "$SUB2API_BASE_URL/v1/videos/$MEDIA_TASK_ID/content") &&
  test -n "$MEDIA_DOWNLOAD_URL" &&
  curl -fsS --proto '=https' "$MEDIA_DOWNLOAD_URL" -o video.mp4
```

浏览器客户端可以使用 `GET /v1/videos/{id}/content?response_format=url`，方舟任务成功并结算后返回 `200` 和 `{"url":"https://…"}`，未完成时仍返回 `409`。下载时不带本站 Cookie、授权头或媒体工坊会话头。签名地址会过期，下载中断时使用原任务号再次取片即可，无需重新生成。

## 第三方视频供应商

视频请求会按当前渠道、平台和公开模型名执行[视频模型规则](CUSTOM_MODELS_AND_MEDIA.md#渠道视频模型规则)。请按所选模型的要求提供素材类别、数量、格式、提示词、时长、分辨率和画幅。通用第三方型号默认最多 30 秒，在渠道明确配置且型号支持时最多 45 秒。查询和取片仍使用原任务号。

第三方视频的参考图片、视频和音频需要公网直链。推荐图床 [file.sang.pub](https://file.sang.pub/)，仅上传允许公开的素材。复制文件本身的 HTTPS 地址，确认无需登录即可访问，再填入 `images` 或 `videos` 数组。见[图片上传、验链和工坊操作图解](../docs-site/guide/studio.md#links)。

`POST /v1/videos` 优先使用第三方视频供应商。分组内只有方舟账号能调度该模型时，客户端可用同一格式提交、查询和下载。通用入口 `POST /v1/videos/generations` 保持原有调度方式。详见[供应商优先级与升级说明](CUSTOM_MODELS_AND_MEDIA.md#方舟与第三方视频互转)。

```bash
MEDIA_TASK_ID=$(
  jq -n --arg model "$MEDIA_VIDEO_MODEL" \
    '{model:$model,prompt:"海浪轻拍灯塔下的岩石",aspect_ratio:"16:9",seconds:"8",resolution:"720p"}' |
  curl --fail-with-body -sS -H "Authorization: Bearer $SUB2API_API_KEY" \
    --json @- "$SUB2API_BASE_URL/v1/videos" |
  jq -er 'if .error then error(.error.message) else .id end'
)

curl -fsS -H "Authorization: Bearer $SUB2API_API_KEY" \
  "$SUB2API_BASE_URL/v1/videos/$MEDIA_TASK_ID" | jq '{id,status,progress,url,cost,currency,error}'
```

可用整数 `duration` 代替 `seconds`。还可传 `reference_image_urls`、`reference_videos`、`reference_audios` 或对应的 `images`、`videos`、`audios` 公网链接数组。使用 `stream:true` 时从 SSE 结果事件获取任务号。供应商创建响应的 `id` 优先，缺失时取 `task_id`，网关对外只返回绑定后的任务号。

转给方舟时，`seconds` 或 `seconds:"1"` 配合 `mySeconds` 转为整数 `duration`。`size:"1280x720"` 对应 `720p` 和 `16:9`，显式提供的分辨率和画幅必须一致。`images` 和 `reference_image_urls` 都作为参考图，首帧请单独用 `first_frame`。参考视频、音频需要 HTTPS。`quality`、`client_request_id` 和 `Idempotency-Key` 无法转给方舟，提交前会返回参数错误。按业务编号找回回执的行为只适用于实际第三方账号。

查询返回 `queued` 或 `in_progress` 时继续轮询。上游暂时查不到任务、响应为空或完成但尚无成片地址时仍按处理中返回。只有查询确认失败或取消后才释放未结算的冻结。查询失败时保留原任务号，重新创建可能再次收费。可选的 `client_request_id` 最多 191 个字符，网关按用户、Key、分组和账号隔离后传给上游。创建超时、5xx 或缺少回执时网关在同账号按业务编号查询一次，结果无法确认时不会自动重发创建请求。

上游提示业务编号重复时，网关返回 HTTP 409 并释放本次新冻结。若上游按编号找到的任务已经绑定当前用户、Key、分组和账号，非流式响应可从 `Location` 取得原任务的本站查询路径。业务编号用于同一上游账号内的查重，不能保证跨账号去重。

收到 `completed` 后，用同一把网关 Key 直接下载。完成状态中的 `video_url`、`url`、`result_url`、`metadata.url` 都指向该内容端点。这里直接返回视频字节，支持单段 `Range`，无需跟随外站重定向。

```bash
curl -fsS -H "Authorization: Bearer $SUB2API_API_KEY" \
  "$SUB2API_BASE_URL/v1/videos/$MEDIA_TASK_ID/content" -o video.mp4
```

## 方舟原生任务协议

已按火山 Ark 协议编写的客户端可以直接调用网关的 `/api/v3/contents/generations/tasks`，请求和响应保持方舟格式，计费与上面的视频任务相同。字段范围见[方舟原生任务协议](CUSTOM_MODELS_AND_MEDIA.md#方舟原生任务协议)。

```bash
ARK_TASK_ID=$(
  jq -n --arg model "$MEDIA_VIDEO_MODEL" \
    '{model:$model,content:[{type:"text",text:"海浪轻轻拍打沙滩"}],duration:5,resolution:"720p",ratio:"16:9"}' |
    curl --fail-with-body -sS -H "Authorization: Bearer $SUB2API_API_KEY" \
      --json @- "$SUB2API_BASE_URL/api/v3/contents/generations/tasks" |
    jq -er '.id'
)
curl --fail-with-body -sS -H "Authorization: Bearer $SUB2API_API_KEY" \
  "$SUB2API_BASE_URL/api/v3/contents/generations/tasks/$ARK_TASK_ID" |
  jq '{id,status,video_url:.content.video_url}'
```

方舟账号优先。只有第三方账号能调度该模型时，仍使用上面的 `content` 请求和 `id` 回执。网关依次拼接文字，把 `ratio` 转为 `aspect_ratio`，将公网素材按类型传给第三方。请用数字比例和正整数秒数。自动时长、`adaptive`、尾帧、内联文件、`seed`、`camera_fixed`、`watermark`、`generate_audio`、`return_last_frame` 和 `output_format` 不能转给第三方。跳过这些参数即可使用两端共同支持的格式。

状态为 `succeeded` 后按 `content.video_url` 取片。方舟的 HTTPS 签名地址直接下载，不带站点 Key。第三方返回站内相对路径，使用原 Key 下载。下面的命令仅在确认完成后执行。

```bash
VIDEO_URL=$(curl -fsS -H "Authorization: Bearer $SUB2API_API_KEY" \
  "$SUB2API_BASE_URL/api/v3/contents/generations/tasks/$ARK_TASK_ID" |
  jq -er 'select(.status == "succeeded") | .content.video_url') &&
case "$VIDEO_URL" in
  "/v1/videos/$ARK_TASK_ID/content")
    curl -fsS -H "Authorization: Bearer $SUB2API_API_KEY" "$SUB2API_BASE_URL$VIDEO_URL" -o video.mp4 ;;
  https://*) curl -fsS --proto '=https' "$VIDEO_URL" -o video.mp4 ;;
  *) echo "未识别的下载地址" >&2 ;;
esac
```

实际由方舟执行的排队任务可用 `DELETE` 取消，运行中返回 409。第三方没有对应的取消接口，`DELETE` 返回 400，任务和冻结不受影响。网关不开放共享账号的任务列表。

| 调用时遇到的情况 | 客户端处理 |
| --- | --- |
| `401` 或 `403` | 检查网关 Key、分组、媒体生成权限及当前计费资格。 |
| 字段错误，如 `mask`、`n` 或 `duration` | 按 `error.message` 修正请求。错误发生在心跳后时也要读取响应体。 |
| 查询得到 `404` 或取片得到 `409 video_not_ready` | 核对原任务号及原 Key。409 时先查状态，仅对排队中或生成中的任务继续轮询。 |
| `503` 提示模型或分辨率缺价 | 请管理员为公开模型与所选档位配置价格后重试。 |
| 需要先返回任务号、之后再取图片 | 独立的异步图片端点有分组和对象存储要求，支持范围见[异步图片任务](ASYNC_IMAGE_TASKS.md)。 |
