# Grok 与 Ollama Cloud

两者都可以接入文本客户端。给 Grok 开放图片和视频时还需检查媒体资格，给 Ollama Cloud 配置账号时要区分额度模式与出站协议。

## Grok {#grok}

<DocShot name="grok" width="951" height="602" narrow caption="Grok API Key 表单。默认 xAI API 和区域地址可以在 Base URL 下方选择。" />

1. 创建 Grok 分组。添加账号选择 **Grok → API Key / xAI API**。本版本默认 `https://api.x.ai/v1`。有专用区域要求时按已开通的服务选择，不要随机切换不同服务地址。
2. 录入对应凭证，按已授权模型收窄白名单。使用 Grok OAuth 时改选 **OAuth** 并完成相应授权。两种凭证建议分开测试。
3. 勾选 Grok 分组，创建后从账号操作中查看模型并做一次聊天测试。目录更新只用于发现可选模型，复查实际选中的清单。
4. 在 **渠道管理 → Grok** 关联该组，按目标名称定价。用 [Responses](/api/responses) 或 [Chat](/api/chat-completions) 验证实际文本路径。

### 文本成功，媒体仍失败

- 查看分组的图片生成配置和视频分辨率单价。启用了独立媒体倍率时，按媒体倍率验算。
- Grok OAuth 的 **媒体生成资格** 可以自动判断。未探测、返回信息不明确、拒绝访问或被判为 Free，含义各不相同。切回自动只清除人工覆盖，不会发起媒体测试。
- 使用明确具备权限的账号，先验收[同步图片](/api/images)，再提交一条[短视频任务](/api/videos)。记录任务号后轮询到终态，检查结果和费用。异步图片还需配置[对象存储](/admin/providers/media#async)。

## Ollama Cloud {#ollama}

<DocShot name="ollama" width="951" height="645" narrow caption="额度模式在左，出站协议在右。请使用 Ollama Cloud 签发的 Key。" />

1. 选择 **Ollama Cloud**。核对 `https://ollama.com/v1`。部分通用提示仍显示 Anthropic 字样，实际应填写 Ollama Cloud 凭证。
2. 根据账号权益选择 **传统 5 小时 / 7 日窗口** 或 **月度美元额度**。额度模式用于区分上游用量口径，用户侧价格仍要在站点配置。
3. **出站协议**可以跟随入站请求，也可以固定 Chat、Responses 或 Anthropic Messages。只有一种已确认可用的协议时，先固定它进行测试。
4. 核对模型映射和允许清单，尤其是带版本标签的模型。测试时使用完整 ID，检查账号在该分组可调度，再给渠道配置同一计费名。
5. 如果用户收到 429，分别查站点用户和 Key 的限制、账号并发、上游额度及重置窗口。增加站点并发无法补足上游额度。

使用 Clef 做结构化判断时，在账号映射或白名单中明确添加 `clef` 或 `clef-2`，保存后用[非流式 System One 请求](/api/decisions#systemone)验收。网关按账号地址访问 `/v1/systemone`。没有映射的旧账号按 `extra.allowed_models` 精确匹配，两者均空时没有可用模型。保存时要有全局出站价。Clef 和 Clef-2 的内置回退价按[公开价目](https://ollama.com/pricing)每百万输入 token 0.24 美元，输出按零计。其他协议继续使用原先的设置。
