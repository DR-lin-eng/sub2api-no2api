package protocol

// ParseGatewayRequest 解析网关请求体并返回结构化结果。
// protocol 指定请求协议格式（domain.PlatformAnthropic / domain.PlatformGemini），
// 不同协议使用不同的 system/messages 字段名。
func ParseGatewayRequest(body *RequestBodyRef, protocol string) (*ParsedRequest, error) {
	return parseGatewayRequest(body, protocol, true)
}

// ParseGatewayRequestValidated returns the same result as ParseGatewayRequest
// but skips the full-body JSON check. Use it only when the caller validated the
// same bytes and later edits were made through sjson. Later refreshes of the
// ranges after body rewrites still validate.
func ParseGatewayRequestValidated(body *RequestBodyRef, protocol string) (*ParsedRequest, error) {
	return parseGatewayRequest(body, protocol, false)
}

func parseGatewayRequest(body *RequestBodyRef, protocol string, validate bool) (*ParsedRequest, error) {
	parsed := &ParsedRequest{Body: body}
	if err := ParseGatewayRequestBody(parsed, protocol, validate); err != nil {
		return nil, err
	}
	return parsed, nil
}
