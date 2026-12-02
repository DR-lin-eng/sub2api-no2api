export default {
  baseUrl: 'Base URL',
  baseUrlHint: 'Leave default for official Anthropic API',
  apiKeyRequired: 'API Key *',
  apiKeyPlaceholder: 'sk-ant-api03-...',
  apiKeyHint: 'Your Claude Console API Key',
  modelRoutedProvider: {
    command_code: {
      title: 'Command Code account',
      routing: 'One API key serves three native endpoints: claude-* models use Anthropic Messages, gpt-* models use Responses, all other models use Chat Completions.'
    },
    cline: {
      title: 'Cline account',
      routing: 'Every model is sent through Chat Completions. cline-pass/* models use the ClinePass subscription; other paid models use account credits.'
    },
    balanceHint: 'With the official base URL, the usage column can query the USD credit balance. Custom relay URLs never receive the key for balance queries.',
    catalogHint: 'Built-in model catalog:'
  },
  cnProvider: {
    baseUrlHint: 'Keep the default to use the official {provider} API',
    apiKeyHint: 'Your {provider} API Key',
    accountMode: 'Account mode',
    payg: 'Pay as you go',
    coding: 'Coding plan',
    apiProtocol: 'Upstream protocol',
    protocolEndpoints: 'Protocol endpoints',
    chatCompletions: 'Chat Completions',
    adaptive: 'Adaptive by inbound API',
    anthropic: 'Anthropic Messages',
    responses: 'Responses API',
    protocolHint: 'Existing accounts default to Chat Completions. Adaptive uses the provider-native endpoint for each inbound API.',
    zhipuOrganization: 'Organization ID',
    zhipuProject: 'Project ID',
    zhipuTeamHint: 'Optional. Team Coding Plans require the organization ID; the project ID is sent when provided.',
    refresh: 'Refresh',
    noPublicEndpoint: 'No public quota endpoint',
    window: {
      '5h': '5h',
      weekly: '7d',
      monthly: '30d',
    },
  },
  multimodal: {
    baseUrlHint: 'Required. Base URL of the upstream OpenAI-compatible media service, e.g. https://your-upstream.example.com/v1. No default endpoint is built in.',
    apiKeyHint: 'API Key for the upstream media service',
  },
  opencode: {
    plan: 'OpenCode plan',
    planGo: 'Go subscription',
    planZen: 'Zen pay as you go',
    protocolRules: 'Model protocol routing',
    protocolRulesHint: 'First matching exact model ID or trailing * pattern wins. Unmatched models use Chat Completions.',
    protocolPatternPlaceholder: 'grok-* or deepseek-v4-flash',
    addProtocolRule: 'Add rule',
    removeProtocolRule: 'Remove rule',
    restoreProtocolRules: 'Restore defaults',
    protocolFallback: '* unmatched -> Chat Completions',
  },
}
