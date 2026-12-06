//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/websearch"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestIsOnlyWebSearchToolInBody_WebSearchType(t *testing.T) {
	require.True(t, isOnlyWebSearchToolInBody([]byte(`{"tools":[{"type":"web_search"}]}`)))
}

func TestIsOnlyWebSearchToolInBody_WebSearch2025Type(t *testing.T) {
	require.True(t, isOnlyWebSearchToolInBody([]byte(`{"tools":[{"type":"web_search_20250305"}]}`)))
}

func TestIsOnlyWebSearchToolInBody_GoogleSearchType(t *testing.T) {
	require.True(t, isOnlyWebSearchToolInBody([]byte(`{"tools":[{"type":"google_search"}]}`)))
}

func TestIsOnlyWebSearchToolInBody_NameWebSearch(t *testing.T) {
	require.True(t, isOnlyWebSearchToolInBody([]byte(`{"tools":[{"name":"web_search"}]}`)))
}

func TestIsOnlyWebSearchToolInBody_NameWebSearch2025(t *testing.T) {
	require.True(t, isOnlyWebSearchToolInBody([]byte(`{"tools":[{"name":"web_search_20250305"}]}`)))
}

func TestIsOnlyWebSearchToolInBody_NameGoogleSearch(t *testing.T) {
	require.True(t, isOnlyWebSearchToolInBody([]byte(`{"tools":[{"name":"google_search"}]}`)))
}

func TestIsOnlyWebSearchToolInBody_MultipleTools(t *testing.T) {
	require.False(t, isOnlyWebSearchToolInBody(
		[]byte(`{"tools":[{"type":"web_search"},{"type":"text_editor"}]}`)))
}

func TestIsOnlyWebSearchToolInBody_NoTools(t *testing.T) {
	require.False(t, isOnlyWebSearchToolInBody([]byte(`{"model":"claude-3"}`)))
}

func TestIsOnlyWebSearchToolInBody_EmptyToolsArray(t *testing.T) {
	require.False(t, isOnlyWebSearchToolInBody([]byte(`{"tools":[]}`)))
}

func TestIsOnlyWebSearchToolInBody_NonWebSearchTool(t *testing.T) {
	require.False(t, isOnlyWebSearchToolInBody([]byte(`{"tools":[{"type":"text_editor"}]}`)))
}

func TestIsOnlyWebSearchToolInBody_ToolsNotArray(t *testing.T) {
	require.False(t, isOnlyWebSearchToolInBody([]byte(`{"tools":"web_search"}`)))
}

func TestExtractSearchQueryFromBody_StringContent(t *testing.T) {
	body := `{"messages":[{"role":"user","content":"what is golang"}]}`
	require.Equal(t, "what is golang", extractSearchQueryFromBody([]byte(body)))
}

func TestExtractSearchQueryFromBody_ArrayContent(t *testing.T) {
	body := `{"messages":[{"role":"user","content":[{"type":"text","text":"search this"}]}]}`
	require.Equal(t, "search this", extractSearchQueryFromBody([]byte(body)))
}

func TestExtractSearchQueryFromBody_MultipleMessages(t *testing.T) {
	body := `{"messages":[{"role":"user","content":"first"},{"role":"assistant","content":"ok"},{"role":"user","content":"second"}]}`
	require.Equal(t, "second", extractSearchQueryFromBody([]byte(body)))
}

func TestExtractSearchQueryFromBody_LastMessageNotUser(t *testing.T) {
	body := `{"messages":[{"role":"user","content":"q"},{"role":"assistant","content":"a"}]}`
	require.Equal(t, "", extractSearchQueryFromBody([]byte(body)))
}

func TestExtractSearchQueryFromBody_EmptyMessages(t *testing.T) {
	require.Equal(t, "", extractSearchQueryFromBody([]byte(`{"messages":[]}`)))
}

func TestExtractSearchQueryFromBody_NoMessages(t *testing.T) {
	require.Equal(t, "", extractSearchQueryFromBody([]byte(`{"model":"claude-3"}`)))
}

func TestExtractSearchQueryFromBody_ArrayContentSkipsEmptyText(t *testing.T) {
	body := `{"messages":[{"role":"user","content":[{"type":"image"},{"type":"text","text":""},{"type":"text","text":"real query"}]}]}`
	require.Equal(t, "real query", extractSearchQueryFromBody([]byte(body)))
}

func TestExtractSearchQueryFromBody_ArrayContentNoTextBlock(t *testing.T) {
	body := `{"messages":[{"role":"user","content":[{"type":"image","source":{}}]}]}`
	require.Equal(t, "", extractSearchQueryFromBody([]byte(body)))
}

