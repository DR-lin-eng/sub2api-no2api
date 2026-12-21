# OpenAI 与兼容中转

把 OpenAI 作为分组和账号平台。先根据已有凭证选择 **API Key** 或 **OAuth**。需要向量或 Decisions 的应用，应单独准备支持对应端点的 API Key 账号。

## 官方 API Key

<DocShot name="account" width="1760" height="1120" caption="① API Key　② 名称、地址与密钥　③ 模型限制　④ 归属分组　⑤ 账号统计倍率" />

1. 在 **添加账号 → OpenAI → 基础与接入**，选择 **API Key / OpenAI API**，命名并核对 `https://api.openai.com`。
2. 填写上游签发的 Key。展开 **模型限制**，检查预设白名单，缺少模型时通过自定义模型名补充或[同步上游](/admin/accounts#白名单、映射与同步)。
3. 右侧勾选同平台组，设置并发。先留用默认文本协议策略。创建后使用该账号实际有权限的模型做测试。
4. 建[渠道](/admin/channels)时选 OpenAI。先按原名测试，再给客户端配置统一别名。启用限制前检查计费名和价格列表。

## 只有 Chat 接口的中转

在 API Key 模式填写中转商提供的 API 基址。比如服务的完整聊天路径是 `https://relay.example.com/v1/chat/completions`，不要把整条聊天路径填成 Base URL。保留服务要求的部署子路径，核对网关拼接出的版本号和端点。

| 要解决的问题 | 账号设置与验证 |
| --- | --- |
| 能聊天，但请求 Responses 返回 404 | 在 OpenAI 专属设置查「Responses API 支持」。先用自动探测，确认只提供 Chat 后才选「强制 Chat Completions」 |
| 上游原生支持 Responses | 用带 `input` 的请求验证，必要时选择「强制 Responses」。再测试流式和工具调用 |
| 只有向量或决策接口 | 核对「端点能力」中的 Embeddings 或 Decisions。用对应请求验收，避免该账号被分配不支持的文本流量 |
| Chat 正常，Claude Code 返回 403 | 在分组编辑器中检查「OpenAI Messages 调度配置 → 允许 /v1/messages 调度」，按需开启并核对模型映射 |
| 图片请求偶发无可用账号 | 检查分组是否允许生图、账号「生图尺寸档位」和目标模型。尺寸按最长边分档 |
| HTTP 正常，桌面客户端连接失败 | 分开验证 SSE 与 WebSocket，再核对反代升级头、全局和账号类型的 WS 设置 |

兼容转换无法补出上游没有的工具或多模态能力。关键客户端要额外测一次工具往返和后续追问，首次纯文本成功只能证明基础链路。

## OAuth 与 Sign in with ChatGPT

<DocShot name="oauth" width="1760" height="808" caption="切换到 OAuth 后先选分组，点下一步进入账号授权。不同授权方式使用各自的回调。" />

1. 选择 **OAuth / ChatGPT**，填名称、分组和必要的代理设置，点 **下一步**。
2. 使用页面提供的授权方式。在授权浏览器核对登录账号和授权对象。切换方式后重新生成授权链接。
3. 若选择 **Sign in with ChatGPT（SIWC）**，浏览器回到本机回调页面时，将**完整回调 URL** 粘贴回同一个授权窗口并完成授权。只复制 code 会丢失 state 和签发的 client_id。无需对外开放本机回调端口。
4. 回到账号列表，检查授权状态并发起一次 Responses 请求。重授权 SIWC 账号继续使用对应流程。不要将回调、令牌或授权页截图发到工单。

## 用客户端验收

- [Chat Completions](/api/chat-completions) 检查 `choices`。[Responses](/api/responses) 检查 `output` 或成功终态。两条路径分别测一次。
- [Codex CLI](/clients/codex) 使用网关 Key 和公开模型名。将客户端配置中的域名与当前站点核对。
- 如需图片工具或视频读取，先核对[渠道专属选项](/admin/channels)和账号能力。需要排查 OAuth 额度显示时，参见[账号额度同步说明](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/OPENAI_USAGE.md)。

## 服务端视频读取

开启视频读取桥接后，网关会在向 Team、Business、Free 等 OAuth 账号上传原片之前检查工具目录。明确缺少视频工具的账号仍可处理文本请求。若本组没有支持该工具的可用方案，请核对工作区是否已开通视频读取。返回 422 时无需重复上传。上传后失败的推理不会换号重放，已报告的用量仍会结算。
