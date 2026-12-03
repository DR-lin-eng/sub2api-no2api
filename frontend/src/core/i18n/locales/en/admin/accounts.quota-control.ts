export default {
  title: 'Quota Control',
  hint: 'Configure cost window, session limits, client affinity and other scheduling controls.',
  windowCost: {
    label: '5h Window Cost Limit',
    hint: 'Limit account cost usage within the 5-hour window',
    limit: 'Cost Threshold',
    limitPlaceholder: '50',
    limitHint: 'Account will not participate in new scheduling after reaching threshold',
    stickyReserve: 'Sticky Reserve',
    stickyReservePlaceholder: '10',
    stickyReserveHint: 'Additional reserve for sticky sessions'
  },
  sessionLimit: {
    label: 'Session Count Limit',
    hint: 'Limit the number of active concurrent sessions',
    maxSessions: 'Max Sessions',
    maxSessionsPlaceholder: '3',
    maxSessionsHint: 'Maximum number of active concurrent sessions',
    idleTimeout: 'Idle Timeout',
    idleTimeoutPlaceholder: '5',
    idleTimeoutHint: 'Sessions will be released after idle timeout'
  },
  rpmLimit: {
    label: 'RPM Limit',
    hint: 'Limit requests per minute to protect upstream accounts',
    baseRpm: 'Base RPM',
    baseRpmPlaceholder: '15',
    baseRpmHint: 'Max requests per minute, 0 or empty means no limit',
    strategy: 'RPM Strategy',
    strategyTiered: 'Tiered Model',
    strategyStickyExempt: 'Sticky Exempt',
    strategyTieredHint: 'Green → Yellow → Sticky only → Blocked, progressive throttling',
    strategyStickyExemptHint: 'Only sticky sessions allowed when over limit',
    strategyHint: 'Tiered: gradually restrict when exceeded; Sticky Exempt: existing sessions unrestricted',
    stickyBuffer: 'Sticky Buffer',
    stickyBufferPlaceholder: 'Default: 20% of base RPM',
    stickyBufferHint: 'Extra requests allowed for sticky sessions after exceeding base RPM. Leave empty to use default (20% of base RPM, min 1)',
    userMsgQueue: 'User Message Rate Control',
    userMsgQueueHint: 'Rate-limit user messages to avoid triggering upstream RPM limits',
    umqModeOff: 'Off',
    umqModeThrottle: 'Throttle',
    umqModeSerialize: 'Serialize',
  },
  tlsFingerprint: {
    label: 'TLS Fingerprint Simulation',
    hint: 'Keep a stable TLS fingerprint per account; OpenAI OAuth defaults to an account-specific variant',
    defaultProfile: 'Built-in Default (account variant)',
    randomProfile: 'Stable account assignment'
  },
  sessionIdMasking: {
    label: 'Session ID Masking',
    hint: 'When enabled, fixes the session ID in metadata.user_id for 15 minutes, making upstream think requests come from the same session'
  },
  cacheTTLOverride: {
    label: 'Cache TTL Override',
    hint: 'Force all cache creation tokens to be billed as the selected TTL tier (5m or 1h)',
    target: 'Target TTL',
    targetHint: 'Select the TTL tier for billing'
  },
  customBaseUrl: {
    label: 'Custom Relay URL',
    hint: 'Forward requests to a custom relay service. Proxy URL will be passed as a query parameter.',
    urlHint: 'Relay service URL (e.g., https://relay.example.com)',
    openaiHint: 'Forward OpenAI OAuth/Codex model requests to a custom relay. OAuth authorization and refresh still use OpenAI.',
    openaiUrlHint: 'Codex relay base (e.g., https://codex-relay.oaifree.com/backend-api/codex)',
  },
  clientAffinity: {
    label: 'Client Affinity Scheduling',
    hint: 'When enabled, new sessions prefer accounts previously used by this client to reduce account switching'
  }
}
