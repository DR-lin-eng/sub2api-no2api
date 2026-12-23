# 外部支付与余额入账

站点已使用内置收款时，先按[订单管理](/admin/orders)查单和履约。这里讨论**另有收银台的系统**如何在自己的后端确认订单，再为指定的 Sub2API 用户发放权益。整条路径中的管理 Key 仅放在服务端。

<ol class="steps">
  <li><strong>外部收银台</strong><br>保存业务订单和用户 ID</li>
  <li><strong>商户后端</strong><br>验证支付与金额</li>
  <li><strong>管理接口</strong><br>按订单发放一次权益</li>
  <li><strong>对账</strong><br>核对入账与原始流水</li>
</ol>

## 选定一种履约方式

| 目标 | 调用 | 最小权限要点 |
| --- | --- | --- |
| 只读核对用户 | `GET /api/v1/admin/users/{id}` | `admin.users.read` |
| 需要在 Sub2API 保留兑换记录 | `POST /api/v1/admin/redeem-codes/create-and-redeem` | `admin.write` 与独立的 `admin.redeem.secrets` |
| 直接增加或调整余额 | `POST /api/v1/admin/users/{id}/balance` | `admin.users.write`，另查用户再给读权限 |

在[管理员密钥设置](/admin/)为每个环境独立创建 Key，并按调用方限制权限和来源。先读取测试用户，核对本地订单中的目标 ID。不能只依据浏览器传来的用户 ID 或支付成功页面发放余额。相同订单只选一条履约路径。

## 示例：用订单号关联创建与兑换

以下请求会真实改变权益。**仅在隔离测试站**准备一个可用测试用户，并在本地受控终端设置 `ADMIN_API_KEY`。将示例的 `123` 换成该用户 ID。业务系统应生成自己的唯一订单号和不可预测的专用兑换码，示例值不能用于正式订单。

```bash
curl -fsS 'https://api.example.com/api/v1/admin/users/123' \
  -H "x-api-key: $ADMIN_API_KEY"
```

```bash
curl -sS 'https://api.example.com/api/v1/admin/redeem-codes/create-and-redeem' \
  -H "x-api-key: $ADMIN_API_KEY" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: demo-order-20261222-01-credit' \
  -d '{
    "user_id":123,
    "type":"balance",
    "value":10,
    "code":"demo-order-20261222-01",
    "notes":"sandbox 20261222-01"
  }'
```

保存关联的订单、用户 ID、币种、权益值和本次请求标识。标准成功响应的 `data.redeem_code` 包含敏感字段，写日志时仅保留必要的关联编号。订阅类型还需提供 `group_id` 和非零 `validity_days`。要直接调整余额，参考[余额调整示例](/admin/#调用示例)，不要再兑换同一笔订单。

## 如何处理超时和重复回调

1. 外部订单至少区分「待支付」「支付已确认」「正在入账」「已入账」「待核对」。对相同渠道流水做唯一性约束。收到重复通知先读本地状态。
2. 确认付款后才尝试履约。网络超时先查原订单、用户变更和卡密使用记录。同一请求重试时保留原业务编号、同一用户、原始参数和幂等键。不要为不确定的结果换一张新码。
3. 单次码已由同一用户消费时可以返回原结果；另一用户已用时应处理冲突。出现 409 要先核对原记录。多次可用的活动码不适合当作订单专用码。
4. 权限 403 时核对资源策略、IP 和明文卡密权限。400 查看必填字段、幂等键和类型。对于业务上确认失败、需要新一轮人工补偿的情况，先保存核对结论，再以独立操作记录补偿。
5. 测试一次正常入账、同一通知重复投递、查询失败后恢复和退款核对。检查用户余额只增一次、原订单保留可审计结果。若有[返利](/admin/affiliates)，同时查看是否产生相应流水。

外部订单不会仅因调用余额接口就自动出现在内置支付订单列表。详细请求与兼容行为见[支付集成协议](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/ADMIN_PAYMENT_INTEGRATION_API.md)。
