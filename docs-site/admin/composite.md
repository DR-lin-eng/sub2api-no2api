# 组合分组与路由

希望一把 Key 用 `team-gpt` 调 OpenAI、用 `team-claude` 调 Anthropic 时，可以建 **Composite** 分组。若只是给同一模型准备多个备选分组，请先看[密钥分组顺序](/guide/keys)。

## 建立模型路由

1. 在 **分组管理 → 创建分组** 选择 **Composite**，命名「多平台测试」。选择要复制的来源组，或保存后在各账号勾选这个组合组。
2. 找到「多平台测试」行，点 **更多操作 → 路由**。在右侧「添加路由」逐行配置。先使用精确匹配，勾选启用后点创建。
3. 在 **预览** 输入公开模型和客户端实际使用的端点。预览已保存的规则，检查解析结果，再做真实调用。

<DocShot name="route" width="614" height="1118" narrow caption="右侧填写公开模型、匹配方式、端点和目标平台。图中 team-gpt 只改变名称，平台为 OpenAI。" />

| 公开模型 | 端点 | 目标平台 | 上游模型示例 |
| --- | --- | --- | --- |
| `team-gpt` | 任意，或仅 Responses | OpenAI | `gpt-4o-mini` |
| `team-claude` | Messages | Anthropic | `claude-sonnet-4-6` |
| `team-gemini` | Gemini | Gemini | `gemini-2.5-pro` |

这些是路由示例。请先用各个平台的独立账号测试模型，建立路由并不会自动创建价格、账号能力或模型目录条目。

## 两条路由同时命中怎么办

先查显式路由，再看是否启用了账号模型归属，最后尝试内置模型识别。显式规则按以下顺序比较，前一项分出胜负后就无需比较后面几项。

1. 精确优先于前缀。
2. 指定当前端点优先于任意端点。
3. 较长前缀优先。
4. 优先级数值较小者优先，仍相同则取较小的路由 ID。

例如前缀 `deepseek-` 的上游模型留空，`deepseek-v4-flash` 和 `deepseek-v4-pro` 各自原样转发。填写固定目标后，所有匹配项都转到那一个模型。无法确定平台的自定义名字建议单独配置精确规则。

## 上线前逐条核对

- **分组准入** 允许用户请求的公开名。**账号** 在目标平台能调度并接受转换后的名称。**渠道** 在实际厂商下配置映射和定价。
- 用 Messages、Responses 或 Gemini 原生路径分别预览和调用。Gemini 原生模型在路径中。例如使用 `team-gemini` 时调用 `/v1beta/models/team-gemini:generateContent`。
- Responses WebSocket 只支持 OpenAI 与 Grok 目标。切换目标平台或需要重新映射时，新建连接重新选号。
- 停用某条规则后再次预览。内置识别或账号归属仍可能解析同一模型。需要收回访问权时同步检查分组允许列表。

更完整的优先级和限制见[组合分组设计说明](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/COMPOSITE_GROUPS.md)。
