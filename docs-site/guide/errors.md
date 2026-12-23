# 错误处理

先查 HTTP 状态，再读协议错误体。已经开始输出的 SSE 还要检查最后一个有效事件。以下是四种常见结构。

<ol class="steps">
  <li><strong>记录请求</strong><br>时间、模型、端点与 ID</li>
  <li><strong>判断阶段</strong><br>发送前、流中或任务轮询</li>
  <li><strong>读取错误</strong><br>状态码和错误字段</li>
  <li><strong>决定下一步</strong><br>修正、等待或查原任务</li>
</ol>

## 错误响应结构

::: code-group

```json [OpenAI 兼容端点]
{
  "error": {
    "type": "invalid_request_error",
    "message": "Model \"foo\" does not exist or is not available for this group",
    "code": "model_not_found",
    "param": "model"
  }
}
```

```json [Anthropic 兼容端点]
{
  "type": "error",
  "error": {
    "type": "authentication_error",
    "message": "Invalid API key"
  }
}
```

```json [Gemini 原生接口]
{
  "error": {
    "code": 401,
    "message": "Invalid API key",
    "status": "UNAUTHENTICATED"
  }
}
```

```json [鉴权层]
{
  "code": "INVALID_API_KEY",
  "message": "Invalid API key"
}
```

:::

`code` 和 `param` 只在部分错误中出现。鉴权层的错误码见[认证](/guide/authentication#鉴权与计费检查)。

通用的解析方式：先看 HTTP 状态码，再依次尝试读取 `error.message` 和顶层的 `message`。

## 状态码

| 状态码 | 含义 | 建议处理 |
| --- | --- | --- |
| 400 | 请求参数或请求体不合法 | 按错误信息修正请求，不要原样重试 |
| 401 | 缺少 Key，或 Key 无效、已停用 | 检查 Key 和请求头 |
| 403 | Key 过期、余额不足、无订阅、IP 受限或分组不可用 | 检查账户状态和 Key 设置 |
| 404 | 路径不存在，或当前分组不支持该端点或模型 | 对照[分组与端点的对应关系](/guide/overview#分组决定可用端点) |
| 413 | 请求体超过站点设置的上限 | 减小请求体，例如压缩图片 |
| 429 | 触发限速、并发上限，或额度用完 | 按 `Retry-After` 等待后重试；额度用完时不要重试 |
| 500 | 网关内部错误 | 稍后重试，持续出现请联系站点管理员 |
| 502 | 上游返回了错误或无效响应 | 退避后重试 |
| 503 | 暂无可用的上游账号，或服务过载 | 退避后重试 |
| 504 | 上游响应超时 | 退避后重试，或改用流式、异步端点 |

## 什么时候先查原结果

| 现象 | 处理方式 |
| --- | --- |
| 视频查询 409 | 先用原任务号查状态，运行中的方舟任务无法取消 |
| 视频理解 422 | 核对[读取方式与兼容账号](/api/video-input)，不要重复上传原片 |
| 批量图片下载 410 | 输出已删除或过期，查本地原件。重新生成会产生新费用 |
| SSE 已返回 200 后失败 | 记录最后一个成功事件和终止错误，检查是否已输出工具参数或内容 |
| 支付或管理写请求超时 | 查原订单或业务标识，参照[幂等与对账](/develop/payments)操作 |

## 重试建议

- 对允许重复的请求，遇到临时性 429（限速类）、500、502、503 或 504 时可考虑重试。工具执行、写入和已开始生成的任务先查原结果。
- 使用指数退避并加入随机抖动，例如 1 秒、2 秒、4 秒，最多 3 到 5 次。
- 响应带有 `Retry-After` 时，以它为准。
- 图片和视频的提交请求不要盲目重试，重复提交会生成并计费多次。先用任务号查询状态。

## 请求追踪

向站点管理员反馈问题时，如果收到 `X-Client-Request-ID` 响应头，请提供这个值、请求时间与时区、模型名、状态码和脱敏后的错误信息。请移除密钥、Cookie 和用户内容。管理员可按[网关故障排查](/admin/troubleshooting)复现。
