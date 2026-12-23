# 查询站点公告

<Endpoint method="GET" path="/v1/announcements" />

应用可以展示密钥所属用户有权查看的站点公告。例如在客户端启动时提示维护窗口。使用[本站网关 Key](/guide/authentication)。该接口不消耗模型额度，仍需有效身份和访问权限。

<DocShot name="notice" width="776" height="223" caption="用户在顶栏看到的未读状态。程序可以用同一用户的网关 Key 读取可见公告，不能通过此路径修改已读状态。" />

## 只查未读

先按[快速开始](/guide/quickstart)准备环境变量，再在本地终端执行。去掉 `?unread_only=1` 返回该用户全部可见公告。

```bash
curl -fsS 'https://api.example.com/v1/announcements?unread_only=1' \
  -H "Authorization: Bearer $SUB2API_API_KEY"
```

接口沿用站点的 JSON 包装，读取 `data` 数组。示意响应如下，时间和编号为演示值。

```json
{
  "code": 0,
  "message": "success",
  "data": [{
    "id": 1,
    "title": "研发渠道已开放",
    "content": "请在 API 密钥中选择研发测试分组。",
    "notify_mode": "silent",
    "created_at": "2026-12-22T15:30:00Z",
    "updated_at": "2026-12-22T15:30:00Z"
  }]
}
```

## 展示与排查

- `notify_mode` 可为 `silent` 或 `popup`。`read_at`、`starts_at`、`ends_at` 可能省略，未读时通常没有 `read_at`。按 `id` 与 `updated_at` 判断是否更新，不要每次刷新都弹同一条。
- 内容可包含 Markdown。面向最终用户展示时使用受限渲染或纯文本，避免将返回字符串直接作为 HTML 插入页面。
- 返回空数组时，先去掉未读筛选，再核对用户的[公告投放条件](/admin/campaigns)、订阅和起止时间。相同用户的多把 Key 共享用户层的阅读状态。
- 已读操作由[控制台公告列表](/guide/support)完成。路径要保留 `/v1` 前缀。需要连同余额展示时，再单独查询[用量](/api/usage)。
