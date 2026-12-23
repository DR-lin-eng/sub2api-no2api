# 概览

Sub2API 是一个 AI API 网关。你在站点控制台创建 API Key 并选择分组，之后用这把 Key 按上游厂商的原生协议发请求，网关负责鉴权、选择上游账号、转发和计费。

第一次使用可先看[创建与管理密钥](/guide/keys)，再按[快速开始](/guide/quickstart)发送请求。负责站点配置的管理员请看[管理员手册](/admin/start)和[厂商接入图解](/admin/providers/)。

## 按使用场景开始

<ol class="steps">
  <li><strong>进入站点</strong><br>核对登录身份和权益</li>
  <li><strong>找到模型</strong><br>比较分组和计价单位</li>
  <li><strong>领取 Key</strong><br>确认平台、额度和端点</li>
  <li><strong>验证结果</strong><br>查回复、终态与实际扣费</li>
</ol>

| 想完成的事 | 教程 |
| --- | --- |
| 第一次进入用户控制台 | [注册与登录](/guide/account) → [模型广场](/guide/models) → [创建 Key](/guide/keys) |
| 用网页完成创作 | [媒体工坊](/guide/studio)、[图床与图生视频](/guide/studio#links)、[批量生图](/guide/batch) |
| 核对权益 | [充值订单](/guide/orders)、[订阅与兑换](/guide/subscriptions)、[用量核对](/guide/usage) |
| 根据控制台路径找帮助 | [按功能查找](/guide/directory)，也可以直接输入菜单名 |
| 维护站点或接入自有系统 | [管理员入门](/admin/start)、[管理 API](/admin/)、[OAuth2 与 MCP](/develop/) |

## 网关地址

本文档的示例统一使用占位地址 `https://api.example.com`。在左侧栏的「示例中的网关地址」填入你的站点地址后，全站示例会自动替换。站点运营者也可以在分享链接后追加 `?base_url=https://你的域名`，读者打开时即已替换。

不同协议使用的前缀如下：

| 协议 | 前缀 | 典型客户端 |
| --- | --- | --- |
| OpenAI 兼容 | `https://api.example.com/v1` | OpenAI SDK、Codex CLI |
| Anthropic 兼容 | `https://api.example.com`（SDK 自动追加 `/v1/messages`） | Anthropic SDK、Claude Code |
| Gemini 原生 HTTP | `https://api.example.com/v1beta` | Google GenAI SDK 自动加版本前缀时只填站点根地址 |
| Antigravity 专用 | `https://api.example.com/antigravity` | 只调度 Antigravity 账号的 Claude / Gemini 客户端 |

`/v1` 下的多数端点还提供不带前缀的别名，例如 `/chat/completions`、`/responses`、`/models`，方便只允许填写根地址的客户端。

## 分组决定可用端点

分组平台、模型权限和实际账号能力共同决定可用端点。同平台的标准计费分组可按顺序设为[主分组与备用分组](/guide/keys)。需要跨平台按模型选路时，使用[组合分组](/admin/composite)。

| 分组平台 | 文本端点 | 媒体端点 |
| --- | --- | --- |
| Anthropic、Antigravity | Messages、Chat Completions、Responses | 无 |
| OpenAI | Messages、Chat Completions、Responses、Embeddings | 图片、异步图片（需管理员启用） |
| Grok | Messages、Chat Completions、Responses | 图片、异步图片（需管理员启用）、视频 |
| Kimi、智谱、DeepSeek、MiniMax | Messages、Chat Completions、Responses，按账号能力转换 | 无 |
| OpenCode、Command Code、Cline、Ollama Cloud | Messages、Chat Completions、Responses，实际出站协议按账号和模型选择 | 无 |
| Gemini | Gemini 原生接口、Messages、Chat Completions、Responses | 批量图片（需管理员启用） |
| 多模态 | 无（返回 404） | 图片、视频、[方舟原生任务](/api/ark) |
| TypeSafe / Jev | [SystemOne](/api/decisions#systemone) | 无 |
| 组合分组（Composite） | 按请求模型和端点解析到具体平台 | 取决于解析结果及该端点支持范围 |

具体能力随通道变化。OpenAI 可以另外检查 [Decisions](/api/decisions)、[视频理解](/api/video-input)、[Live 语音](/api/voice)和[独立搜索](/api/search)。Grok 可以使用 [X Search](/api/search#grok-x-search)。Gemini 还支持[交互续接与缓存](/api/gemini-context)，Ollama Cloud 可按账号声明使用 [System One](/api/decisions#systemone)。

不确定自己的 Key 属于哪种分组时，调用 [`GET /v1/models`](/api/models) 查看可用模型，或调用 [`GET /v1/api-key-groups`](/api/usage#查询可用分组) 查看分组的平台类型。

## 下一步

- [快速开始](/guide/quickstart)：发出第一个请求。
- [认证](/guide/authentication)：三种传 Key 的方式和常见鉴权错误。
- [端点总览](/api/)：所有可用路径。
