# Codex 实时语音

本页对应项目适配的 Codex CLI WebRTC 与 V3 Sideband 流程。先完成 [Codex 文本接入](/clients/codex)，再单独检查语音创建、控制连接和音频。普通文本请求成功不能证明语音已开通。

<ol class="steps">
  <li><strong>创建通话</strong><br>HTTP 发送 SDP 和 session</li>
  <li><strong>建立控制连接</strong><br>按 Location 建立 WS</li>
  <li><strong>交换音频</strong><br>客户端直接走 WebRTC</li>
  <li><strong>结束通话</strong><br>核对时长和模型用量</li>
</ol>

## 管理员准备

在 OpenAI 分组里开启 **允许访问 Live**，绑定有可用语音能力的普通 OpenAI OAuth 账号。上游 API Key、个人访问令牌、Agent Identity 和 SIWC 不参与这个 Live 通道。若使用组合组，语音模型要路由到 OpenAI 并开放 Live。检查可用模型清单是否允许 `gpt-live-1-codex`。

## CLI 配置

编辑本机 `~/.codex/config.toml`。先备份并保留原有任务模型。下面的前两项放在第一个 TOML 表之前，已有同名 provider 时合并字段。示例使用[快速开始](/guide/quickstart)中的 `SUB2API_API_KEY`。如果沿用原有 `OPENAI_API_KEY`，对应修改 `env_key` 即可。

```toml
model_provider = "sub2api"
experimental_realtime_ws_base_url = "https://api.example.com/v1"

[model_providers.sub2api]
name = "Sub2API"
base_url = "https://api.example.com/v1"
env_key = "SUB2API_API_KEY"
wire_api = "responses"
requires_openai_auth = false
```

按仓库对照的 CLI 0.160.1 流程，用 `/voice` 选择声音，F8 开始或结束通话。其他版本请对照客户端实际选项。显式配置 Sideband 地址，避免只改任务 provider 后语音控制仍连到别处。检查本机麦克风授权和到上游媒体服务的网络。

## 协议与验收

<Endpoint method="POST" path="/v1/live" />
<Endpoint method="GET" path="/v1/live/{call_id}" />
<Endpoint method="POST" path="/v1/realtime/calls" />

创建请求使用当前客户端生成的 `sdp` 和 JSON 对象 `session`，CLI 使用 multipart，也接受相应的 JSON 请求。成功时读取 `application/sdp` 响应体和 `Location` 头。后者给出当前通话的控制路径，GET 需升级为 WebSocket。音频由 WebRTC 直接交换，网关负责创建和控制协议。

| 创建入口 | 对应控制路径 |
| --- | --- |
| `/v1/live`、`/v1/realtime/calls` | `/v1/live/{call_id}` |
| `/live`、`/realtime/calls` | `/live/{call_id}` |
| `/backend-api/codex/realtime/calls` | `/backend-api/codex/{call_id}` |

通话不通时，先查创建响应及分组权限，再查反代是否保留升级头。控制连接正常但无声音时，核对音频设备、麦克风授权和客户端到媒体服务的网络。不要把原始 SDP、凭证或完整通话 ID 放进公开工单。

## 分钟费用

项目按服务端时长折算分钟。按基础每分钟 0.05 美元举例，30 秒为 0.025 美元，90 秒为 0.075 美元，再应用适用倍率。语音用量的 `request_type` 和 `billing_mode` 为 `live`，Token 为 0。语音触发的模型任务另计 Token。

一次短通话结束后检查[使用记录](/guide/usage)与待结算状态。重启或回退前先停止新语音、结束会话并处理剩余结算，保留 Redis 中的待处理状态。详见[项目语音协议和结算说明](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/CODEX_VOICE.md)。
