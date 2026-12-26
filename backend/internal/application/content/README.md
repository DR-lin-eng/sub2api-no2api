# Content Moderation

负责内容审核配置、OpenAI/TypeSafe 检测、关键词匹配、异步队列、运行快照、日志、通知与保留清理。共享日志模型和仓储契约分别归属 domain 与 ports。

`EmailSender` 是消费方定义的通知接口；模板发送器为 nil 时仍使用内置邮件，模板/配置错误的回退分类沿用 domain 中的原规则。worker 数量、队列上限、拒绝行为与副作用次序保持原实现。

`ProviderSet` 负责构建服务，启动与停止仍由原生命周期接续。旧入口由 `application/service/content_alias.go` 兼容。

验证：`go test -race -tags=unit ./internal/application/content/...`。

上游安全拒绝的事后摘录在 `content_moderation_post_audit.go`，只在命中时读取本轮消息。普通文字拒绝经现有有界审核队列，与 Claude Safeguard 和 cyber_policy 共用计次排除与可信名单。通知沿用各自模板。图片拒绝始终仅留证。
