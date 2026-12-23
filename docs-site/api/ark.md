# 方舟 Seedance 原生视频任务

已按火山方舟或 BytePlus ModelArk 格式发送 `content` 数组的应用，可把 SDK 的 Base URL 指到 `https://api.example.com/api/v3`，用网关 Key 和公开模型名创建任务。只接受 `prompt`、`images` 数组的应用可看[通用视频接口](/api/videos)。

<ol class="steps">
  <li><strong>创建</strong><br>取得网关 id</li>
  <li><strong>按原号查询</strong><br>queued → running</li>
  <li><strong>确认成功</strong><br>succeeded 且已结算</li>
  <li><strong>取回原片</strong><br>读取 content.video_url</li>
</ol>

## 先确认通道

需要直接绑定多模态分组，并有 `media_protocol=ark` 的可调度账号、相应模型权限与计费配置。此原生入口不支持组合组，也不会转给普通兼容中转或第三方视频供应商。管理员见[配置方舟与 ModelArk](/admin/providers/media#ark)。

## 创建任务

<Endpoint method="POST" path="/api/v3/contents/generations/tasks" />

先在本地终端按[快速开始](/guide/quickstart)配置环境变量。把示例模型名、参考图 URL 和参数替换为当前通道支持的值。提交会产生上游任务和费用。只做文生视频时去掉 `image_url` 整项并选用支持的比例。

```bash
curl -sS "$SUB2API_BASE_URL/api/v3/contents/generations/tasks" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model":"your-ark-model",
    "content":[
      {"type":"text","text":"镜头缓慢向前，灯塔保持在画面中央"},
      {"type":"image_url","image_url":{"url":"https://media.example.com/lighthouse.png"},"role":"first_frame"}
    ],
    "duration":5,
    "resolution":"720p",
    "ratio":"adaptive"
  }'
```

需要公网素材时推荐 [file.sang.pub](https://file.sang.pub/)，只上传可公开的原图或视频。先按[图床直链检查步骤](/guide/studio#links)确认匿名可读，避免把分享网页、站内文件 ID 或私人素材发给上游。

| 内容 | `type` 与 `role` | 说明 |
| --- | --- | --- |
| 提示词 | `text` | 至少提供文字描述，参数单独填写 |
| 首尾帧 | `image_url`，`first_frame` / `last_frame` | 模型支持时按首、尾顺序提供。2.5 和 2.6 首尾帧按要求使用 adaptive |
| 参考图 | `image_url`，`reference_image` | 不使用首尾约束时明确标注参考图 |
| 参考视频 | `video_url`，`reference_video` | 用 HTTPS 直链，检查输入总时长和带视频输入的费率 |
| 参考音频 | `audio_url`，`reference_audio` | 受具体型号约束，支持 HTTPS 或 WAV、MP3 数据 URL |

只传当前模型支持的组合。`duration` 为数字。不要将 `--dur`、`--rs` 写进提示词，或附加 `frames`、`callback_url`、`service_tier`、`execution_expires_after`、上游草稿号和 `asset://`。成功响应中的 `id` 是**网关任务号**，请完整保存。

## 查询并下载

<Endpoint method="GET" path="/api/v3/contents/generations/tasks/{request_id}" />

在同一终端把 `ARK_TASK_ID` 换成创建响应中的完整 `id`。限频查询，超时后保留任务号。

```bash
ARK_TASK_ID='replace-with-returned-id'
curl -sS "$SUB2API_BASE_URL/api/v3/contents/generations/tasks/$ARK_TASK_ID" \
  -H "Authorization: Bearer $SUB2API_API_KEY"
```

- `queued`、`running`　等待后继续 GET。返回体遵循方舟原生状态命名。
- `succeeded`　结算完成后从 `content.video_url` 取得临时签名地址，另开一个**不带本站认证信息**的 HTTPS 请求下载。地址过期时用原任务号再查。
- `failed`、`expired`、`cancelled`　保存错误与 ID，对照余额冻结释放情况。不要用通用接口的 `completed` 判断这个结果。

## 取消与删除

<Endpoint method="DELETE" path="/api/v3/contents/generations/tasks/{request_id}" />

只在确认要取消或删除自己任务时调用。先 GET 查状态。排队任务收到上游取消确认后释放冻结。运行中返回 409，继续查原任务。成功任务会先结算再删除，删除不能撤销已结算费用。原生协议不开放共享账号下的任务列表。

三种操作也支持 `/v1/contents/generations/tasks` 前缀。保持同一个 Key 和同一套协议。使用通用接口时成片通过 `/v1/videos/{id}/content` 获取，见[两种取片方式](/api/videos#下载成片)。
