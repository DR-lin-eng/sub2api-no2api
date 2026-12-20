# 桌面客户端、IDE 与 OpenCode

在自己的站点进入 **API 密钥**，找到要使用的那一行，点 **使用密钥**。接入弹窗会按照分组展示可用的配置模板。下图使用占位密钥，实际导入链接和代码可能含有完整 Key，请勿转发。

## Cherry Studio 与 Chatbox

<DocShot name="gui" width="1299" height="979" caption="GUI 客户端页签展示网关地址、推荐模型、导入按钮和复制入口。" />

1. 进入 **GUI 客户端**，检查当前站点域名、协议和推荐模型。确认这把 Key 属于需要的分组。
2. 在已经安装相应应用的设备上点对应的导入按钮。核对浏览器提示的目标应用，在客户端确认配置。
3. 若未唤起应用，改为手动配置。以 OpenAI Compatible 为例，Base URL 填 `https://api.example.com/v1`，在 Key 栏填写自己的网关密钥，模型 ID 选[当前可用模型](/api/models)。
4. 开一段新对话，发一条短消息。若报 404，检查客户端是否自动追加了 `/v1`，再确认模型分组接受该协议。

## Cursor、Cline 与 Roo Code

<DocShot name="ide" width="1299" height="973" caption="IDE / Agent → Cline 示例。把协议类型、Base URL、API Key 和模型 ID 分别填入客户端。" />

在 **IDE / Agent** 里选相应插件。使用弹窗显示的 API Provider 和 Base URL 配对。支持自定义地址的客户端可能还需打开地址覆盖选项。先发一条纯文本请求，再在测试项目中验证工具调用与后续追问。

这里的 Cline 指调用网关的插件。站长如果要把 Cline 作为上游接入，请看[接入平台配置](/admin/providers/aggregators#cline)。

## OpenCode 客户端

<DocShot name="opencode-client" width="1299" height="847" caption="OpenCode 页签生成当前分组的 provider 和模型配置，图中只展示配置开头。" />

选择 **OpenCode** 页签。先备份已有的用户配置，再将弹窗生成的 provider 和模型段合并到相应配置中。保留原有其他提供方。对照图中的 `baseURL`、模型 ID 和所选 provider，避免同名配置覆盖。含有密钥的本机配置不要提交到项目仓库。

站长使用 OpenCode Go 或 Zen 作为上游时，还需要核对[套餐和模型协议分流](/admin/providers/aggregators#opencode)。

## 验收失败时

- 在同一网络先用[快速开始](/guide/quickstart)验证站点、Key 和模型。若命令行同样失败，按[错误处理](/guide/errors)检查。
- 只有客户端失败时，比较实际端点和协议。受限网络下还要检查客户端的独立代理和证书设置。
- 使用记录出现请求后，核对实际模型和费用。若完全没有站内请求，检查客户端是否仍指向其他地址。
