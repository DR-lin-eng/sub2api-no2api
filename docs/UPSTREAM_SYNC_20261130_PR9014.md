# 上游 PR #9014：保留 Codex Responses 的 developer 前缀

项目基线为 `5209d3c18`。冻结范围只包含上游仍为 open 的 [#9014](https://github.com/Wei-Shaw/sub2api/pull/9014)，head 为 `63f83b1e1`，审查时上游主线为 `f53641e53`。之前的关闭台账保持原样，本项的净补丁摘要、当前代码归属和重开条件见[机器台账](../diagnostics/upstream-pr9014-20261130/UPSTREAM_PRS.json)。

## 问题与意义

Codex 把基础提示词放在 `input` 开头的 `developer` 消息里，普通 Responses 请求不带顶层 `instructions`。本项目的 OAuth 转发把顶层字段缺失当作需要补写，会在 `Forward` 和 `applyCodexOAuthTransformWithOptions` 两处合成整份 Codex 基础提示词。结果是上游同时收到客户端自带的提示词和网关合成的提示词：每个请求多出一份完整提示词的输入 token，请求前缀也不再与官方客户端一致。

本项目两处合成点都存在同一行为，所以该修复对本项目有效。

## 实现

- 判定条件与上游一致：Codex 官方客户端标识、OAuth 账号、HTTP 入站、非 compact、非 Messages 兼容桥，顶层 `instructions` 缺失或为空白字符串，且 `input` 以 `developer` 消息开头，该消息只有一个非空白的 `input_text`。Responses Lite 允许其前面有 `additional_tools` 声明。
- 命中时两处合成都跳过，调用方的 `instructions` 字段形态、`input` 顺序和账号模型映射保持不变。
- 新增选项 `PreserveCallerInstructions`，不复用 `SkipDefaultInstructions`。后者在本项目还会把字段规范化为空字符串，那是 Messages 兼容桥的契约。
- 其它客户端、没有该前缀的 Codex 请求、`instructions` 为非字符串类型、Chat/Messages、透传、compact 和 WS 入站继续使用原有合成。

## 性能

上游用 `gjson.GetBytes(body, "input")` 在原始字节上取出整个 `input`，耗时和内存随会话历史线性增长。本项目在该位置已经持有解码后的请求 map，判定改为直接检查 map 的开头几项，不新增解析、分配、外部 I/O 或配置读取。

| 164 KB 请求（2000 条历史） | 中位耗时 | B/op |
| --- | --- | --- |
| 上游实现 | 174610 ns | 172145 |
| 本项目实现 | 51.46 ns | 0 |

数据只代表判定函数，不代表网关吞吐。环境和原始样本见[验证记录](../diagnostics/upstream-pr9014-20261130/README.md)。

## 平滑升级与回退

不涉及数据库迁移、Ent/Wire 生成结果、配置项、Redis 键或计费字段，新旧二进制共用同一 PostgreSQL 和 Redis。滚动升级期间旧节点仍会补写提示词，新节点不补写，同一会话落在不同节点时上游缓存前缀可能不一致，全部节点升级后消失。回退只需替换二进制。

命中该分支的请求少了一份合成提示词，上游返回的输入 token 相应减少，用量仍按上游实际返回值结算。
