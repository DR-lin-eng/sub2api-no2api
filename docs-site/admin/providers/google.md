# Gemini 与 Antigravity

Gemini 原生请求把模型写在路径里。配置时同时核对分组平台、凭证来源和路径中的模型名。Antigravity 应单独建组，方便区分 Google 的不同接入方式。

## Gemini API Key 与 OAuth {#gemini}

<DocShot name="gemini" width="951" height="915" narrow caption="AI Studio 账号的地址、Key、账号等级与显式上下文缓存选项。" />

1. 创建 Gemini 分组，**添加账号 → Gemini → API Key / AI Studio**。保留 `https://generativelanguage.googleapis.com`，填 AI Studio Key。无需把模型路径填进 Base URL。
2. 根据该项目的实际状态选择 **Google AI Free** 或 **Google AI Pay-as-you-go**。选择等级不会改变供应商的额度。
3. 若使用 Google OAuth，改选 **OAuth**，填写基础信息后按授权页提示操作。某些授权类型无法通过列表接口同步模型，届时应核对已有模型名并直接测试。
4. 在 Gemini 渠道配置价格和别名。用 [Gemini 原生接口](/api/gemini) 的 `generateContent` 先测一次，再测 `streamGenerateContent?alt=sse`。普通用户使用本站签发的 Key。

**显式缓存**需要站点启用 `gateway.gemini_cached_content.enabled` 且账号支持相应能力。缓存绑定创建它的账号。该账号不可用时，引用原缓存的请求不能任意切换账号重试。开启存储计费前另核对 TTL 和价格。创建、引用、续接与删除示例见 [Interactions 和显式缓存](/api/gemini-context)。

## Vertex 服务账号 {#vertex}

<DocShot name="vertex" width="951" height="664" narrow caption="选择服务账号 JSON 后比对 Project ID，并从 Location 选择目标模型支持的区域。" />

1. 在 Gemini 下选择 **Vertex / Service Account**。使用目标项目的服务账号 JSON，通过文件选择器导入。避免把 JSON 内容粘贴到说明、工单或公共仓库。
2. 核对识别出的项目 ID。Location 选择模型支持的区域，不能仅凭列表中有 `global` 就认定当前模型可用。
3. 给 Vertex 建独立分组，确认请求所用项目、位置与模型授权。用户侧用相同原生协议测试，再按需要配置[批量生图](/admin/providers/media#batch)。

## Antigravity {#antigravity}

<DocShot name="antigravity" width="951" height="632" narrow caption="API Key 方式使用上游服务地址与上游密钥。Google OAuth 从同一厂商的另一项进入。" />

1. 新建 **Antigravity** 分组。添加账号时选择 Google OAuth 或 **通过 Base URL + API Key 连接**。后者要填写授权服务的上游地址和配套 Key，核对模型映射。
2. 首次只关联该独立分组。需要在普通 `/v1/messages` 中使用时先检查相应账号开关。避免在同一对话里混用 Anthropic Claude 和 Antigravity Claude 的历史。
3. 选择 Antigravity 渠道，按实际目标模型配置价格。明确是否允许使用额外 AI Credits，首轮测试无需开放超量请求。

| 调用 | 本站专用路径 |
| --- | --- |
| Claude 形式消息 | `POST /antigravity/v1/messages` |
| 查看模型 | `GET /antigravity/v1/models` |
| Gemini 形式生成 | `POST /antigravity/v1beta/models/{model}:generateContent` |

原生请求失败时先检查客户端有没有重复添加 `models/` 或 `/v1beta`。若提示无模型，核对账号实际授权、分组可用模型和渠道限制。若只在续聊时报错，先用独立组发起新会话对照。
