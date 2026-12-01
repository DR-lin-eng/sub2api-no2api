export default {
  title: 'Media Generation Eligibility',
  hint: 'Controls whether this Grok OAuth account may be selected for image and video generation.',
  auto: 'Automatic detection',
  enabled: 'Force enable',
  disabled: 'Force disable',
  current: 'Current decision:',
  eligible: 'Eligible',
  ineligible: 'Not eligible',
  loading: 'Loading eligibility…',
  loadFailed: 'Unable to load media eligibility',
  autoHint: 'Automatic detection only clears the manual override; it does not trigger a media request.',
  forceEnableWarning: 'Force enable bypasses automatic eligibility checks. Use only for accounts confirmed to support image/video generation.',
  saveFailed: 'Media eligibility was not updated. Please retry.',
  reasons: {
    eligible: 'Paid entitlement confirmed',
    billing_inconclusive: 'Billing information inconclusive',
    billing_forbidden: 'Billing endpoint forbidden',
    billing_free_tier: 'Free tier account',
    billing_unobserved: 'Billing not observed yet',
    override_enabled: 'Manually forced enabled',
    override_disabled: 'Manually forced disabled',
    non_oauth: 'Non-OAuth account',
    not_grok: 'Not a Grok account'
  }
}
