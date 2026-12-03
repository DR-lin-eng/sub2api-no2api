export default {
  title: '配额控制',
  hint: '配置费用窗口、会话限制、客户端亲和等调度控制。',
  windowCost: {
    label: '5h窗口费用控制',
    hint: '限制账号在5小时窗口内的费用使用',
    limit: '费用阈值',
    limitPlaceholder: '50',
    limitHint: '达到阈值后不参与新请求调度',
    stickyReserve: '粘性预留额度',
    stickyReservePlaceholder: '10',
    stickyReserveHint: '为粘性会话预留的额外额度'
  },
  sessionLimit: {
    label: '会话数量控制',
    hint: '限制同时活跃的会话数量',
    maxSessions: '最大会话数',
    maxSessionsPlaceholder: '3',
    maxSessionsHint: '同时活跃的最大会话数量',
    idleTimeout: '空闲超时',
    idleTimeoutPlaceholder: '5',
    idleTimeoutHint: '会话空闲超时后自动释放'
  },
  rpmLimit: {
    label: 'RPM 限制',
    hint: '限制每分钟请求数量，保护上游账号',
    baseRpm: '基础 RPM',
    baseRpmPlaceholder: '15',
    baseRpmHint: '每分钟最大请求数，0 或留空表示不限制',
    strategy: 'RPM 策略',
    strategyTiered: '三区模型',
    strategyStickyExempt: '粘性豁免',
    strategyTieredHint: '绿区→黄区→仅粘性→阻塞，逐步限流',
    strategyStickyExemptHint: '超限后仅允许粘性会话',
    strategyHint: '三区模型: 超限后逐步限制; 粘性豁免: 已有会话不受限',
    stickyBuffer: '粘性缓冲区',
    stickyBufferPlaceholder: '默认: base RPM 的 20%',
    stickyBufferHint: '超过 base RPM 后，粘性会话额外允许的请求数。为空则使用默认值（base RPM 的 20%，最小为 1）',
    userMsgQueue: '用户消息限速',
    userMsgQueueHint: '对用户消息施加发送限制，避免触发上游 RPM 限制',
    umqModeOff: '关闭',
    umqModeThrottle: '软性限速',
    umqModeSerialize: '串行队列',
  },
  tlsFingerprint: {
    label: 'TLS 指纹模拟',
    hint: '为账号固定稳定的 TLS 指纹；OpenAI OAuth 默认使用账号独立变体',
    defaultProfile: '内置默认（账号独立变体）',
    randomProfile: '按账号稳定分配'
  },
  sessionIdMasking: {
    label: '会话 ID 伪装',
    hint: '启用后将在 15 分钟内固定 metadata.user_id 中的 session ID，使上游认为请求来自同一会话'
  },
  cacheTTLOverride: {
    label: '缓存 TTL 强制替换',
    hint: '将所有缓存创建 token 强制按指定的 TTL 类型（5分钟或1小时）计费',
    target: '目标 TTL',
    targetHint: '选择计费使用的 TTL 类型'
  },
  customBaseUrl: {
    label: '自定义转发地址',
    hint: '启用后将请求转发到自定义中继服务，代理地址将作为 URL 参数传递给中继服务',
    urlHint: '中继服务地址（如 https://relay.example.com）',
    openaiHint: '将 OpenAI OAuth/Codex 模型请求转发到自定义网关；OAuth 授权和刷新仍使用 OpenAI 官方地址',
    openaiUrlHint: 'Codex 网关地址（如 https://codex-relay.oaifree.com/backend-api/codex）',
  },
  clientAffinity: {
    label: '客户端亲和调度',
    hint: '启用后，新会话会优先调度到该客户端之前使用过的账号，避免频繁切换账号'
  }
}
