# Media Studio

媒体工坊 feature 提供图片、视频与模型对话（含视觉问答和文档分析）能力的用户端工作台。

[第三方视频供应商](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#第三方视频供应商)通过模型限制 `video_provider` 提供固定分辨率、时长范围和参考素材要求。`MediaStudioReferenceLink.vue` 接受公网素材链接，浏览器不向外站发起预览请求。图片和视频类型提供可选的[外部图床入口与直链教程](../../../../docs-site/guide/studio.md#links)，只打开固定网址，不传递草稿或自动上传。取片失败或轮询超时时保留任务号，继续查询原任务。

- `presentation/pages/MediaStudioPage.vue`: 按已登录用户 ID 挂载独立工作区，切换账号或登出时卸载旧工作区并中止进行中的流式对话与视频生成请求。
- `presentation/widgets/`: `MediaStudioWorkspace` 组合创作面板、会话与作品库；`MediaStudioCanvas` 拆分为 `MediaStudioMessageList`、`MediaStudioComposer`、`MediaStudioModelMenu`、`MediaStudioAdvancedParamsPopover`、`MediaStudioLightbox`；`MediaStudioGallery` 每页最多 12 个作品，仅加载当前页的素材，仅归档图片/视频结果。
- `presentation/utils/`: `mediaStudioFormatters.ts` 复用费用/耗时/错误分类格式化（与 `MediaStudioJobBar` 共享）；`mediaStudioMarkdown.ts` 基于 `marked` + `DOMPurify` 安全渲染对话 Markdown。
- `presentation/composables/`: `useMediaStudioController` 作为统一门面，拆分为 `useMediaStudioRouting`（模式/分组/Cookie 会话/模型属性与跨模态切换）、`useMediaStudioSessions`（历史会话与 IndexedDB 回填）、`useMediaStudioMediaAttachments`（参考素材上传与缓存）、`useMediaStudioSubmission`（流式对话含推理强度与视觉问答 / 图片 / 视频提交与重试）、`useMediaStudioJobs`（任务轮询）与 `useMediaStudioCostEstimate`（费用预估）。
- `data/datasources/`: gateway 协议（统一采用 `HttpOnly` Cookie + `X-Media-Studio-Session: 1` 鉴权，不向浏览器暴露托管 API Key）、浏览器素材转换及按用户隔离的 IndexedDB。所有存储操作在发起时捕获 owner ID，无身份时拒绝读写。

对话附件由 `useMediaStudioChatAttachments` 负责草稿、校验、缓存与恢复，`mediaStudioChatRequest` 组装本轮及历史内容。`mediaStudioChatDocuments` 维护文件类型和大小限制，`mediaStudioOfficeText` 仅在读取 Office 文件时加载。预览用纯文本显示提取结果。文件正文不写入 localStorage，也不进入作品库。详见[对话附件](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#对话附件)。

图片生成和编辑继续提交既有图片 API。后端媒体配置通过 `openai_images_protocol` 宣告 App 或原生协议能力；
新版 App 分组隐藏其未声明支持的原生尺寸、质量和复杂度，并将模型名明确展示为路由/计费标识。
仅包含原生账号的 OpenAI 分组保留原生控件。模板和重试仍保留各自所属的参数 owner。
App 流恢复由后端负责，没有新增客户端异步任务入口；版本选择与限制见 [App 生图](../../../../docs/CHATGPT_APP_IMAGES.md)。
视频继续提交上游任务、轮询及认证读取内容，完成后将 Blob 写入浏览器缓存。参考素材在浏览器编码，随生成请求提交；
[渠道视频模型规则](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#渠道视频模型规则)与协议限制共同决定可用素材、提示词和生成参数。输入区展示公开备注。切换模型和重试时复查整份草稿。上限为单个内嵌素材 20 MiB、每次 32 MiB，图片、视频和音频分别最多 50、10、10 个。公网 URL 不由浏览器或网关下载探测，远端实际类型和大小仍交给上游验证。

后端为已识别的原生 Seedance 型号返回 `video_resolutions` 和 `max_video_seconds`，控制可选的 4K 与 30 秒规格。预估金额和币种来自服务器。浏览器可上传图片、WAV 或 MP3，参考视频需通过[视频 API](../../../../docs/MEDIA_API.md) 提供 HTTPS 地址。

方舟任务成功后先展示实际结算金额。浏览器向网关请求已结算任务的签名地址，再以不带凭据的请求下载视频。跨域预览受限或视频过大时，可以打开供应商原片。签名地址不写入本地历史。轮询或取片中断时沿用原分组和任务号，避免重新下单。

GPT Image 2.6 的原生通道提供 SVG/GIF 格式、GIF 帧数和帧时长、可选 SVG 作者与推理强度；参数随生成、编辑、预估、历史和重试保留。SVG 仅支持无参考图的单文件生成，ChatGPT App 分组隐藏原生格式控件。开启实际张数计费时 GIF 按帧计费，Token 计费保留上游实际用量。

GPT Image 2.6 提供独立复杂度选项及 `xhigh`/`max` 质量；参数随历史和重试保留，并参与既有模板覆盖规则。GIF/SVG 结果保留真实 MIME 和下载后缀，SVG 通过图片元素展示。模型目录、参数边界及作者计费见 [2.6 适配说明](../../../../docs/GPT_IMAGE26.md)。

会话与提示词使用按用户区分的 localStorage key，生成素材、参考 Blob、作品库使用同用户独立 IndexedDB。不得读取或把旧的无用户归属历史自动分配给当前用户。localStorage 仅保存素材 cacheKey，不保存媒体字节或 API Key。最多保留 20 条历史会话及每会话 100 条消息；淘汰时清理对应缓存。作品库独立保留至多 100 个作品、512 MiB，并保留删除排除记录，避免已删除作品被会话补录复活。上游只提供 URL 且浏览器不能读取时保留外部引用，其有效期由上游决定。

费用预估明确返回图片或视频缺价时，创作区显示完整的本地化配置提示并暂停提交。仅预估不可用的 Token 计费模型继续允许生成，服务端仍负责真实准入与结算。第三方视频账号的未注解目录遵循视频驱动边界，不因模型名称展示无法调用的图片控件。