func TestBuildSearchResultBlocks_WithResults(t *testing.T) {
	results := []websearch.SearchResult{
		{URL: "https://a.com", Title: "A", Snippet: "snippet a", PageAge: "2 days"},
		{URL: "https://b.com", Title: "B", Snippet: "snippet b"},
	}
	blocks := buildSearchResultBlocks(results)
	require.Len(t, blocks, 2)
	require.Equal(t, "web_search_result", blocks[0]["type"])
	require.Equal(t, "https://a.com", blocks[0]["url"])
	require.Equal(t, "snippet a", blocks[0]["page_content"])
	require.Equal(t, "2 days", blocks[0]["page_age"])
	// Second result has no PageAge
	require.Equal(t, "https://b.com", blocks[1]["url"])
	_, hasPageAge := blocks[1]["page_age"]
	require.False(t, hasPageAge)
}

func TestBuildSearchResultBlocks_Empty(t *testing.T) {
	blocks := buildSearchResultBlocks(nil)
	require.Empty(t, blocks)
}

func TestBuildSearchResultBlocks_SnippetEmpty(t *testing.T) {
	blocks := buildSearchResultBlocks([]websearch.SearchResult{{URL: "https://x.com", Title: "X", Snippet: ""}})
	_, hasContent := blocks[0]["page_content"]
	require.False(t, hasContent)
}

func TestBuildTextSummary_WithResults(t *testing.T) {
	results := []websearch.SearchResult{
		{URL: "https://a.com", Title: "A", Snippet: "desc a"},
	}
	summary := buildTextSummary("test query", results)
	require.Contains(t, summary, "test query")
	require.Contains(t, summary, "1. **A**")
	require.Contains(t, summary, "https://a.com")
}

func TestBuildTextSummary_NoResults(t *testing.T) {
	summary := buildTextSummary("test", nil)
	require.Contains(t, summary, "No search results found for: test")
}

// webSearchToolBody is a valid request body with exactly one web_search tool.
var webSearchToolBody = []byte(`{"tools":[{"type":"web_search"}],"messages":[{"role":"user","content":"test"}]}`)

// nonWebSearchToolBody is a request body without web_search tool.
var nonWebSearchToolBody = []byte(`{"tools":[{"type":"text_editor"}],"messages":[{"role":"user","content":"test"}]}`)

// newAnthropicAPIKeyAccount creates a test Account with the given web search emulation mode.
func newAnthropicAPIKeyAccount(mode string) *domain.Account {
	return &domain.Account{
		ID:       1,
		Platform: domain.PlatformAnthropic,
		Type:     domain.AccountTypeAPIKey,
		Extra:    map[string]any{domain.FeatureKeyWebSearchEmulation: mode},
	}
}

// setGlobalWebSearchConfig stores a config in the global cache used by SettingService.IsWebSearchEmulationEnabled.
func setGlobalWebSearchConfig(cfg *appsettings.WebSearchEmulationConfig) {
	repo := testutil.NewSettingRepositoryStub()
	svc := appsettings.NewSettingService(repo, nil)
	if err := svc.SaveWebSearchEmulationConfig(context.Background(), cfg); err != nil {
		panic(err)
	}
}

// clearGlobalWebSearchConfig resets the global cache to force re-read.
func clearGlobalWebSearchConfig() {
	appsettings.WebSearchEmulationCache.Store((*appsettings.CachedWebSearchEmulationConfig)(nil))
}

// newSettingServiceForWebSearchTest creates a SettingService with a mock repo pre-loaded with config.
func newSettingServiceForWebSearchTest(enabled bool) *appsettings.SettingService {
	repo := testutil.NewSettingRepositoryStub()
	cfg := &appsettings.WebSearchEmulationConfig{
		Enabled:   enabled,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "sk-test"}},
	}
	data, _ := json.Marshal(cfg)
	repo.Data[domain.SettingKeyWebSearchEmulationConfig] = string(data)
	return appsettings.NewSettingService(repo, &config.Config{})
}

// newChannelServiceWithCache creates a ChannelService with a pre-built cache containing the channel.
func newChannelServiceWithCache(groupID int64, ch *domain.Channel) *routing.ChannelService {
	var svc *routing.ChannelService
	cache := &testutil.ChannelFixture{
		ChannelByGroupID: map[int64]*domain.Channel{groupID: ch},
		ByID:             map[int64]*domain.Channel{ch.ID: ch},
		GroupPlatform:    map[int64]string{},
		LoadedAt:         time.Now(),
	}
	svc = newTestChannelServiceFromFixture(cache)
	return svc
}

func TestShouldEmulateWebSearch_NilManager(t *testing.T) {
	appsettings.SetWebSearchManager(nil)
	defer appsettings.SetWebSearchManager(nil)

	settingSvc := newSettingServiceForWebSearchTest(true)
	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	svc := &GatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc)}
	account := newAnthropicAPIKeyAccount(domain.WebSearchModeEnabled)
	require.False(t, svc.shouldEmulateWebSearch(context.Background(), account, nil, webSearchToolBody))
}

func TestShouldEmulateWebSearch_NotOnlyWebSearchTool(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)

	settingSvc := newSettingServiceForWebSearchTest(true)
	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	svc := &GatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc)}
	account := newAnthropicAPIKeyAccount(domain.WebSearchModeEnabled)
	require.False(t, svc.shouldEmulateWebSearch(context.Background(), account, nil, nonWebSearchToolBody))
}

