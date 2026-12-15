# 自定义模型与媒体工坊

本文说明管理员如何声明模型能力，以及用户媒体工坊如何消费这些能力。两者共享模型名称和能力概念，但自定义配置不是账号凭据、模型价格或网关可用性的替代物。

## 自定义模型配置

管理员页面为 `/admin/custom-model-config`，后端路由为 `/api/v1/admin/custom-model-configs`。配置可以使用完整模型名精确匹配，或使用前缀匹配；运行时先使用精确匹配，再使用最长匹配前缀。能力值包括已实现的图片、视频和音频等标识，视频还可指定对应 API 类型。

请求模板单独管理 `name`、描述、`request_adapter` 和 `attributes`，模型配置通过 `template_id` 关联。模板适配器只在支持的网关/媒体调用位置消费；保存模板不会自动让任意上游支持该协议。`request_adapter.match.mode` 可选 `exact`（默认）或 `prefix`：前缀模式下请求路径命中前缀后，剩余部分会自动拼接到渲染后的 `upstream.path` 之后。

`attributes` 按模态（`image` / `video` / `audio`）声明字段，每个模态块为 `{"mode": "overlay|replace", "fields": [...]}`。`mode` 只影响媒体工坊参数面板的渲染方式，不参与请求适配和计费：

| 情况 | 媒体工坊参数面板 |
| --- | --- |
| 未配置模板，或该模态 `fields` 为空 | 渲染内置参数，与未引入属性配置时一致 |
| `replace` | 只渲染模板声明的字段，内置参数控件全部隐藏 |
| `overlay`（默认） | 内置参数照常渲染，模板中同名字段替换对应控件 |

`overlay` 的同名映射为 `size`、`quality`、`n`（图片）与 `resolution`、`aspect_ratio`、`duration`（视频）；被替换的内置参数不再随请求发送。字段级 `ui: hidden` 由前端隐藏，后端仍按声明校验提交值。归一化、校验和错误码（`MODEL_ATTRIBUTES_INVALID`、`MODEL_ATTRIBUTE_REQUIRED`、`MODEL_ATTRIBUTE_INVALID`）由 `backend/internal/application/service/model_attributes.go` 负责。

`custom_model_config_enabled` 是运行时总开关。关闭时保留管理端配置，但网关运行时不使用它。管理端的 `runtime=1` 查询只返回当前启用的运行时配置，供媒体能力缓存按需加载。后端运行时缓存约 5 秒刷新；前端能力判定缓存 60 秒并合并并发刷新请求，保存或删除后应主动失效。

## 媒体工坊

用户页面为 `/media-studio`，由 `media_studio_enabled` 控制。用户端先读取媒体配置和模型列表，再创建会话；图片可以同步返回或转入异步任务，视频提交任务后轮询状态并通过 API Key 读取受保护内容。批量图片是独立页面 `/batch-image`，当前未内嵌在媒体工坊中，详见 [批量图片](BATCH_IMAGE_MVP.md)。

管理员可以在分组编辑器中启用“可用模型”并选择模型。设置保存在 `groups.model_allowlist`，同时过滤模型列表、Codex manifest、Gemini/Antigravity 列表和批量生图列表，并在网关请求进入合成路由与调度前校验客户端模型名；未启用时保持账号能力发现和旧 `models_list_config` 展示配置兼容。

媒体工坊支持的模型来自后端分组、账号能力和自定义能力解析。配置模型能力只影响能力筛选和请求适配，不创建账号、不绕过 API Key/分组权限，也不改变计费。媒体工坊会话通过 `POST /api/v1/media-studio/session` 将托管凭据写入 `HttpOnly` Cookie（`sub2api_media_studio_session`，`Path=/v1`，配合自定义请求头 `X-Media-Studio-Session: 1` 与登出清理），前端不再持有或展示真实 API Key；用户 API Keys 页面保留 `Media Studio` 行以展示 Web 额度与用量，并隐藏密钥文本与复制入口。本地存储保存分组、模型、生成参数和会话记录，其中会话记录包含提示词与对话文本，图片、视频和参考素材本体存放在按用户隔离的 IndexedDB。服务器不提供会话或作品库归档接口，也不为历史作品新增对象存储写入。异步图片生成不属于本次同步范围，继续沿用主线实现。

