# PR #273 密钥编辑与接入配置

创建与编辑共用高级选项、主分组快捷选择和限额摘要。新节点在创建时将并发上限写入现有字段。新版网页收到旧节点的创建响应时，如上限未生效，使用旧版本已支持的更新接口补写。补写失败时入口转至已创建密钥的编辑器，并显示保存上限的提示。原到期时间不变时，修改其他字段会保留原时间戳。

「填入当前 IP」读取登录请求上的统一可信代理解析结果。接口返回 `Cache-Control: private, no-store`，表单关闭或更换时取消请求。更新复用已有数据库列、迁移记录和 Redis 缓存格式。

恢复原 PR 的全平台所选 Codex 模板和媒体组 Claude Code、GUI、IDE、SDK 文本模板。保留 TypeSafe 的 System One 入口和 Claude Code 专用组选项。页面提示实际网关的文本 Key、Messages 转发、Gemini Responses 和 Codex 远程目录适用条件。Antigravity 的 OpenAI 兼容模板继续走通用 `/v1`。

GUI、IDE 和 SDK 适用的 API 地址按协议区分。Cherry Studio 导入使用 `type` 字段，Chatbox 导入使用 OpenAI 兼容地址。代码预览使用 Vue 文本节点渲染，两款客户端的导入载荷对照实现和文档核验。参见 [Cherry Studio 导入实现](https://github.com/CherryHQ/cherry-studio/blob/main/src/renderer/pages/settings/ProviderSettings/hooks/useProviderDeepLinkImport.ts) 和 [Chatbox 导入规范](https://github.com/chatboxai/chatbox-docs/blob/main/guides/providers/import-config.md)。

## Docker 验证

基线使用与 `176d7a3` 源码树一致的本地 Docker 镜像。Vite 生产构建中，密钥页入口从 31.88 kB 降到 30.07 kB gzip。接入弹窗首次打开时额外载入 12.69 kB gzip。这些数值是相应 JavaScript 文件体积。

同库验证覆盖旧会话读取旧密钥、新建并发上限在旧镜像读取、匿名 IP 路由返回 401、339 条迁移记录的摘要以及 Redis 测试键。相关后端 Go 测试、前端类型检查与 ESLint 通过。原 HTML 门禁失败已通过移除代码预览的动态 HTML 写入解决。冻结净差异见 [DIFF_REVIEW.json](DIFF_REVIEW.json)。

使用普通测试账号在 Chromium 中验证已过期密钥改名后秒级到期值保持原样、新建的并发上限、当前 IP 填充，以及接入弹窗的首次加载。390 像素视口验证了接入弹窗和放弃修改确认。第三方导入验证到载荷格式，桌面应用启动由用户环境决定。
