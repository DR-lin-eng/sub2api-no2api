# 端点总览

所有端点都需要[认证](/guide/authentication)。一把 Key 能调用哪些端点取决于它绑定的[分组](/guide/overview#分组决定可用端点)。

<script setup>
import ProtocolPicker from '../.vitepress/theme/components/ProtocolPicker.vue'
</script>

## 先选客户端使用的协议

切换协议和「流式 SSE」，对照路径、请求体和成功结束标志。该工具只在浏览器本地切换示例。管理自动化、第三方授权和工具接入见[集成开发](/develop/)。

<ProtocolPicker />

## 文本

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/v1/chat/completions` | [Chat Completions](/api/chat-completions) |
| POST | `/v1/responses` | [Responses](/api/responses) |
| GET | `/v1/responses` | [Responses WebSocket](/api/responses#子路径与其他传输方式) |
| POST | `/v1/responses/input_tokens` | [预估输入长度](/api/responses#input-tokens) |
| POST | `/v1/responses/compact` | [压缩上下文](/api/responses#子路径与其他传输方式) |
| POST | `/v1/messages` | [Messages（Anthropic）](/api/messages) |
| POST | `/v1/messages/count_tokens` | [计算 Messages 请求的 token 数](/api/messages#计算-token-数) |
| POST | `/v1beta/models/{model}:generateContent` | [Gemini 原生接口](/api/gemini) |
| POST | `/v1beta/models/{model}:streamGenerateContent` | [Gemini 原生流式接口](/api/gemini#流式生成) |
| POST | `/v1beta/models/{model}:countTokens` | [Gemini 原生 token 计数](/api/gemini#计算-token-数) |
| POST | `/v1beta/interactions` | [Interactions 交互与续接](/api/gemini-context) |
| POST | `/v1/alpha/search` | [Codex 独立搜索](/api/search) |
| POST | `/v1/x_search` | [Grok X Search](/api/search#grok-x-search) |
| POST | `/v1/embeddings` | [Embeddings](/api/embeddings) |
| POST | `/v1/decisions` | [OpenAI Decisions](/api/decisions) |
| POST | `/v1/systemone` | [System One 结构化判断](/api/decisions#systemone) |

## 模型

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/v1/models` | [列出可用模型](/api/models) |
| GET | `/v1/models/{model}` | [查询单个模型](/api/models#查询单个模型) |
| GET | `/v1beta/models` | [Gemini 格式的模型列表](/api/models#gemini-格式) |
| GET | `/v1beta/models/{model}` | [Gemini 格式的单个模型](/api/models#gemini-格式) |

## Gemini 显式缓存

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/v1beta/cachedContents` | [创建、取得 name](/api/gemini-context#create) |
| GET | `/v1beta/cachedContents` | [分页查询](/api/gemini-context#manage) |
| GET、PATCH、DELETE | `/v1beta/cachedContents/{cacheID}` | [读取、改过期时间或删除](/api/gemini-context#manage) |

## 图片

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/v1/images/generations` | [生成图片](/api/images#生成图片) |
| POST | `/v1/images/edits` | [编辑图片](/api/images#编辑图片) |
| POST | `/v1/images/generations/async` | [提交异步生成任务](/api/images-async) |
| POST | `/v1/images/edits/async` | [提交异步编辑任务](/api/images-async) |
| GET | `/v1/images/tasks/{task_id}` | [查询异步任务](/api/images-async#查询任务) |
| POST | `/v1/images/batches` | [提交批量图片任务](/api/images-batch) |
| GET | `/v1/images/batches/{id}` | [查询批量任务](/api/images-batch#查询与下载) |

批量图片的其余路径见[批量图片](/api/images-batch#全部路径)。

## 视频

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/v1/videos/generations` | [提交视频生成任务](/api/videos#提交任务) |
| POST | `/v1/videos` | [第三方视频优先，可转方舟](/api/videos#第三方视频供应商) |
| POST | `/v1/videos/edits` | [提交视频编辑任务](/api/videos#编辑与延长) |
| POST | `/v1/videos/extensions` | [提交视频延长任务](/api/videos#编辑与延长) |
| GET | `/v1/videos/{request_id}` | [查询视频任务](/api/videos#查询任务) |
| GET | `/v1/videos/{request_id}/content` | [下载成片](/api/videos#下载成片) |
| POST | `/api/v3/contents/generations/tasks` | [方舟 Seedance 原生建单](/api/ark) |
| GET、DELETE | `/api/v3/contents/generations/tasks/{request_id}` | [查结果、取消与删除](/api/ark#查询并下载) |
| POST | `/v1/files` | [暂存 MP4 用于视频理解](/api/video-input) |
| DELETE | `/v1/files/{file_id}` | [清理暂存文件](/api/video-input#兼容服务端读取) |

需要公网参考图时见[推荐图床与图生视频](/guide/studio#links)。方舟原生任务还支持 `/v1/contents/generations/tasks` 前缀。

## 实时语音

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/v1/live`、`/v1/realtime/calls` | [创建语音会话](/api/voice) |
| GET | `/v1/live/{call_id}` | [建立 Sideband WebSocket](/api/voice#协议与验收) |

## Key 与用量

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/v1/usage` | [查询 Key 的额度和用量](/api/usage) |
| GET | `/v1/sub2api/billing` | [查询当前计费倍率](/api/usage#查询当前计费倍率) |
| GET | `/v1/api-key-groups` | [查询可用分组](/api/usage#查询可用分组) |
| GET | `/v1/announcements` | [查询可见公告和未读项](/api/announcements) |

## 路径别名

以下常用端点支持不带 `/v1` 的根路径别名，具体返回路径和能力见各页。不能对所有端点统一去掉版本号。

`/chat/completions`、`/responses`、`/messages/count_tokens`、`/embeddings`、`/decisions`、`/models`、`/images/generations`、`/images/edits`、`/images/generations/async`、`/images/edits/async`、`/images/tasks/{task_id}`、`/videos/...`、`/files`、`/files/{file_id}`、`/alpha/search`、`/x_search`、`/live`、`/live/{call_id}` 和 `/realtime/calls`。Codex 还可使用专用的 [模型目录](/api/models#codex)、[Responses](/api/responses) 与[语音控制路径](/api/voice)。

Antigravity 分组另有只调度 Antigravity 账号的专用前缀：`/antigravity/v1/messages`、`/antigravity/v1/messages/count_tokens`、`/antigravity/v1/models`、`/antigravity/models`、`/antigravity/v1/usage` 与 `/antigravity/v1beta/models/...`。

::: tip 路由以源码为准
完整路由定义在仓库的 [`gateway.go`](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/backend/internal/transport/http/server/routes/gateway.go)。
:::