媒体工坊默认自动开放当前用户可用的全部活跃分组（遵循公开、专属和订阅分组的可见性与权限边界，以及各分组的 `model_allowlist`、旧 `models_list_config` 和账号/渠道模型能力），不再需要单独在管理端配置媒体工坊分组路由与模型白名单。系统会结合自定义模型能力配置与内置模型规则，自动将各分组下的模型分类到对应模态（`image`、`video`、`audio` 或 `chat`）；对话模式复用现有 `/v1/chat/completions` 流式接口并支持附带图片进行视觉问答（`multimodal` 和 `typesafe` 分组不开放对话模式）。用户端按当前模式只展示对应类型的分组，后端也会校验分组权限与模态支持并拒绝不匹配的模型列表和会话请求。

### 对话附件

在对话输入框中选择、拖入或粘贴文件，可以混合发送图片和文档，也可以只发送附件。点击草稿中的「预览文字」可核对将要发送的正文。浏览器在本地读取草稿，点击发送后才把附件内容交给所选模型。

| 文件 | 发送内容 |
| --- | --- |
| PNG、JPEG、WebP、GIF、AVIF | 通过 `image_url` 发送。图片格式和视觉能力取决于模型。 |
| PDF | 通过 `file` 发送原件，所选模型和中转通道需支持 PDF。 |
| DOCX、PPTX | 提取正文或幻灯片文字，忽略嵌入图片、排版和演讲者备注。纯扫描件建议使用 PDF。 |
| XLS、XLSX | 提取可见工作表的名称和 CSV 数据，使用表格保存的单元格值。 |
| TXT、Markdown、CSV、JSON、日志、代码等 | 发送文件名和文本，支持 UTF-8 和带 BOM 的 UTF-16。具体后缀见[文件类型列表](../frontend/src/features/media-studio/data/datasources/mediaStudioChatDocuments.ts)。 |

每轮图片和文档合计最多 9 个、80 MiB，单个最多 20 MiB，文本类源文件单个最多 1 MiB。文本和 Office 提取结果每轮合计最多 10 万个字符，超限请拆分。对话附件沿用模型的上传开关和图片限额，按较低值执行。复杂或加密的 Office 文件可能无法提取。模型上下文、网关和上游仍可能有更低的限制。

开启「多轮上下文」时，最近 20 条对话消息中的附件可能再次发给所选模型并产生用量。单次请求的附件文字最多 20 万个字符，图片和 PDF 共用 80 MiB 预算，优先保留本轮和最近的完整附件。关闭多轮上下文可只发送本轮内容。已发送的 PDF 和提取文字按用户缓存在当前浏览器的 IndexedDB 中，随用户消息或会话删除。清理浏览器缓存后，重新生成可能需要再次添加文件。

## 多模态账号与火山方舟

调用方可以从列出分组模型开始，依次验证生图、参考图编辑、视频轮询和下载。[媒体 API 调用示例](MEDIA_API.md)

在管理 API 创建或更新 `platform=multimodal`、`type=apikey` 账号时，可在 `credentials` 中设置 `media_protocol: "ark"`、方舟的 `api_key` 和 `base_url`（例如 `https://ark.cn-beijing.volces.com/api/v3`）。在现有 `model_mapping` 中把公开模型别名映射到有权调用的模型或推理接入点，给分组配置相应价格。旧账号默认使用 `relay`。方舟驱动负责原生请求体和路径，模型属性校验、账号请求头覆盖、分组准入和原有计费继续生效；自定义 `request_adapter` 用于兼容中转通道。

