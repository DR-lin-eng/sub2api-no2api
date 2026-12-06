package service

import tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"

// Compatibility names retain the pre-migration application API.
var CheckTokenVersion = tokenrefresh.CheckTokenVersion

var BuildClaudeAccountCredentials = tokenrefresh.BuildClaudeAccountCredentials

var ClaudeProviderRefreshPolicy = tokenrefresh.ClaudeProviderRefreshPolicy

var NewOAuthRefreshAPI = tokenrefresh.NewOAuthRefreshAPI

type OAuthRefreshAPI = tokenrefresh.OAuthRefreshAPI

var OpenAIProviderRefreshPolicy = tokenrefresh.OpenAIProviderRefreshPolicy

var ProvideOAuthRefreshAPI = tokenrefresh.ProvideOAuthRefreshAPI
