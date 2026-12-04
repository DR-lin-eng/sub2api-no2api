# API Keys

API Key feature 负责密钥列表、创建编辑、用量刷新和客户端导入。

- `data/datasources/`: API Key CRUD、用量与待结算查询协议。
- `presentation/pages/`: 列表请求、用量小批次有界并发与失败批次的单 Key 降级、5s/60s 刷新调度、visibility 和弹窗编排。
- `presentation/widgets/`: 表格、创建编辑器、可排序分组绑定、端点说明和使用说明。
- `presentation/resolvers/`: 客户端配置的纯序列化逻辑与 feature-private 静态模型目录。
- `presentation/keysPageContext.ts`: 表格与编辑器消费的有界类型契约。

`KeysPage.vue` 是请求、AbortController、localStorage、轮询和弹窗状态 owner。静态 widget 只消费 typed context，不自行加载数据。扩展字段时同步检查创建/编辑 payload、列偏好版本和 pending usage 刷新条件。

API Key 的 `group_bindings` 是有序路由候选，`group_id` 始终镜像第一项以兼容旧客户端。`KeyGroupBindingsEditor.vue` 负责拖拽/上下移动、搜索添加和每组倍率保护上限；多绑定只允许同平台的标准计费分组，空倍率上限表示不限制。列表里的快速换组会替换第一项并保留仍兼容的后续候选。按分组排序使用第一绑定的名称，由后端在分页前完成；其他绑定次序不变。

创建密钥可直接提交并发上限。若滚动升级中的旧节点在创建时忽略该字段，页面使用现有更新接口补写一次，失败时打开这把已创建密钥的编辑器。编辑已过期密钥时，原日期仍可用于保存其他字段。「填入当前 IP」按需请求登录接口，切换表单时取消旧请求。

验证入口：

```sh
pnpm exec vitest run src/features/keys
pnpm run typecheck
```

接入弹窗在首次打开时加载，根据分组支持的协议生成 CLI、GUI、IDE 和 SDK 配置。OpenAI 和复合分组可选 Codex 远程模型目录，显式 API Key 模式继续使用 `env_key`。CC Switch 的 provider 配置由 `core/utils/codexAuthConfig.ts` 序列化。见 [PR #273 兼容性与验证](../../../../docs/reviews/key-editor-20261204/README.md)。

OpenCode 原生 Anthropic 导出包含 Fable/Mythos 5.2 的 adaptive 与 effort variants，Antigravity 使用独立的已验证目录。新模型开放时序见 [升级边界](../../../../docs/UPSTREAM_SYNC_20261112.md)。
