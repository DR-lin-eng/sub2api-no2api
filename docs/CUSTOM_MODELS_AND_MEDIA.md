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

全局自定义模型的 `media_limits` 继续支持上传开关、素材类别、分类数量与文件大小、生成时长。需要为不同供应商的同名视频模型配置不同要求时，请使用渠道规则。

## 渠道视频模型规则

进入 **渠道管理 → 编辑渠道 → 模型与映射 → 视频模型规则**。切换到具体平台，点击 **读取分组模型** 选择候选，或点击 **新增规则** 手填完整公开模型名。也可以从已有映射和定价中选择。即使多个模型共用价格，也可以逐个配置。保存渠道后生效。规则不会增加可用模型或改动价格。

规则存放在渠道已有的 `features_config.video_model_rules` 中，按平台和客户端请求的完整模型名匹配，忽略大小写，保留内部空格，不支持通配。组合分组使用目标平台和改写前的公开名。下例允许 `movie` 接收 1 至 2 张图片，`movie fast` 只接受文字。

```json
{
  "video_model_rules": {
    "multimodal": {
      "movie": {
        "limits": {
          "reference_source": "url",
          "file_types": ["image"],
          "min_files": {"image": 1},
          "max_files": {"image": 2},
          "mime_types": {"image": ["image/png", "image/jpeg"]},
          "max_prompt_chars": 15000,
          "duration": {"min": 4, "max": 15},
          "resolutions": ["720p"],
          "aspect_ratios": ["16:9", "9:16"]
        },
        "note": "请使用一至两张可公开访问的 PNG 或 JPEG 图片。",
        "show_note": true
      },
      "movie fast": {
        "limits": {"allow_upload": false},
        "note": "仅供管理员记录供应商变更"
      }
    }
  }
}
```

- 每个字段均可省略。只写备注时，素材和时长沿用原有规则。备注最多 1000 个字符，默认仅管理员可见。勾选公开展示后，媒体工坊会在输入区展示这条备注。复制规则保留备注内容，并将展示开关重置为关闭。
- `allow_upload: false` 会禁用全部参考素材，包括链接。取消勾选某一类或将其最大数量设为 0 可单独禁用。空的 `file_types` 禁用全部类别。可设置 `max_total_files` 限制三类总数。每次最多 50 张图片、10 段视频和 10 段音频，合计最多 70 个，提示词最多 18,000 个 Unicode 字符。
- `reference_source` 省略时跟随协议，`url` 只接受公网链接，`inline` 只接受内嵌数据或协议支持的本地文件。内嵌素材按解码后的大小检查，`max_file_size_mb` 按类别指定单文件上限，最多 20 MiB，`max_total_file_size_mb` 最多 32 MiB。网关还检查声明的 MIME 和文件头。外部链接按数量和可识别的路径后缀检查，本站不会主动下载，实际格式、大小、时长和编码由供应商验证。
- 时长的上下限同时填写，设为相同值可固定时长。支持长视频的通用第三方型号可在渠道明确配置后扩展到 45 秒。方舟原生、已识别的 Seedance 和明确标注时长的型号仍受协议和版本限制。
- 渠道规则独立于 `custom_model_config_enabled`。同时启用全局模型限制时取更严格的范围。媒体工坊按可用范围展示并复查历史草稿。网关在创建任务时重新校验，已受理任务继续按原预留结算，查询和下载不要求重新提交素材。

渠道 API 更新省略 `video_model_rules` 会保留已有规则。显式提交该字段时应传入完整的平台和模型集合，传 `{}` 会清空该渠道的全部视频规则。配置复用现有 JSONB，无需迁移。启用前请先升级全部网关节点，旧程序无法执行新规则。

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

## 动态多模态目录与生图分组

创建普通多模态中转或第三方视频账号后，浏览器通过已保存账号的同步接口保存完整能力快照。同步失败保留账号并显示重试提示。第三方视频驱动仅开放视频任务，模型名称不会额外启用图片控件；上游明确未声明视频输出的模型不向该模式提供。图片和视频缺价时，媒体工坊显示对应模型规格的配置提示并暂停提交，仅预估不可用的 Token 计费路径仍允许调用。

普通多模态中转的模型来自账号公开映射或最近一次成功同步的上游目录。新建分组、账号选择器、媒体工坊和 `/v1/models` 复用这些来源。目录尚未同步时显示空列表。Ark 账号使用已选地区的专用预设，实际可用型号仍由账号权限决定。

