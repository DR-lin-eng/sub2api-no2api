# 媒体上游协议

`video_bridge.go` 在方舟与第三方视频的创建格式之间转换可表达的字段。`protocol.go` 通过任务号保留上游协议与取片方式。`ark_videos` 仅表示 Videos 客户端调用方舟后的任务，账号配置仍使用 `ark`。详见[互转规则](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#方舟与第三方视频互转)。

`third_party_video` 为[第三方视频供应商](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#第三方视频供应商)使用异步 `/v1/videos` 协议。`third_party_video_input.go` 统一参考链接和时长参数，按映射后的模型约束确定计费单位。`third_party_video.go` 负责出站 JSON 和任务状态转换。签名成片地址只交给网关的认证反代，查询没有地址时保持处理中。

多模态分组从所选账号的 `credentials.media_protocol` 选择出站协议。未设置或设置为 `relay` 时使用兼容中转，`ark` 使用火山方舟原生接口。入口、账号权限、凭据、限流、用量和结算由网关负责。新增原生协议在本包实现 `Driver` 的操作路径、请求转换和视频任务解码，并在 `Select` 登记。

方舟支持文生图、带参考图的编辑、文生视频、首尾帧和多模态参考视频。图片生成和编辑都提交到方舟图片接口，支持流式上游的模型可以提前发送事件。兼容客户端可选择 JSON 或 SSE 获取图片和视频任务回执。视频提交、查询、取消和取片使用方舟任务接口。只有通过归属与结算检查才能从原生查询或兼容取片端点取得签名地址。

`seedance.go` 维护火山方舟与 BytePlus ModelArk 的官方型号、时长、分辨率和参考素材映射。`ark_native.go` 校验两种入口最终提交的原生内容。默认价格由 [billing](../../application/billing/README.md) 按输出档位与视频输入判定。账号配置、保活间隔和升级顺序见[媒体工坊文档](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md)。
