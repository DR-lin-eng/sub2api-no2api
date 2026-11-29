# urlvalidator

上游 URL/SSRF 安全校验。文件索引：`validator.go` 及测试；`public.go` 为用户提交的图片 URL 提供独立的公开地址策略。

`ValidatePublicHTTPURL` 校验协议、凭据和字面量地址；调用方仍须对 DNS 结果逐一执行 `ValidatePublicIP`，并将已验证 IP 固定为连接目标，重定向的每一跳都重新校验。`ResolvePublicIPs` 返回可固定拨号的公网地址，并拒绝所有混合结果中的特殊地址。管理员的私网上游例外不得放宽用户图片策略。

共享 `httpclient` 在启用解析校验时缓存已校验地址并把请求 Host 固定到对应数值 IP，同时保留原始 Host 和 TLS SNI。普通上游的直接拨号器也在 socket 建立前重复解析、校验并固定目标。