func TestShouldEmulateWebSearch_GlobalDisabled(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)

	// Global config disabled
	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   false,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	settingSvc := newSettingServiceForWebSearchTest(false)
	svc := &GatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc)}
	account := newAnthropicAPIKeyAccount(domain.WebSearchModeEnabled)
	require.False(t, svc.shouldEmulateWebSearch(context.Background(), account, nil, webSearchToolBody))
}

func TestShouldEmulateWebSearch_AccountDisabled(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)

	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	settingSvc := newSettingServiceForWebSearchTest(true)
	svc := &GatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc)}
	account := newAnthropicAPIKeyAccount(domain.WebSearchModeDisabled)
	require.False(t, svc.shouldEmulateWebSearch(context.Background(), account, nil, webSearchToolBody))
}

func TestShouldEmulateWebSearch_AccountEnabled(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)

	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	settingSvc := newSettingServiceForWebSearchTest(true)
	svc := &GatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc)}
	account := newAnthropicAPIKeyAccount(domain.WebSearchModeEnabled)
	require.True(t, svc.shouldEmulateWebSearch(context.Background(), account, nil, webSearchToolBody))
}

func TestShouldEmulateWebSearch_OpenAIAPIKeyEnabled(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)
	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	settingSvc := newSettingServiceForWebSearchTest(true)
	account := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Extra:    map[string]any{domain.FeatureKeyWebSearchEmulation: domain.WebSearchModeEnabled},
	}
	require.True(t, shouldEmulateWebSearchFor(context.Background(), settingSvc, nil, account, nil, webSearchToolBody))
}

func TestShouldEmulateWebSearch_OpenAIOAuthKeepsNativeSearch(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)
	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	settingSvc := newSettingServiceForWebSearchTest(true)
	account := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra:    map[string]any{domain.FeatureKeyWebSearchEmulation: domain.WebSearchModeEnabled},
	}
	require.False(t, shouldEmulateWebSearchFor(context.Background(), settingSvc, nil, account, nil, webSearchToolBody))
}

func TestShouldEmulateWebSearch_DefaultMode_ChannelEnabled(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)

	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	settingSvc := newSettingServiceForWebSearchTest(true)
	ch := &domain.Channel{
		ID:     10,
		Status: domain.StatusActive,
		FeaturesConfig: map[string]any{
			domain.FeatureKeyWebSearchEmulation: map[string]any{domain.PlatformAnthropic: true},
		},
	}
	channelSvc := newChannelServiceWithCache(42, ch)
	svc := &GatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc), channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc)}

	account := newAnthropicAPIKeyAccount(domain.WebSearchModeDefault)
	groupID := int64(42)
	require.True(t, svc.shouldEmulateWebSearch(context.Background(), account, &groupID, webSearchToolBody))
}

func TestShouldEmulateWebSearch_DefaultMode_ChannelDisabled(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)

	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	settingSvc := newSettingServiceForWebSearchTest(true)
	ch := &domain.Channel{
		ID:     10,
		Status: domain.StatusActive,
		FeaturesConfig: map[string]any{
			domain.FeatureKeyWebSearchEmulation: map[string]any{domain.PlatformAnthropic: false},
		},
	}
	channelSvc := newChannelServiceWithCache(42, ch)
	svc := &GatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc), channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc)}

	account := newAnthropicAPIKeyAccount(domain.WebSearchModeDefault)
	groupID := int64(42)
	require.False(t, svc.shouldEmulateWebSearch(context.Background(), account, &groupID, webSearchToolBody))
}

func TestShouldEmulateWebSearch_DefaultMode_NilGroupID(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)

	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	settingSvc := newSettingServiceForWebSearchTest(true)
	svc := &GatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc)}
	account := newAnthropicAPIKeyAccount(domain.WebSearchModeDefault)
	// nil groupID + default mode → falls through to channel check → returns false
	require.False(t, svc.shouldEmulateWebSearch(context.Background(), account, nil, webSearchToolBody))
}

func TestShouldEmulateWebSearch_DefaultMode_NilChannelService(t *testing.T) {
	mgr := websearch.NewManager([]websearch.ProviderConfig{{Type: "brave", APIKey: "k"}}, nil)
	appsettings.SetWebSearchManager(mgr)
	defer appsettings.SetWebSearchManager(nil)

	setGlobalWebSearchConfig(&appsettings.WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []appsettings.WebSearchProviderConfig{{Type: "brave", APIKey: "k"}},
	})
	defer clearGlobalWebSearchConfig()

	settingSvc := newSettingServiceForWebSearchTest(true)
	svc := &GatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc), channelService: nil}
	account := newAnthropicAPIKeyAccount(domain.WebSearchModeDefault)
	groupID := int64(42)
	// nil channelService + default mode → returns false
	require.False(t, svc.shouldEmulateWebSearch(context.Background(), account, &groupID, webSearchToolBody))
}
