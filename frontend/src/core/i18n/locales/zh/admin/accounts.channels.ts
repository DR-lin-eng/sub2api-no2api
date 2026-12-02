export default {
  baseUrl: 'Base URL',
  baseUrlHint: '留空使用官方 Anthropic API',
  apiKeyRequired: 'API Key *',
  apiKeyPlaceholder: 'sk-ant-api03-...',
  apiKeyHint: '您的 Claude Console API Key',
  modelRoutedProvider: {
    command_code: {
      title: 'Command Code 账号',
      routing: '同一 API Key 对应三个原生端点：claude-* 模型走 Anthropic Messages，gpt-* 模型走 Responses，其余模型走 Chat Completions。'
    },
    cline: {
      title: 'Cline 账号',
      routing: '所有模型统一走 Chat Completions。cline-pass/* 模型使用 ClinePass 订阅额度，其余付费模型扣账户积分。'
    },
    balanceHint: '使用官方 Base URL 时，用量列可查询美元积分余额；自定义中转地址不会被发送 Key 用于余额查询。',
    catalogHint: '内置模型目录：'
  },
  cnProvider: {
    baseUrlHint: '保持默认值以使用 {provider} 官方 API',
    apiKeyHint: '您的 {provider} API Key',
    accountMode: '接入模式',
    payg: '按量付费',
    coding: 'Coding Plan',
    apiProtocol: '上游协议',
    protocolEndpoints: '协议端点',
    chatCompletions: 'Chat Completions',
    adaptive: '按入站 API 自适应',
    anthropic: 'Anthropic Messages',
    responses: 'Responses API',
    protocolHint: '存量账号默认保持 Chat Completions；自适应模式会按入站 API 使用供应商原生端点。',
    zhipuOrganization: '组织 ID',
    zhipuProject: '项目 ID',
    zhipuTeamHint: '可选。团队版 Coding Plan 必须填写组织 ID；项目 ID 非空时一并发送。',
    refresh: '刷新',
    noPublicEndpoint: '无公开额度接口',
    window: {
      '5h': '5 小时',
      weekly: '7 天',
      monthly: '30 天',
    },
  },
  multimodal: {
    baseUrlHint: '必填。上游 OpenAI 兼容媒体服务的地址，例如 https://your-upstream.example.com/v1；不内置任何默认端点。',
    apiKeyHint: '上游媒体服务的 API Key',
  },
  opencode: {
    plan: 'OpenCode 套餐',
    planGo: 'Go 订阅',
    planZen: 'Zen 按量付费',
    protocolRules: '模型协议分流',
    protocolRulesHint: '按顺序匹配精确模型 ID 或末尾 * 通配；未命中时使用 Chat Completions。',
    protocolPatternPlaceholder: 'grok-* 或 deepseek-v4-flash',
    addProtocolRule: '添加规则',
    removeProtocolRule: '删除规则',
    restoreProtocolRules: '恢复默认',
    protocolFallback: '* 未命中 -> Chat Completions',
  },
}
