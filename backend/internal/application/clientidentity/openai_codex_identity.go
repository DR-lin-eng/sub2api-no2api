package clientidentity

import (
	"net/http"
	"strings"
	"sync/atomic"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/google/uuid"
)

var codexIdentityEnforcement = func() *atomic.Bool {
	v := &atomic.Bool{}
	v.Store(true)
	return v
}()

func SetCodexIdentityEnforcementEnabled(enabled bool) {
	codexIdentityEnforcement.Store(enabled)
}

// SetCodexOriginatorNormalizationEnabled is retained for source compatibility
// with the previous rollback switch. Identity enforcement supersedes the
// narrower originator-only normalization behavior.
func SetCodexOriginatorNormalizationEnabled(enabled bool) {
	SetCodexIdentityEnforcementEnabled(enabled)
}

type codexCanonicalUserAgentResolverHolder struct {
	resolve func() string
}

// The gateway calls this on every OAuth request. An atomic resolver snapshot
// avoids adding a process-wide RWMutex to the request hot path.
var codexCanonicalUAResolver atomic.Pointer[codexCanonicalUserAgentResolverHolder]

func SetCodexCanonicalUserAgentResolver(resolver func() string) {
	if resolver == nil {
		codexCanonicalUAResolver.Store(nil)
		return
	}
	codexCanonicalUAResolver.Store(&codexCanonicalUserAgentResolverHolder{resolve: resolver})
}

// CodexCanonicalUserAgent returns the current canonical Codex client identity
// without reading persistent settings on the request path.
func CodexCanonicalUserAgent() string {
	return ResolveCodexOutboundIdentity("").UserAgent
}

// CodexCanonicalAuthIdentity returns the paired identity used by auth.openai.com
// token exchange, refresh, and whoami requests. The credential surface does not
// send the inference-only version header.
func CodexCanonicalAuthIdentity() (userAgent, originator string) {
	identity := ResolveCodexOutboundIdentity("")
	return identity.UserAgent, identity.Originator
}

// ApplyCodexCanonicalAuthIdentity applies the credential-surface identity pair.
func ApplyCodexCanonicalAuthIdentity(h http.Header) {
	if h == nil {
		return
	}
	userAgent, originator := CodexCanonicalAuthIdentity()
	h.Set("user-agent", userAgent)
	h.Set("originator", originator)
}

// CodexCanonicalClientVersion returns the version paired with the canonical UA.
func CodexCanonicalClientVersion() string {
	return ResolveCodexOutboundIdentity("").Version
}

func codexCanonicalUserAgent() string {
	if holder := codexCanonicalUAResolver.Load(); holder != nil && holder.resolve != nil {
		if ua := strings.TrimSpace(holder.resolve()); ua != "" {
			return ua
		}
	}
	return appsettings.CodexCLIUserAgent
}

type codexOutboundIdentity struct {
	UserAgent  string `json:"-" yaml:"-"`
	Originator string `json:"-" yaml:"-"`
	Version    string `json:"-" yaml:"-"`
}

func ResolveCodexOutboundIdentity(candidateUA string) codexOutboundIdentity {
	canonical := codexCanonicalUserAgent()
	ua := strings.TrimSpace(candidateUA)
	if ua == "" {
		ua = canonical
	}
	originator, pairedUA, ok := openai.PairCodexClientIdentity(ua)
	if !ok || appsettings.NormalizeCodexClientVersion(openai.CodexUserAgentVersion(pairedUA)) == "" {
		if originator, pairedUA, ok = openai.PairCodexClientIdentity(canonical); !ok || appsettings.NormalizeCodexClientVersion(openai.CodexUserAgentVersion(pairedUA)) == "" {
			originator, pairedUA = openai.CodexCLIOriginator, appsettings.CodexCLIUserAgent
		}
	}
	// An explicit client identity owns both version tokens. In Desktop UAs the
	// leading version belongs to the engine; the trailer is the app build.
	return codexOutboundIdentity{
		UserAgent: pairedUA, Originator: originator,
		Version: openai.CodexUserAgentVersion(pairedUA),
	}
}

func EnsureCodexIdentityHeaders(h http.Header) {
	if h == nil {
		return
	}
	identity := ResolveCodexOutboundIdentity("")
	if strings.TrimSpace(h.Get("user-agent")) == "" {
		h.Set("user-agent", identity.UserAgent)
	}
	if strings.TrimSpace(h.Get("originator")) == "" {
		h.Set("originator", identity.Originator)
	}
	if strings.TrimSpace(h.Get("version")) == "" {
		h.Set("version", identity.Version)
	}
	h.Set("OpenAI-Beta", "responses=experimental")
}

func ApplyOpenAICodexProbeHeaders(h http.Header) {
	if h == nil {
		return
	}
	EnsureCodexIdentityHeaders(h)
	h.Set("X-Codex-Window-ID", uuid.NewString())
}

func EnforceCodexIdentityHeaders(h http.Header) {
	EnforceCodexIdentityHeadersWithUA(h, "")
}

func EnforceCodexIdentityHeadersWithUA(h http.Header, overrideUA string) {
	if h == nil || h.Get("originator") == "" {
		return
	}
	if !codexIdentityEnforcement.Load() {
		pairCodexIdentityHeaders(h)
		return
	}
	identity := ResolveCodexOutboundIdentity(overrideUA)
	h.Set("user-agent", identity.UserAgent)
	h.Set("originator", identity.Originator)
	h.Set("version", identity.Version)
}

func pairCodexIdentityHeaders(h http.Header) {
	identity := ResolveCodexOutboundIdentity(h.Get("user-agent"))
	h.Set("user-agent", identity.UserAgent)
	h.Set("originator", identity.Originator)
	h.Set("version", identity.Version)
}