在账号模型限制中点击“同步上游支持的模型”。普通中转保留目录中的各类模型，第三方视频模式只保留明确输出视频和未声明输出类型的模型。同步支持中文、名称内部空格、字符串与对象混合数组。`supported_endpoint_types` 中的 `image-generation` 与 `openai-video` 分别投影为图片和视频能力，已有 `output_modalities` 优先。媒体工坊按明确能力分类，同一模型支持多个输出时可在相应模式中出现。第三方视频账号只开放其视频协议。

同步响应的 `recommended_mappings` 提供“标准请求名 → 上游原始 ID”的推荐。在白名单编辑器查看后点击“应用推荐映射”，再保存账号。示例为 `Seedream-5.0-pro2 → 破甲图片-Seedream-5.0-pro2k`。推荐会去除可识别模型族之前的供应商前缀，保留 fast、分辨率、时长等型号差异。多个上游 ID 对应同一推荐名时需要手动选择，已有同名映射继续优先。应用后实际转发使用完整上游名称。

分组创建和编辑页提供“标记为生图分组”。管理 API 字段为 `is_image_generation_group`，缺省关闭，独立保存在现有 `models_list_config` JSONB 的 `image_generation_group` 状态中。标记保留平台字段、生成权限和定价配置，媒体工坊先使用自定义能力、上游输出声明及已知模型族，再把剩余未知模型归为图片。关闭后恢复原分类。复制分组会复制该状态。启用前应升级全部提供媒体工坊和分组管理的服务节点。

迁移 `393_multimodal_catalog_mapping_identity.sql` 保留仅调整多模态 `model_mapping` 时的能力快照，兼容旧节点的普通 JSONB 写入。更换密钥、地址、媒体协议、平台、账号类型或代理仍会清除旧目录。原有迁移文件保持原校验值。

## 管理员视频生成测试

在 **账号管理 → 测试** 中，默认的 **连接检查** 和定时巡检沿用只读流程。要验证实际生成能力，选择 **视频生成测试**，确认绑定分组、公开模型、提示词、时长、分辨率和画幅。也可从 **渠道管理 → 生成测试** 进入，选该渠道的分组和具体多模态 API Key 账号。页面只应用已保存的规则。未绑定任何分组的账号可从账号入口直接测试。

