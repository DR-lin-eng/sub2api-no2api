# Anthropic、Bedrock 与 Vertex

分组平台选 **Anthropic**，再从 **添加账号 → Anthropic** 选择凭证来源。一个账号只接一种来源。初次接入建议按来源分组，这样同一个 Claude 模型失败时更容易找到原因。

<DocShot name="anthropic" width="1760" height="395" caption="从左到右分别是 Claude Code 授权、Claude Console、AWS Bedrock 和 Google Vertex。" />

## Claude Console 和 Claude Code

**Claude Console** 选 API Key。默认地址为 `https://api.anthropic.com`，在 API Key 栏填写 Console 凭证。给代理商接入时，先确认它接受原生 Messages 请求。只支持 OpenAI Chat 的服务应按其协议选择[兼容中转](/admin/providers/openai)。

**Claude Code** 选 OAuth / Setup Token。先勾选分组，点下一步，在对应授权方式中完成登录授权或填写已获授权的 Setup Token。若希望通用 SDK 也能访问，请检查分组是否启用了「Claude Code 客户端限制」。

## AWS Bedrock

<DocShot name="bedrock" width="951" height="1073" narrow caption="选择签名方式和 AWS Region。临时凭证还需要与这组凭证配套的 Session Token。" />

1. 选择 **AWS Bedrock**。SigV4 模式分别填 Access Key ID、Secret Access Key。临时凭证再填 Session Token。持有 Bedrock API Key 时改选对应模式。
2. 在 **AWS Region** 选择获准访问模型的区域。核对目标区域中的模型 ID、推理配置和授权范围。先按可用区域测试，再决定是否启用 Global 跨区域推理。
3. 在**账号模型映射**左侧填写要接受的 Claude 模型名，右侧填 Bedrock 实际接受的 ID。若渠道已经改名，左侧要接上渠道目标名。
4. 选择 Bedrock 测试组，保存并测试。仅在 Claude Code 出现相应内容块兼容问题时，再检查渠道的 **Bedrock CC 兼容**，用同一条工具请求前后对比。

## Vertex 托管的 Claude

在 Anthropic 下选 **Vertex / Service Account**。导入服务账号 JSON，核对项目 ID 和模型可用区域，按该项目实际启用的 Claude 模型设置映射。访问 Gemini 模型时使用[Gemini 下的 Vertex 入口](/admin/providers/google#vertex)。两者要分别验证目标模型和授权。

## 验收与定位

用用户 Key 发 [Messages](/api/messages)，填写允许的公开模型名，非流式检查 `content`，流式检查 `message_stop`。再测试客户端实际使用的 [count_tokens](/api/messages#计算-token-数)。

| 现象 | 检查顺序 |
| --- | --- |
| 401 或签名错误 | 凭证类型、临时凭证有效期、机器时间与区域 |
| 403 | 先区分本站分组授权与上游项目的模型权限 |
| 模型找不到 | 对照渠道目标、账号映射、区域中的真实模型 ID |
| 首轮成功，带历史的请求失败 | 用新的会话固定同一来源，核对工具历史、思考内容和客户端限制 |
