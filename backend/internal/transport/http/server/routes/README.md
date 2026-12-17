# Routes

路由层只声明路径、方法、中间件和 handler 绑定。

| 文件 | 路由域 |
| --- | --- |
| `admin.go` | `/api/v1/admin` |
| `auth.go` | 登录、OAuth 和会话 |
| `oauth2_provider.go` | 对外 OAuth2 授权、token、userinfo 和撤销 |
| `gateway.go` | LLM、OpenAI/Codex、图片和兼容入口 |
| `payment.go` | 支付与回调 |
| `user.go` | 用户侧 API |
| `common.go` | 健康检查和公共路由辅助 |

新增路由必须放入所属域文件；不要在路由闭包中实现业务逻辑。

`mcp.go` registers explicit-opt-in management MCP and path-based OAuth discovery; the existing root OAuth2 issuer remains separate.

`gateway.go` 中的文件上传、删除与根路径别名使用原 API Key 和分组准入。上传没有模型，multipart 输入由暂存器流式校验。模型权限、审核和费用在 Responses 引用时检查。
