# Upstream account adapters

| 目录 | 职责 |
| --- | --- |
| `openai/` | OpenAI OAuth、token、quota、usage 推送/同步和模型能力刷新 |
| `claude/` | Claude OAuth 与 token provider/refresher |
| `grok/` | Grok OAuth、配额和协议适配 |
| `antigravity/` | Antigravity OAuth、配额、消息转发与重试 |
| `gemini/` | Gemini OAuth、配额、缓存内容与消息/原生转发 |
| `cnprovider/` | 国内及模型路由平台的账户余额、套餐与额度探测 |
| `ollama/` | Ollama 官方用量页面、会话设置和按活动调度的刷新 |
| `vertex/` | Vertex 服务账号与上游传输支持 |
| `refresh/` | 提供者无关的刷新锁、版本、凭据保存及上下文 |

各适配器不导入旧 service 门面。共享模型与端口归 domain/ports；跨提供者的请求转换归相邻 protocol；WebSocket 连接与协议状态归 openaiws。后台扫描和节流由 tokenrefresh 负责。
