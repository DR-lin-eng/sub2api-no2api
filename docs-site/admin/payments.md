# 支付渠道与订单

支付渠道在 **系统设置 → 支付设置**（`/admin/settings?tab=payment`）管理。它决定用户如何付款。模型请求怎么扣余额，请看[渠道定价](/admin/billing)。本页示例用于识别字段，金额和倍率由站点自行确定。

## 打开收款入口

<DocShot name="payment" width="1624" height="1222" caption="启用支付后核对金额、换算、订单设置，选择要用的服务商类型。图中数值仅作演示。" />

1. 确认用户能通过本站 HTTPS 域名登录。打开 **启用支付**，设置金额范围、每日限额、订单超时和最大待支付订单数。
2. 区分 **余额充值倍率** 和 **订阅 CNY 换算汇率**。前者影响充值入账余额，后者用于套餐价格换算。设置后看预览，再对照一笔订单的币种、实付和到账。
3. 在 **启用的服务商** 中选择需要的类型并保存。取消某个类型会同时停用该类型的实例，调整前检查仍在收款的实例和未结订单。
4. 到 **服务商管理 → 添加服务商**，给实例取易识别的名称，按下文填写凭证、支付方式和限额。启用并保存。仅打开支付总开关不会生成收款实例。

## 易支付

<DocShot name="easypay" width="1299" height="1276" caption="易支付实例。选择支付模式与支持的支付方式，再填写 PID、PKey 和 API 基础地址。" />

填写商户 ID、商户密钥与 API 基址。二维码和异步支付使用 `mapi.php`，同步跳转使用 `submit.php`。若服务方停止支持同步跳转，先确认它支持当前 V1 接口，再用异步支付验证。仅当对方明确指定时填支付宝或微信渠道 ID。

## 支付宝官方与微信官方

<DocShot name="alipay" width="1299" height="880" caption="支付宝官方。应用私钥和支付宝公钥分栏填写，核对 App ID 与应用环境。" />

选择 **支付宝官方**，填写应用 App ID、应用私钥和支付宝公钥，核对异步通知地址。桌面扫码和移动端跳转分别验收。开启移动端当面付唤起之前，确认对应商户能力。

<DocShot name="wechat" width="1299" height="1378" caption="微信官方。商户私钥、API v3 密钥、证书序列号、微信支付公钥和公钥 ID 各有独立字段。" />

选择 **微信官方**，核对 App ID 和商户号的对应关系，按表单分别填写商户与平台凭据。按站点需要分别验证桌面 Native、移动浏览器 H5 和微信内 JSAPI。某一种成功不代表另外两种已开通。

## Stripe 与 Airwallex

<DocShot name="stripe" width="1299" height="935" caption="Stripe 的密钥、公开密钥与 Webhook 密钥用途不同。三个值应来自同一环境。" />

**Stripe** 选择收款方式和币种。核对 Secret Key、Publishable Key 及当前通知端点的 Webhook Secret。按表单提示配置事件，验证成功和失败两条订单路径。

<DocShot name="airwallex" width="1299" height="1276" caption="Airwallex 的 Client ID、API Key、Webhook 密钥、API 端点和币种。" />

**Airwallex** 填 Client ID、API Key、Webhook 密钥、地区和币种。沙箱和正式环境各用自己的地址与凭证。若出现 `credentials_invalid`，先检查环境是否混用。检查成功事件 `payment_intent.succeeded` 的实际投递结果。

## 钱包、交易所与商户收银台

| 选择 | 识别方式 |
| --- | --- |
| USDT 钱包 | TRON 主网 TRC20 专用地址，按到账记录核对 |
| 币安站内转账 / 欧易站内转账 | 数字 ID 或 UID，使用只读查账凭证 |
| BEpusdt | 已部署的多链收款服务，核对币种、网络和通知 |
| 币安支付 | Binance Pay 商户收银台，对应商户订单与回调 |

这五种服务商已有[逐字段截图与到账核对](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/crypto-payment/README.md)。不要在表单中填写钱包助记词、钱包私钥或交易所登录密码。出现错链、少付或超时到账时先人工核对，不要重复付款。

## 回调和订单验收

回调基址使用实际对外的本站 HTTPS 域名，路径前缀为 `/api/v1/payment/webhook/`。按实例显示的完整地址核对。浏览器结束后回到 `/payment/result` 只能说明发生了跳转，到账应以服务端确认和订单记录为准。

| 服务商 | 路径最后一段 |
| --- | --- |
| 易支付、支付宝官方、微信官方 | `easypay`、`alipay`、`wxpay` |
| Stripe、Airwallex | `stripe`、`airwallex` |
| BEpusdt、币安支付 | `bepusdt`、`binancepay` |
| 钱包直收、币安 ID、欧易 UID | 主动查账，无需以上 Webhook |

使用普通用户在可用的测试环境验收。销售订阅时，在 `/admin/orders/plans` 核对套餐绑定的订阅分组。下单后在 **订单管理**（`/admin/orders`）按订单号核对金额、实际服务商、支付状态、用户余额或订阅权益。

- **用户看不到支付方式**。核对总开关、服务商类型、实例启用状态、支持方式及金额限制。
- **页面返回后仍待支付**。检查服务商端状态、通知路径、回调处理结果和查单记录。核对完成前不要人工重复加款。
- **金额不符**。按币种、换算、手续费和充值优惠逐项复核。订阅与余额充值分别验收。
