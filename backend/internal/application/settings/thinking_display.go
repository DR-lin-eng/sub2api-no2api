package settings

// ThinkingDisplayMode 取值：思考摘要注入的三档强度。
const (
	// ThinkingDisplayModeOff 不做任何 thinking 归一化。
	ThinkingDisplayModeOff = "off"
	// ThinkingDisplayModeDisplayOnly 只处理「已经在思考、但摘要被隐藏」的请求。
	// 不改变是否思考，因此不增加 token、不影响 messages 层缓存。
	ThinkingDisplayModeDisplayOnly = "display_only"
	// ThinkingDisplayModeForce 额外为完全未携带 thinking 的请求注入思考。
	// 这会真正开启思考：增加 token 消耗，并使 messages 层 prompt 缓存失效。
	ThinkingDisplayModeForce = "force"
)
