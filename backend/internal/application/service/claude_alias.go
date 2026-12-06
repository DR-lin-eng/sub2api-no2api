package service

import claudeupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/claude"

// Compatibility names retain the pre-migration application API.
type ClaudeRefreshCoordinator = claudeupstream.ClaudeRefreshCoordinator

type ClaudeTokenProvider = claudeupstream.ClaudeTokenProvider

type ClaudeTokenRefresher = claudeupstream.ClaudeTokenRefresher

type CookieAuthInput = claudeupstream.CookieAuthInput

type ExchangeCodeInput = claudeupstream.ExchangeCodeInput

type GenerateAuthURLResult = claudeupstream.GenerateAuthURLResult

var NewClaudeTokenProvider = claudeupstream.NewClaudeTokenProvider

var NewClaudeTokenRefresher = claudeupstream.NewClaudeTokenRefresher

var NewOAuthService = claudeupstream.NewOAuthService

type OAuthService = claudeupstream.OAuthService

var ProvideClaudeTokenProvider = claudeupstream.ProvideClaudeTokenProvider

var ProvideOAuthService = claudeupstream.ProvideOAuthService