| 客户端操作 | 方舟通道的首批能力 |
| --- | --- |
| `POST /v1/images/generations`、`/v1/images/edits` | 文生图与参考图编辑。支持 JSON、multipart 参考图、`size`、单张和 `url` / `b64_json`。可选 `stream:true` 获取 SSE 结果。遮罩和多张返回字段错误。 |
| `POST /v1/videos/generations` | 文生视频、单张首帧图生视频。映射 `prompt`、`images`、`aspect_ratio`、`duration`、`resolution`。可选 `stream:true` 通过 SSE 获取同一个任务回执，随后按 ID 查询。时长和分辨率按已计价的值发送，使用现有 1–15 秒计费范围和分辨率档位，具体可用组合以模型为准。 |
| `GET /v1/videos/{id}`、`/content` | 用提交时的原账号读取状态。客户端始终使用网关任务号，状态返回受保护的内容路径。内容端点在完成结算后返回 302，处理中或失败返回 409。 |

多模态生成和已核验归属的视频状态查询沿用 Images 的保活设置。非流式响应默认每 15 秒刷新一个换行，客户端最终解析一个 JSON 对象。流式生成在准入等待前先发送 `data: {}`，默认每 10 秒刷新心跳；同步上游的最终 JSON 作为一条 SSE 数据发送，随后发送 `[DONE]`。首个心跳会提交 HTTP 200，之后的错误写入对应的 JSON 或 SSE 内容。两项间隔分别由 `gateway.image_nonstream_keepalive_interval` 和 `gateway.image_stream_keepalive_interval` 控制，设为 0 关闭对应心跳。携带 `X-Codex-Image-Turn-Id` 的请求沿用 Images 客户端约定，跳过非流式填充。取片端点直接返回跳转或视频字节。

兼容中转为生图请求启用上游 SSE。方舟按映射后的模型名对 Seedream 4 系列、5.0 lite 请求上游 SSE，并在收到完成事件后交付图片及用量。其余模型及无法识别的不透明接入点 ID 使用同步上游响应，下游保活仍有效。网关发给客户端的心跳只能延长这一侧代理的空闲等待，上游代理的等待时间取决于厂商实际发出的数据。

### 方舟原生任务协议

多模态分组还提供方舟原生的视频任务入口，供火山 Ark SDK 或已按 Ark 协议编写的客户端直接调用：`POST /api/v3/contents/generations/tasks` 创建，`GET /api/v3/contents/generations/tasks/{id}` 查询，`DELETE /api/v3/contents/generations/tasks/{id}` 取消或删除；`/v1/contents/generations/tasks` 是同一入口的别名。Ark SDK 的 Base URL 改为 `$SUB2API_BASE_URL/api/v3` 即可。其它分组平台返回 404；组合分组暂不提供此入口。

- 请求体保持方舟格式：`model`、`content[]`（`text`、`image_url` 的 `first_frame` / `last_frame` / `reference_image`、HTTPS `video_url` 的 `reference_video` 与 `audio_url` 的 `reference_audio`），以及 `duration`、`resolution`、`ratio`、`seed`、`camera_fixed`、`watermark`、`generate_audio`、`return_last_frame`。网关按账号 `model_mapping` 改写模型名，并按已计价的时长与分辨率发送 `duration`、`resolution`，规则与 `/v1/videos/generations` 相同。
- 会改变计价或任务交付的字段一律拒绝：`frames`、文本中的 `--dur` / `--rs` 等参数指令、`callback_url`、`service_tier`、`execution_expires_after`，以及未列出的字段。回调会在不经网关查询的情况下交付结果，离线档可能超过冻结有效期。
- 调度、准入、媒体生成权限、内容审核（审核所有 `text` 内容）、余额冻结、归属绑定和结算完全复用多模态视频路径。只调度 `media_protocol: "ark"` 的账号；中转账号在本地被跳过，不会发出上游请求。
- 创建响应只返回网关任务号 `{"id": "s2m1.ark..."}`。查询返回上游原生任务体，`id` 替换为网关任务号。首次查询到 `succeeded` 时先完成结算，成功后才返回带签名 `content.video_url` 的原生响应；结算失败时不返回该地址。重复查询不重复扣费，`failed` / `expired` / `cancelled` 释放冻结。
- `DELETE` 只对任务归属者开放，网关先查询上游状态并走与查询相同的结算路径：`succeeded` 先结算、`failed` / `expired` / `cancelled` 先释放冻结，结算失败则不删除；`running` 由网关直接返回 409（方舟不支持取消运行中任务）；`queued` 在方舟确认取消后释放冻结，释放失败时由过期冻结清扫兜底退款。任务已删除后重复 `DELETE`，冻结记录已结算或已释放即返回 200，不会重复删除或重复退款。
- 不开放上游任务列表：共享账号的列表会泄露其他用户任务。
- 按 token 计价（可选）：在渠道定价中为多模态视频模型配置 `token` 计费模式并填写输出价，即按方舟回报的 `usage.completion_tokens` 结算。此前该组合不可计费，因此不影响已有账单。冻结按分辨率档最大像素 × 24fps × 时长 / 1024 再加 10% 预估 token；结算按「实际 token / 预估 token」缩放冻结额，上限为冻结额，上游未回报用量时按冻结额结算。订阅和简单模式没有结算阶段，创建时按预估 token 计费。

