# Domain

领域层保存不依赖 HTTP、数据库或运行配置的值对象和纯规则。

| 文件/目录 | 作用 |
| --- | --- |
| `account*.go`、`user.go`、`group*.go`、`api_key*.go`、`proxy.go` | 共享实体、账号能力和纯映射/额度规则 |
| `gateway_service.go`、`openai_gateway_service.go` | 跨协议结果、用量和错误值对象 |
| `setting*.go`、`ops*.go` | 持久设置与观测的值对象；IO 由应用 owner 负责 |
| `announcement.go` | 公告领域规则 |
| `constants.go` | 稳定领域常量 |
| `platforms.go` | 具体平台静态清单：网关族、CN/多协议/按模型路由成员关系；行为仍归各平台 owner |
| `account_ollama_cloud.go`、`ollama_cloud_models.go` | Ollama 账号模式、有限模型声明与默认目录；查价和准入由应用层处理 |
| `models_list_config.go` | 模型列表配置值 |
| `group_i18n.go` | 分组展示译文、语言优先级与缺失字段回退 |
| `openai_messages_dispatch.go` | 消息分发领域枚举 |
| `reasoning_effort.go` | reasoning effort 规范化 |
| `model/` | 共享领域模型 |
| `adminaccess/` | 管理员 API Key 的资源范围规则、来源 IP 白名单与请求上下文中的策略 |

领域代码不得导入 Gin、Ent、Redis 或 platform/config。
