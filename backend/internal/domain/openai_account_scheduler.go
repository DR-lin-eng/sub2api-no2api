package domain

type OpenAIAccountScheduleRequest struct {
	RequirePrivacySet       bool
	GroupID                 *int64
	Platform                string
	SessionHash             string
	StickyAccountID         int64
	EphemeralStickyAccount  bool
	StickyPreviousAccountID int64
	StickyWeighted          bool
	SubscriptionPriority    bool
	PreserveStickyBinding   bool
	// DisableStickyEscape keeps task-owner lookups on their bound account even
	// when generic sticky health/concurrency heuristics would prefer another.
	DisableStickyEscape      bool
	ContentSessionConcurrent bool
	PreviousResponseID       string
	PreviousResponseCanMove  bool
	UseUpstreamTokenCost     bool
	RequestedModel           string
	RequiredTransport        OpenAIUpstreamTransport
	RequiredCapability       OpenAIEndpointCapability
	RequiredImageCapability  OpenAIImagesCapability
	RequireCompact           bool
	IsStreaming              bool
	ExcludedIDs              map[int64]struct{}
}

type OpenAIAccountScheduleDecision struct {
	Layer               string
	StickyPreviousHit   bool
	StickySessionHit    bool
	CandidateCount      int
	TopK                int
	LatencyMs           int64
	LoadSkew            float64
	SelectedAccountID   int64
	SelectedAccountType string
}