所有处理媒体流量的节点升级后再为账号启用 `ark`。已提交任务的 ID 记录了提交时的协议，旧任务继续按原协议查询。余额模式能从已持久化的冻结记录恢复任务归属，订阅和简单模式沿用现有 Redis 归属绑定及有效期。保留原账号及其上游服务地址至任务结束。回退旧二进制前先排空方舟任务。

## 失败与安全边界

异步图片/视频的“已受理”不等于生成完成，页面必须轮询终态并处理失败、取消和超时。受保护媒体读取必须走认证请求或受控签名 URL，不能把 access token 拼进资源地址。模型列表中的未知能力应回退到本地化未知状态，不能拼接未经验证的翻译 key。

能力缓存不可在应用启动时为匿名用户强制请求管理员接口；它应在实际媒体或管理场景按需加载。请求模板和媒体配置的 JSON 大小、字段和 URL 校验由后端 handler/service 执行，前端校验只用于交互反馈。

Responses 编辑图片的 `input_image.image_url` 和 `input_image_mask.image_url` 只下载公开 HTTP(S) 地址；是否接受 HTTP 继续遵循 `security.url_allowlist.allow_insecure_http`。私网、回环、链路本地、元数据及共享地址始终拒绝，管理员配置的 `allow_private_hosts` 不适用于这些用户输入。下载器校验全部 DNS 结果、固定连接 IP，并对重定向逐跳校验；保留本地 `/generated/`、base64 data URL 和账号 `file_id` 输入。每次远程下载总超时为 30 秒，原有大小上限继续生效。HTTP/HTTPS 代理需要允许对目标图片端口建立 CONNECT 隧道；SOCKS 代理使用固定 IP。验证及影响说明见 [安全修复记录](SECURITY_REVIEW_RESPONSES_IMAGE_SSRF_20261006.md)。

## 事实源与验证

- 前端 owner：[custom-model-config](../frontend/src/features/custom-model-config/README.md) 与 [media-studio](../frontend/src/features/media-studio/README.md)。
- 后端入口：`backend/internal/transport/http/handler/admin/custom_model_config_handler.go`、`media_studio_handler.go` 与对应 application service。
- 异步图片接口：[异步图片任务](ASYNC_IMAGE_TASKS.md)；通用模型、账号和计费链路：[关键请求链路](REQUEST_LIFECYCLES.md)。

从仓库根目录执行：

```sh
cd backend && go test ./internal/application/service -run 'TestCustomModel|TestMediaStudio'
cd backend && go test ./internal/transport/http/handler/admin -run 'TestCustomModel'
cd frontend && pnpm exec vitest run src/features/custom-model-config src/features/media-studio
```

新增能力、模板字段或媒体模式时，同时更新 DTO、管理端设置、用户模型列表、错误处理、计费和流式/异步测试。
