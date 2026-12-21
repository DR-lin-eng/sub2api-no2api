# 视频理解

## 推荐的无暂存接入

按 [OpenAI 官方视频理解指南](https://developers.openai.com/zh-Hans/api/docs/guides/tools-video-understanding)，当前原生视频理解使用 GPT-6.3 Astra。调用方持有原始视频并处理工具调用。网关无需接收、保存或解码 MP4，也不需要按视频绑定网关副本。模型仍会收到调用方返回的画面与音频。

将下列请求发往 `POST /v1/responses`。分组需要具备支持原生 Responses 和该模型的 OpenAI API Key。自定义兼容上游也须实际支持该协议。普通 JSON 和 SSE 都可以使用，流式时收齐本轮输出再执行工具。

```json
{
  "model": "gpt-6.3-astra",
  "store": false,
  "include": ["reasoning.encrypted_content"],
  "tools": [{"type": "video_read", "execution": "client"}],
  "input": [{
    "role": "user",
    "content": [
      {"type": "input_video_reference", "execution": "client", "video_id": "clip-01"},
      {"type": "input_text", "text": "指出镜头切换的时间，并解释前后发生了什么。"}
    ]
  }]
}
```

1. 应用用不透明的 `video_id` 查找自己有权读取的视频。模型请求元数据时，以相同 `call_id` 返回 `video_metadata_call_output`，包括时长、画面尺寸、帧率和是否有音频。
2. 对 `video_read_call`，按模型指定的时间区间、裁剪、尺寸和帧率提取片段。将同一调用的帧和音频合并到一个 `video_read_call_output`。保持时间戳递增，保留模型返回的 `compression`。没有所需媒体时，按官方说明返回原因，避免泄露本机文件路径。
3. 将本轮完整 `output` 和按顺序匹配的工具结果追加到原 `input`。保持相同的模型和工具，继续请求，直到得到答案。使用无状态流程，省略 HTTP `previous_response_id`。可参考[官方 Python 客户端示例](https://github.com/openai/openai-python/tree/main/examples/responses/client_side_video_understanding)。

### 控制带宽和内存

客户端只发送被请求的帧与音频，使用内嵌 JPEG/PNG 和音频数据 URL。网关不下载视频链接。每次提交最多 64 帧，包含重放历史，且受网关和反向代理的请求体上限约束。应用应限制累计字节、轮数及超时，超过预算时用简短的工具结果请求更短片段。帧经过现有图像审核流程。每次请求按上游实际用量结算，历史重放也可能产生费用。

要在部署上禁止所有本机 MP4 暂存，合并以下字段到现有 `gateway` 段并重启所有实例。禁用暂存优先于账号和渠道的显式启用，客户端读取仍然可用。

```yaml
gateway:
  codex_video_read_staging_disabled: true
  codex_video_read_bridge_enabled: false
```

## 兼容上游服务端读取

上游 #9496 的直连 OpenAI OAuth 桥接先收文件，推理时才选择账号。客户端只给出服务器文件 ID，网关需暂时持有原片。此路径使用上游抽帧，仅提供画面。官方 API 的客户端工具协议不能直接推定为 ChatGPT OAuth 的能力。

- 默认两个配置项均为 `false`。允许暂存的部署中，直连 OAuth 按账号 `extra.codex_video_read_bridge`、渠道 `features_config.codex_video_read_bridge.openai`、全局 `gateway.codex_video_read_bridge_enabled` 的顺序决定。管理端可设置跟随、开启、关闭，批量编辑还可保持原值。
- 用同一网关密钥上传 `multipart/form-data` 到 `POST /v1/files`，字段为 `purpose=user_data` 和一个 `file`。将示例的两处执行模式改成 `server`，引用改用上传返回的 `file_id`，省略 `video_id`。仅支持非流式单文件、单工具且不带续链、后台执行或压缩的请求。用完通过 `DELETE /v1/files/{file_id}` 释放。两条文件路由同时提供去掉 `/v1` 的别名。
- 每实例暂存总额 128 MiB，单文件 32 MiB，单用户跨密钥累计 64 MiB，单用户最多 64 份，15 分钟过期，上传总限时 2 分钟。处理阶段另设 128 MiB 共享工作预算和 8 个执行名额。每个请求最多 4 次抽帧、5 轮推理。预算只覆盖被跟踪的缓冲区，进程实际峰值还包括 HTTP、JSON、审核和运行时分配。
- 多副本须确保上传、推理、删除落到同一实例。不要记录认证头。重启会丢失暂存文件。文件按用户和密钥隔离，删除时仍检查身份。已被读取的文件在最后一个读取结束后释放额度。删除本机文件不保证上游同时删除副本。
- 直连 OAuth 的同次服务端请求按每轮的上下文和档位计价，按次定价只计算一次。启用按模型预留时，沿用原有估价上限。上传后出现失败不会跨账号重放，已取得的用量仍需结算。

### OAuth 上传前检查

向工作区、Team、Business、Free 等账号发送原片前，先调用 MCP `tools/list` 查找 `video_understanding.video_view`。Plus、Pro 和缺少套餐标记的账号首次不增加探测请求。空目录与明确的工具不存在错误仅影响服务端视频调度，不暂停文本请求。每个实例按账号、上游身份和套餐缓存结果，支持时保留 30 分钟，不支持时保留 15 分钟，最多 2,048 项。账号编辑触发本机缓存失效。超时、不可用或分页异常不会写入不支持记录。

预检先尝试无会话查询，必要时初始化会话并清理。每页最大 8 MiB，最多 8 页，探测超时 15 秒。上传前的能力跳过独立于普通换号预算，最多跳过 64 次。没有兼容套餐时返回 422，已有的限流错误优先。上传后才发现工具不可用时停止处理、保留已报告用量，下次请求跳过该账号。API Key 中继保留上游返回的 422 及经清理的错误信息。

### API Key 中继

当另一个网关能接收 MP4 并执行服务端读取时，在管理端创建或编辑 OpenAI API Key 账号，进入 OpenAI 设置，显式启用「视频读取桥接」。这会把原片、清理后的文件名和请求内容发送到该账号配置的上游。仅对已确认支持 Files 上传、删除和非流式 Responses 服务端读取的可信上游开启。抽帧和帧审核由接收原片的上游负责，本地仍执行请求审核、并发和计费准入。普通 Responses 支持标志不能证明上游具有视频能力。

- 账号写入布尔值 `extra.codex_video_read_bridge=true` 后才可参与，缺省关闭。兼容旧字段及嵌套配置。全局或渠道开启不会自动启用 API Key。部署级禁用暂存对两类账号均生效。仅支持 Chat、排除文本能力的账号、影子账号和 Spark 模型不参与中继。
- 客户端沿用上述服务端上传、请求和删除流程。网关按账号基础地址构造 Files 与 Responses 地址，三个上游操作使用相同账号和代理，禁止跟随重定向。中继链的每一跳都需要正确的实例亲和，配置时避免回指本站。
- 文件接口不支持或暂存容量不足时，可在取得文件 ID 前按原预算换号。取得有效上游 ID 后，只替换请求中已经过归属校验的文件引用。推理失败不换号，断开后有界等待用量，按上游汇总结果结算一次。成功、失败或断连后均尝试删除上游文件，限时 5 秒。未返回有效 ID、清理超时或上游拒绝删除时，请按该上游的保留策略处理残留文件。调用方仍需删除本站暂存。
- 批量编辑可保持原值、启用或禁用。混选 OAuth 与 API Key 时选择跟随会清除账号覆盖，OAuth 恢复继承，API Key 关闭中继。

## 升级

上线前核查已有 API Key 的 `codex_video_read_bridge`、`codex_video_read_bridge_enabled` 及 `extra.openai` 下的同名字段。旧版忽略的显式真值在新版会生效。先关闭不应转存的账号，待所有网关和调度写入节点更新、快照刷新后再按需开启。混跑期旧节点只支持原有路径，避免跨版本分发同一文件的请求。

回退前关闭中继，暂停新上传，排空在途请求和结算，清理暂存。重启无法恢复本地文件。无需回退 SQL。重新升级时再核对旧字段和缓存。参见[原始桥接](reviews/upstream-sync-20261217-followup/README.md)和[中继审查](reviews/upstream-sync-20261218/README.md)。
