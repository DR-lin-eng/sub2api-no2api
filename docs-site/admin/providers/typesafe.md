# TypeSafe / Jev

TypeSafe 提供结构化判断。这个平台使用专用的 `POST /v1/systemone` 和非流式 JSON。常规 Chat、Responses 或 Messages 测试会在该分组返回 404。

<DocShot name="typesafe" width="951" height="653" narrow caption="TypeSafe / Jev 账号的默认地址是 api.typesafe.ai。核对模型映射，使用该平台的 Key。" />

## 配置账号和渠道

1. 在分组管理创建 **TypeSafe / Jev** 专属分组。
2. 在 **账号管理 → 添加账号 → TypeSafe / Jev**，填写名称，核对 `https://api.typesafe.ai`，填入供应商 API Key。表单的通用 Claude 提示不适用于该平台。
3. 展开模型映射，核对 `jev-latest` 与实际上游模型。本版本只接受这个请求模型名。关联第一步的分组并创建。
4. 在渠道管理选择 TypeSafe / Jev。按[计费基准](/admin/channels)添加模型价格。需要给该组单独定价时检查分组逐模型定价，避免重复设置不同价格。
5. 为测试用户授权，并用绑定该组的网关 Key 调用 [SystemOne 示例](/api/decisions#systemone)。检查 JSON 中的判断结果与使用记录。

## 失败时检查

- **400** 检查 `state`、`questions` 的结构和模型名。这里的问题以对象表示，不能照搬 OpenAI Decisions 的数组格式。
- **404** 检查路径、Key 分组和平台。使用组合分组时还要确认解析到 TypeSafe。
- **无可用账号** 检查上游凭证、账号是否参与调度、模型映射和价格。

需要对其他业务的请求做文本审核时，另行配置「风控中心」里的内容审计策略。添加 TypeSafe 账号本身不会开启全站审核。
