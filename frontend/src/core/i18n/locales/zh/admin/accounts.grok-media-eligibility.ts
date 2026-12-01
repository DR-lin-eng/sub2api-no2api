export default {
  title: '媒体生成资格',
  hint: '控制该 Grok OAuth 账号是否可被图片和视频生成请求选中。',
  auto: '自动判断',
  enabled: '强制启用',
  disabled: '强制禁用',
  current: '当前判定：',
  eligible: '可用',
  ineligible: '不可用',
  loading: '正在读取媒体资格…',
  loadFailed: '无法读取媒体资格',
  autoHint: '自动判断只会清除手工覆盖，不会主动触发媒体请求。',
  forceEnableWarning: '强制启用会绕过自动资格检查，仅应对已确认支持生图/生视频的账号使用。',
  saveFailed: '媒体资格未更新，请重试。',
  reasons: {
    eligible: '已确认付费资格',
    billing_inconclusive: 'Billing 信息不明确',
    billing_forbidden: 'Billing 接口拒绝访问',
    billing_free_tier: 'Free 账号',
    billing_unobserved: '尚未探测到 Billing',
    override_enabled: '手工强制启用',
    override_disabled: '手工强制禁用',
    non_oauth: '非 OAuth 账号',
    not_grok: '非 Grok 账号'
  }
}
