package protocol

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	upstreamResponseModelObserverContextKey = "upstream_response_model_observer"
	UpstreamResponseModelMaxLength          = 200
)

// upstreamResponseModelObserver tracks one forwarding attempt or WebSocket
// turn. A terminal declaration wins. Observation never affects forwarding.
// Billing also ignores it unless a channel explicitly selects response_model;
// a conflict then forces billing back to the existing baseline model.
type UpstreamResponseModelObserver struct {
	first    string
	terminal string
	conflict bool

	// Anthropic usage.speed declarations; trusted only when they agree.
	tier         string
	tierConflict bool
}

func (o *UpstreamResponseModelObserver) Observe(model string, terminal bool) {
	if o == nil {
		return
	}
	model = NormalizeObservedUpstreamResponseModel(model)
	if model == "" {
		return
	}
	if current := o.Model(); current != "" && !strings.EqualFold(current, model) {
		o.conflict = true
	}
	if terminal {
		o.terminal = model
		return
	}
	if o.first == "" {
		o.first = model
	}
}

func NormalizeObservedUpstreamResponseModel(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	count := 0
	for offset := range model {
		count++
		if count > UpstreamResponseModelMaxLength {
			return strings.Clone(model[:offset])
		}
	}
	return model
}

func (o *UpstreamResponseModelObserver) ObserveOpenAI(payload []byte, eventType string) {
	if o == nil {
		return
	}
	model := FirstValidTrimmedGJSONModel(payload, "response.model", "model")
	o.Observe(model, isUpstreamResponseModelTerminalEvent(eventType))
}

func (o *UpstreamResponseModelObserver) ObserveAnthropic(payload []byte) {
	if o == nil {
		return
	}
	model := FirstValidTrimmedGJSONModel(payload, "message.model", "model")
	o.Observe(model, false)
	// usage.speed travels with the message object, i.e. only in payloads that
	// declare a model; delta frames skip the extra lookup.
	if model != "" {
		o.observeAnthropicSpeed(payload)
	}
}

func (o *UpstreamResponseModelObserver) ObserveGemini(payload []byte) {
	if o == nil {
		return
	}
	model := FirstValidTrimmedGJSONModel(
		payload,
		"modelVersion",
		"response.modelVersion",
		"response.response.modelVersion",
	)
	// Gemini streams do not have one universal terminal model declaration, so
	// retain the latest declaration.
	o.Observe(model, true)
}

func (o *UpstreamResponseModelObserver) Model() string {
	if o == nil {
		return ""
	}
	if o.terminal != "" {
		return o.terminal
	}
	return o.first
}

func (o *UpstreamResponseModelObserver) Conflict() bool {
	return o != nil && o.conflict
}

func BeginUpstreamResponseModelObservation(c *gin.Context) *UpstreamResponseModelObserver {
	observer := &UpstreamResponseModelObserver{}
	if c != nil {
		c.Set(upstreamResponseModelObserverContextKey, observer)
	}
	return observer
}

func UpstreamResponseModelObserverFromContext(c *gin.Context) *UpstreamResponseModelObserver {
	if c == nil {
		return nil
	}
	value, ok := c.Get(upstreamResponseModelObserverContextKey)
	if !ok {
		return nil
	}
	observer, _ := value.(*UpstreamResponseModelObserver)
	return observer
}

func ObservedUpstreamResponseModel(c *gin.Context) string {
	return UpstreamResponseModelObserverFromContext(c).Model()
}

func ObservedUpstreamResponseModelConflict(c *gin.Context) bool {
	return UpstreamResponseModelObserverFromContext(c).Conflict()
}

func FirstValidTrimmedGJSONModel(payload []byte, paths ...string) string {
	if len(payload) == 0 {
		return ""
	}
	for _, path := range paths {
		value := gjson.GetBytes(payload, path)
		if !value.Exists() || value.Type != gjson.String {
			continue
		}
		if model := strings.TrimSpace(value.String()); model != "" {
			if !gjson.ValidBytes(payload) {
				return ""
			}
			return model
		}
	}
	return ""
}

func isUpstreamResponseModelTerminalEvent(eventType string) bool {
	switch strings.TrimSpace(eventType) {
	case "response.completed", "response.done", "response.failed", "response.incomplete", "response.cancelled", "response.canceled":
		return true
	default:
		return false
	}
}
