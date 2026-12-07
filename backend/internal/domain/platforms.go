package domain

// PlatformGateway identifies the gateway owner that serves a concrete platform.
type PlatformGateway string

const (
	PlatformGatewayAnthropic   PlatformGateway = "anthropic"
	PlatformGatewayOpenAI      PlatformGateway = "openai"
	PlatformGatewayGemini      PlatformGateway = "gemini"
	PlatformGatewayAntigravity PlatformGateway = "antigravity"
	PlatformGatewayMultimodal  PlatformGateway = "multimodal"
)

// PlatformSpec is the static registry entry of a concrete (non-composite)
// platform. Behavior stays with each platform owner; the registry only answers
// membership questions that used to be repeated as hand-written lists.
type PlatformSpec struct {
	ID          string
	DisplayName string
	Gateway     PlatformGateway
	// CNProvider marks the Kimi / Zhipu / DeepSeek / MiniMax family that shares
	// balance and Coding Plan probes.
	CNProvider bool
	// MultiProtocol marks API-key providers served by the OpenAI gateway with
	// adaptive Chat Completions / Responses / Anthropic routing.
	MultiProtocol bool
	// ModelRouted marks multi-model aggregators whose upstream protocol is chosen
	// per model through protocol_rules instead of the inbound protocol.
	ModelRouted bool
}

// platformList order is the display order; new platforms are appended.
var platformList = []PlatformSpec{
	{ID: PlatformAnthropic, DisplayName: "Anthropic", Gateway: PlatformGatewayAnthropic},
	{ID: PlatformOpenAI, DisplayName: "OpenAI", Gateway: PlatformGatewayOpenAI},
	{ID: PlatformGemini, DisplayName: "Gemini", Gateway: PlatformGatewayGemini},
	{ID: PlatformAntigravity, DisplayName: "Antigravity", Gateway: PlatformGatewayAntigravity},
	{ID: PlatformGrok, DisplayName: "Grok", Gateway: PlatformGatewayOpenAI},
	{ID: PlatformKimi, DisplayName: "Kimi", Gateway: PlatformGatewayOpenAI, CNProvider: true, MultiProtocol: true},
	{ID: PlatformZhipu, DisplayName: "Zhipu GLM", Gateway: PlatformGatewayOpenAI, CNProvider: true, MultiProtocol: true},
	{ID: PlatformDeepseek, DisplayName: "DeepSeek", Gateway: PlatformGatewayOpenAI, CNProvider: true, MultiProtocol: true},
	{ID: PlatformMiniMax, DisplayName: "MiniMax", Gateway: PlatformGatewayOpenAI, CNProvider: true, MultiProtocol: true},
	{ID: PlatformOpenCodeGo, DisplayName: "OpenCode", Gateway: PlatformGatewayOpenAI, MultiProtocol: true, ModelRouted: true},
	{ID: PlatformTypeSafe, DisplayName: "TypeSafe / Jev", Gateway: PlatformGatewayAnthropic},
	{ID: PlatformMultimodal, DisplayName: "Multimodal", Gateway: PlatformGatewayMultimodal},
	{ID: PlatformCommandCode, DisplayName: "Command Code", Gateway: PlatformGatewayOpenAI, MultiProtocol: true, ModelRouted: true},
	{ID: PlatformOllamaCloud, DisplayName: "Ollama Cloud", Gateway: PlatformGatewayOpenAI, MultiProtocol: true},
	{ID: PlatformCline, DisplayName: "Cline", Gateway: PlatformGatewayOpenAI, MultiProtocol: true, ModelRouted: true},
}

var platformIndex = func() map[string]int {
	index := make(map[string]int, len(platformList))
	for i, spec := range platformList {
		index[spec.ID] = i
	}
	return index
}()

// Platforms returns a copy of every concrete platform in display order.
func Platforms() []PlatformSpec {
	out := make([]PlatformSpec, len(platformList))
	copy(out, platformList)
	return out
}

// LookupPlatform returns the registry entry; composite and unknown IDs report false.
func LookupPlatform(id string) (PlatformSpec, bool) {
	i, ok := platformIndex[id]
	if !ok {
		return PlatformSpec{}, false
	}
	return platformList[i], true
}

// IsConcretePlatform reports whether id is a registered concrete platform.
func IsConcretePlatform(id string) bool {
	_, ok := platformIndex[id]
	return ok
}

// PlatformIDsWhere returns matching concrete platform IDs in display order.
func PlatformIDsWhere(match func(PlatformSpec) bool) []string {
	out := make([]string, 0, len(platformList))
	for _, spec := range platformList {
		if match(spec) {
			out = append(out, spec.ID)
		}
	}
	return out
}

// ConcretePlatformIDs returns every concrete platform ID in display order.
func ConcretePlatformIDs() []string {
	return PlatformIDsWhere(func(PlatformSpec) bool { return true })
}

// IsCNProviderPlatform reports whether id belongs to the CN single-vendor family.
func IsCNProviderPlatform(id string) bool {
	spec, ok := LookupPlatform(id)
	return ok && spec.CNProvider
}

// IsMultiProtocolPlatform reports whether id is a multi-protocol API-key provider.
func IsMultiProtocolPlatform(id string) bool {
	spec, ok := LookupPlatform(id)
	return ok && spec.MultiProtocol
}

// IsModelRoutedPlatform reports whether id routes its upstream protocol per model.
func IsModelRoutedPlatform(id string) bool {
	spec, ok := LookupPlatform(id)
	return ok && spec.ModelRouted
}

// UsesOpenAIGateway reports whether id is served by the OpenAI gateway family.
func UsesOpenAIGateway(id string) bool {
	spec, ok := LookupPlatform(id)
	return ok && spec.Gateway == PlatformGatewayOpenAI
}