仅完整管理员的浏览器会话可以使用这组接口。提交沿用站点的二次验证开关，还需明确勾选费用确认。**一次生成可能产生供应商费用**。测试直接使用所选账号，不做其他账号的调度、故障转移或普通用户余额结算。若需验收客户端调度、预留、用量与结算，请另走[用户视频调用链路](MEDIA_API.md#第三方视频供应商)。

- 支持第三方视频、火山方舟 / BytePlus ModelArk 和兼容中转。模型候选来自账号映射、目录、方舟预设及渠道配置。目录不可用时可手填完整模型名。提交时复核分组、渠道映射和账号映射，应用公开名对应的视频规则和协议限制。测试面板只接受公网素材文件直链，不代传本地文件。
- 任务受理、供应商完成、浏览器可播放是不同阶段。点击 **读取视频预览** 后由本站重新检查该任务状态并代理取片，可以下载已取回的文件。成片读取失败时继续查询原任务。切换页签或关闭面板会停止前端轮询，供应商任务可能继续运行。
- 浏览器在提交前保存本站测试编号，同一浏览器标签页刷新后可继续查询。更换标签页时，可在原账号下手动输入编号。记录按管理员、账号和测试编号隔离，保留 7 天。更改原账号的供应商地址、协议、密钥或请求头配置后，旧任务不会转给新配置。
- 第三方视频提交超时或没有返回任务号时，查询可使用本站保存的业务编号向供应商只读找回回执。若供应商不支持找回或结果未确定，请先核对供应商记录。不要直接重建任务。方舟和普通兼容中转没有这项业务编号找回能力。

管理接口位于 `/api/v1/admin/accounts/:id/video-test`。响应只提供任务信息，不返回上游密钥或成片签名链接。

| 操作 | 请求 |
| --- | --- |
| 获取候选与限制 | `GET /options`，可传 `group_id` 和 `channel_id` |
| 创建一次生成 | `POST` 到上述根路径，携带 UUID 格式的 `Idempotency-Key`、`confirm_charge: true`、分组和模型参数 |
| 查询原任务 | `GET /:test_id`，使用本站测试编号 |
| 取回视频 | `GET /:test_id/content`，必须先确认任务归属和完成状态 |

请求体中的 `model` 为公开模型名。其他字段包括 `prompt`、`duration`、`resolution`、`aspect_ratio`、`group_id`、`channel_id` 及可选的 `images`、`videos`、`audios` 直链数组。回执复用已有 PostgreSQL 幂等表，无需迁移。回执与管理审计均不保存提示词或素材链接。

## 第三方视频供应商

在 **账号管理 → 添加账号 → 多模态** 中将 **媒体供应商** 设为 **第三方视频供应商**。填入供应商的 Base URL 和 API Key，在模型限制中点击 **同步上游支持的模型**。也可在编辑账号时更换来源。默认仍为兼容中转，原有方舟账号保留原协议。

1. 模型同步通过该账号的 Bearer Key 请求 `GET /v1/models`。服务地址可以是站点根路径或以 `/v1` 结尾。目录明确声明仅输出文字或图片时会过滤这些模型。没有输出类型的模型保留完整 ID，请核对并仅选用视频模型。账号的连接测试只读取模型目录，不创建收费任务。通过管理 API 指定模型测试时，还会核对映射后的目标是否存在。
2. 绑定允许媒体生成的多模态分组。与已收录的 Seedance 官方型号同名时，默认沿用[方舟价格和币种](#seedance-价格和币种)。其他型号需要给公开模型名配置价格，可按秒或按次设置 `480p`、`720p`、`1080p` 档位。在分组 Key 的 `/v1/models` 中确认公开模型和 `owned_by`。只配置此来源且未填模型映射时，网关不再列出兼容中转的内置图片和视频目录。
3. 媒体工坊自动将该账号映射的模型归到视频，即使别名不含厂商名。混用多种上游且需要限定来源时，可在启用自定义模型配置后，给公开模型选择「视频」和「第三方视频供应商」。视频任务使用账号自带的协议转换，无需配置请求模板。
4. 参考图、视频、音频使用公网 HTTP(S) 直链，媒体工坊提供链接输入框。请勿填写需要登录的链接。链接随提示词发送，历史记录保存在当前用户的浏览器。本站不会替用户上传本地文件到公开存储。需要图片或视频直链时，可通过输入框旁的[推荐图床 file.sang.pub](https://file.sang.pub/) 手动上传允许公开的文件，详见[图生视频图解](../docs-site/guide/studio.md#links)。

**同名模型优先使用分组和渠道对公开名的显式定价。** 没有显式价格时，先检查映射目标，再检查公开模型名，匹配内置的 `doubao-seedance-*`、`dreamina-seedance-*` 型号，或解析出受支持的第三方 Seedance 别名后使用内置价。例如把 `movie` 映射到 `doubao-seedance-2-6-261215`，与直接使用该型号按相同规则计价。例如 `seedance-2.0-15s → yb-seedance-2.0-15s` 使用 `doubao-seedance-2-0-260128` 的计费价表，出站请求仍发送完整的 `yb-` 模型名。别名支持点号版本 2.0、2.5、2.6，Fast、Mini、Flash 只匹配已收录的对应版本，并保留供应商时长和参考素材约束。未知版本、未知变体、相互冲突的规格及当前第三方驱动尚不支持的 4K 别名不会自动套价。名称只包含 `seedance` 不会触发默认价格。分辨率未指定且型号没有固定档位时，同名型号默认用 `720p`。按次计费仍须提供档位。

任务继续走供应商的 `/v1/videos`，参考素材使用公网链接，取片经过本站反代。按 token 计费的余额任务会读取完成响应的 `usage.completion_tokens`，按创建时的价格结算。供应商不报告有效用量时扣除冻结额，确认失败时释放冻结。若供应商按秒或按次收费，建议为公开模型配置对应价格。

通过管理 API 配置时，账号为 `platform=multimodal`、`type=apikey`。下面是凭据示例，实际地址和模型 ID 按你的供应商填写。

```json
{
  "media_protocol": "third_party_video",
  "base_url": "https://video.example.com",
  "api_key": "<provider-api-key>",
  "model_mapping": {"my-video": "channel/movie-15s-720p"}
}
```

[渠道视频模型规则](#渠道视频模型规则)中可以选用 Seedance、HappyWAN、WAN、Kling、Muse 和超分等预设。预设只填入当前草稿，需核实供应商规格后保存。网关还会检查账号同步的 `input_modalities` 和映射目标中的独立标记。`-Ns` 限制最大秒数，同时带 `gz` 时固定为 N 秒。`Nimg` 要求至少 N 张图片，`nv` 禁止参考视频。分辨率须与型号标记一致。出站请求发送实际 `seconds`、`resolution` 和 `aspect_ratio`，不发送像素 `size` 或占位秒数。

任务提交和查询方式见[视频接口示例](MEDIA_API.md#第三方视频供应商)。成片只通过原 Key 认证的内容端点交付，支持单段 Range 和最多 256 MiB 的视频。下载器复用生图公网地址策略，逐跳校验并固定 DNS 解析结果。默认只接受 HTTPS，HTTP 需显式开启 `security.url_allowlist.allow_insecure_http`。账号私网上游例外不会放宽下载地址限制。供应商任务接口可使用账号级请求头覆盖，下载请求不会携带这些请求头、Cookie 或 API Key。

### 方舟与第三方视频互转

多模态分组可以只绑定一种供应商，也可以同时绑定两种。两种客户端都用分组公开模型名。为不同账号配置同一公开名时，先按客户端入口选协议，再按该协议内的调度规则选号。

| 创建入口 | 首选账号 | 首次没有可调度账号时 | 成功状态与下载 |
| --- | --- | --- | --- |
| `/api/v3/contents/generations/tasks` 或 `/v1/contents/generations/tasks` | `ark` | `third_party_video` | `succeeded`，读取 `content.video_url`。直连方舟返回签名地址，第三方返回需原 Key 的站内路径 |
| `/v1/videos` 或 `/videos` | `third_party_video` | `ark` | `completed`，用原 Key 从 `/v1/videos/{id}/content` 取视频字节 |
| `/v1/videos/generations` 或 `/videos/generations` | 原有分组和模型配置 | 保持原调度 | 兼容查询格式。方舟任务沿用 302 或 `response_format=url`，第三方任务走内容代理 |

前两种入口不会选普通 `relay` 账号。已选中账号、进入等待或已发出请求后，后续处理留在原协议内。指定 `third_party_video` 的自定义模型在通用生成入口保持来源限制，`/v1/videos` 也不会把它转给方舟。需要所有入口都只用同一供应商时，用分组绑定或账号模型映射限定候选。

两种协议可以互转文字、正整数秒数、分辨率、数字画幅比、单张首帧和公网参考图、视频、音频。单张首帧转给第三方时使用该协议的第一张参考图，实际构图取决于供应商。不同协议的可选字段见[客户端调用说明](MEDIA_API.md#方舟原生任务协议)。第三方任务不支持方舟删除操作。遇到无法表达的字段，网关将拒绝请求并指出字段，已开始发送心跳时需检查响应体。

互转无需数据库迁移。`/v1/videos` 转方舟时，网关用 `s2m1.ark_videos.` 任务号保留代理下载方式。现有 `s2m1.ark.` 和 `s2m1.third_party_video.` 任务仍用原协议。**所有处理创建、查询和取片的节点升级后再使用互转**，旧节点无法识别新的任务号。保留原账号地址和凭据直到任务结束。回退前暂停跨协议提交，先完成在途任务的查询和取片。

## 多模态账号与火山方舟

调用方可以从列出分组模型开始，依次验证生图、参考图编辑、视频轮询和下载。[媒体 API 调用示例](MEDIA_API.md)

在「账号管理 → 添加账号」搜索 **Seedance**，选择火山方舟（北京）或 BytePlus ModelArk（新加坡）。填写对应地区的推理 API Key，只保留已开通的型号，绑定已开启媒体生成的多模态分组。也可以在多模态账号的「媒体供应商」切换协议或使用自定义 Ark 地址。编辑时保留同一服务的原密钥，切换域名后需要在表单重新输入。建议新建账号完成迁移，原账号保留到任务结束。

| 供应商 | Base URL | 模型 ID 示例 |
| --- | --- | --- |
| [火山方舟](https://www.volcengine.com/docs/ark/model-list?lang=zh) | `https://ark.cn-beijing.volces.com/api/v3` | `doubao-seedance-2-6-261215` |
| [BytePlus ModelArk](https://docs.byteplus.com/en/docs/ModelArk/1330310) | `https://ark.ap-southeast.bytepluses.com/api/v3` | `dreamina-seedance-2-6-261215` |

管理 API 使用 `platform=multimodal`、`type=apikey`，在 `credentials` 中写入 `media_protocol: "ark"`、`api_key`、`base_url`。地址可省略末尾的 `/api/v3`。启用了上游主机白名单时，在 `security.url_allowlist.upstream_hosts` 添加实际使用的主机名。默认中转和存量账号仍用 `relay`。模型属性校验、账号请求头覆盖和分组准入继续生效。自定义 `request_adapter` 只作用于兼容中转。

用 `model_mapping` 配置公开名，例如 `{"my-video":"doubao-seedance-2-6-261215"}`。也可将已知完整型号映射至 `ep-` 推理接入点。管理端「测试 → 连接检查」仅以 `GET` 读取一条排队任务的列表结构，隐藏任务明细。测试成功只确认接口可读，不清除生成限流和错误状态。模型预设来自两地公开目录，实际权限以账号开通情况为准。推理 Key 不用于需要 Access Key 的[管理面模型列表](https://www.volcengine.com/docs/ark/list-foundation-models-api?lang=zh)。

### Seedance 价格和币种

方舟原生账号和[第三方视频供应商](#第三方视频供应商)识别出官方型号后即可使用内置价格。**系统设置 → 网关服务 → 中国模型计价币种 → 使用官网人民币价格** 对所有已接入的国产模型生效。默认开启，按人民币单价的数值直接扣减站内余额。关闭后采用 BytePlus 美元价。这个开关沿用 `cn_model_cny_pricing_enabled`，不进行汇率换算，也不改写历史账单。两地模型都遵循该设置。

下表是 2026-12-22 的在线推理单价，每一格按「无参考视频 / 有参考视频」列出每百万输出 token 的价格。仅有文字、图片或音频时取前一个数值。来源为[火山方舟官方价格](https://www.volcengine.com/docs/ark/model-pricing?lang=zh)与 [BytePlus 官方价格](https://docs.byteplus.com/en/docs/modelark/model-pricing)。运行时以[内置价格表](../backend/internal/application/billing/billing_seedance.go)和实际覆盖配置为准。

| 型号后缀 | 分辨率 | 人民币 | 美元 |
| --- | --- | ---: | ---: |
| `2-6-261215` | 720p | 70 / 42 | 11.70 / 7 |
| 同上 | 1080p | 77 / 46 | 12.80 / 7.70 |
| 同上 | 4K | 31 / 19 | 5.20 / 3.20 |
| `2-5-260628` | 480p、720p | 70 / 42 | 10.70 / 6.40 |
| 同上 | 1080p | 77 / 46 | 11.70 / 7 |
| 同上 | 4K | 31 / 19 | 4.70 / 2.90 |
| `2-5-flash-261115`、`2-0-260128` | 480p、720p | 46 / 28 | 7 / 4.30 |
| `2-0-260128` | 1080p | 51 / 31 | 7.70 / 4.70 |
| 同上 | 4K | 26 / 16 | 4 / 2.40 |
| `2-0-fast-260128` | 480p、720p | 37 / 22 | 5.60 / 3.30 |
| `2-0-mini-260615` | 480p、720p | 23 / 14 | 3.50 / 2.10 |

分组、渠道对公开名的显式定价优先。按次或按秒价格必须命中分辨率，不能自动补缺档。按 token 手工填写输出单价会覆盖整张分辨率价表，留空可沿用官方价格。`pricing.override_file` 对实际型号的 `output_cost_per_token` 覆盖内置输出价。型号未知、只有自定义名映射到不透明接入点、使用普通兼容中转（`relay`）等场景仍需配置价格。模型广场和默认价格接口显示 720p 无视频输入的参考价，媒体工坊按实际请求参数预估预留金额。分组和账号倍率仍按原配置执行。

余额模式先冻结，成功后按 `usage.completion_tokens` 和提交时的费率结算，差额解冻。冻结按分辨率档位的最大像素数 × 24 帧/秒 × 计价时长 ÷ 1024 加 10% 余量。输入参考视频时额外计入该系列允许的输入视频总时长上限。自动时长按型号输出上限预留。实际扣款不超过冻结额，上游未返回有效用量时沿用冻结额。失败、取消和过期释放冻结。订阅模式沿用提交时的预估计费，简单模式只记录用量。

| 客户端操作 | 方舟通道的首批能力 |
| --- | --- |
| `POST /v1/images/generations`、`/v1/images/edits` | 文生图与参考图编辑。支持 JSON、multipart 参考图、`size`、单张和 `url` / `b64_json`。可选 `stream:true` 获取 SSE 结果。遮罩和多张返回字段错误。 |
| `POST /v1/videos/generations` | 文字、首尾帧和多模态参考。映射 `prompt`、`images`、`reference_images`、`videos`、`audios`、`aspect_ratio`、`duration`、`resolution`。可用 `stream:true` 通过 SSE 获取同一个任务回执，随后按 ID 查询。 |
| `GET /v1/videos/{id}`、`/content` | 用提交时的原账号读取状态。客户端始终使用网关任务号，状态返回受保护的内容路径。内容端点在完成结算后默认返回 302，指定 `?response_format=url` 则以 JSON 返回签名地址。处理中或失败返回 409。 |

多模态生成和已核验归属的视频状态查询沿用 Images 的保活设置。非流式响应默认每 15 秒刷新一个换行，客户端最终解析一个 JSON 对象。流式生成在准入等待前先发送 `data: {}`，默认每 10 秒刷新心跳；同步上游的最终 JSON 作为一条 SSE 数据发送，随后发送 `[DONE]`。首个心跳会提交 HTTP 200，之后的错误写入对应的 JSON 或 SSE 内容。两项间隔分别由 `gateway.image_nonstream_keepalive_interval` 和 `gateway.image_stream_keepalive_interval` 控制，设为 0 关闭对应心跳。携带 `X-Codex-Image-Turn-Id` 的请求沿用 Images 客户端约定，跳过非流式填充。取片端点直接返回跳转或视频字节。

兼容中转为生图请求启用上游 SSE。方舟按映射后的模型名对 Seedream 4 系列、5.0 lite 请求上游 SSE，并在收到完成事件后交付图片及用量。其余模型及无法识别的不透明接入点 ID 使用同步上游响应，下游保活仍有效。网关发给客户端的心跳只能延长这一侧代理的空闲等待，上游代理的等待时间取决于厂商实际发出的数据。

### 方舟原生任务协议

多模态分组还提供方舟原生的视频任务入口，供火山 Ark SDK 或已按 Ark 协议编写的客户端直接调用：`POST /api/v3/contents/generations/tasks` 创建，`GET /api/v3/contents/generations/tasks/{id}` 查询，`DELETE /api/v3/contents/generations/tasks/{id}` 取消或删除；`/v1/contents/generations/tasks` 是同一入口的别名。Ark SDK 的 Base URL 改为 `$SUB2API_BASE_URL/api/v3` 即可。其它分组平台返回 404；组合分组暂不提供此入口。

- 请求体保持方舟格式。支持 `model`、`content[]`（`text`、`image_url` 的 `first_frame` / `last_frame` / `reference_image`、HTTPS `video_url` 的 `reference_video` 与 `audio_url` 的 `reference_audio`），以及 `duration`、`resolution`、`ratio`、`seed`、`camera_fixed`、`watermark`、`generate_audio`、`return_last_frame`、`output_format`。音频支持 HTTPS 或 WAV、MP3 的 data URL。需要文字提示词，不接受账号级 `asset://` 素材和草稿任务号。参数组合还须符合[方舟](https://www.volcengine.com/docs/82379/1520757)或 [ModelArk](https://docs.byteplus.com/en/docs/ModelArk/1520757) 的具体型号限制。
- 会改变计价或任务交付的字段一律拒绝：`frames`、文本中的 `--dur` / `--rs` 等参数指令、`callback_url`、`service_tier`、`execution_expires_after`，以及未列出的字段。回调会在不经网关查询的情况下交付结果，离线档可能超过冻结有效期。
- 调度、媒体生成权限、内容审核、余额冻结、归属绑定和结算复用多模态视频路径。所有文字按顺序拼接，图片同时进入审核。优先调度方舟账号，找不到时按[互转规则](#方舟与第三方视频互转)选择第三方。
- 创建只返回网关任务号。查询到 `succeeded` 时先完成结算，再按实际来源返回 `content.video_url`。重复查询不重复扣费。确认失败、过期或取消后释放冻结。
- `DELETE` 只对原账号为方舟的任务开放。网关先查询上游状态，完成任务先结算，失败任务先释放冻结。运行中返回 409，排队中在方舟确认取消后释放冻结。任务已删除后重复 `DELETE`，冻结记录已结算或已释放即返回 200。第三方任务返回 400，继续用原任务号轮询。
- 不开放上游任务列表：共享账号的列表会泄露其他用户任务。

迁移 392 给 SQL 管理的 `video_balance_holds` 追加 `reserved_output_tokens`，旧记录为 0 时沿用旧算法。所有媒体节点升级并刷新调度快照后再启用新账号或新计价。已提交任务的 ID 记录了提交时的协议。余额模式能从冻结记录恢复任务归属，订阅和简单模式沿用现有 Redis 归属绑定及有效期。保留原账号及上游地址至任务结束。回退旧二进制前先排空方舟任务，保留新增列。

## 失败与安全边界

异步图片/视频的“已受理”不等于生成完成，页面必须轮询终态并处理失败、取消和超时。受保护媒体读取必须走认证请求或受控签名 URL，不能把 access token 拼进资源地址。模型列表中的未知能力应回退到本地化未知状态，不能拼接未经验证的翻译 key。

能力缓存不可在应用启动时为匿名用户强制请求管理员接口；它应在实际媒体或管理场景按需加载。请求模板和媒体配置的 JSON 大小、字段和 URL 校验由后端 handler/service 执行，前端校验只用于交互反馈。

Responses 编辑图片的 `input_image.image_url` 和 `input_image_mask.image_url` 只下载公开 HTTP(S) 地址；是否接受 HTTP 继续遵循 `security.url_allowlist.allow_insecure_http`。私网、回环、链路本地、元数据及共享地址始终拒绝，管理员配置的 `allow_private_hosts` 不适用于这些用户输入。下载器校验全部 DNS 结果、固定连接 IP，并对重定向逐跳校验；保留本地 `/generated/`、base64 data URL 和账号 `file_id` 输入。每次远程下载总超时为 30 秒，原有大小上限继续生效。HTTP/HTTPS 代理需要允许对目标图片端口建立 CONNECT 隧道；SOCKS 代理使用固定 IP。验证及影响说明见 [安全修复记录](SECURITY_REVIEW_RESPONSES_IMAGE_SSRF_20261006.md)。

## 事实源与验证

- 前端入口见[渠道管理](../frontend/src/features/admin-channels/README.md)、[自定义模型](../frontend/src/features/custom-model-config/README.md)和[媒体工坊](../frontend/src/features/media-studio/README.md)。
- 后端入口：`backend/internal/transport/http/handler/admin/custom_model_config_handler.go`、`media_studio_handler.go` 与对应 application service。
- 异步图片接口：[异步图片任务](ASYNC_IMAGE_TASKS.md)；通用模型、账号和计费链路：[关键请求链路](REQUEST_LIFECYCLES.md)。

从仓库根目录执行：

```sh
(cd backend && go test -tags=unit ./internal/application/catalog ./internal/application/media ./internal/application/gateway ./internal/application/routing ./internal/transport/http/server/routes -run 'CustomModel|MediaStudio|Video|Channel')
(cd backend && go test -tags=unit ./internal/transport/http/handler/admin -run 'TestCustomModel|TestChannel')
(cd frontend && pnpm exec vitest run src/features/admin-channels src/features/custom-model-config src/features/media-studio)
```

新增能力、模板字段或媒体模式时，同时更新 DTO、管理端设置、用户模型列表、错误处理、计费和流式/异步测试。

### 第三方视频请求格式

供应商的[接口文档](https://clmm-mall.top/doc/index.html#sec-2-1)要求每次提交包含 `resolution`，以及以 `seconds` 表示的实际时长。本站在准入完成后发送已定价的分辨率和秒数，出站不会用像素 `size` 替代分辨率，也不根据模型名自动发送 `seconds=1` 占位。兼容客户端传入的 `size` 与 `mySeconds` 会先校验并归一化。缺少任务号的提交响应会报告失败，不创建无任务号的轮询。
