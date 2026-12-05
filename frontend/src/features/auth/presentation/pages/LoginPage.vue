<template>
  <AuthLayout>
    <div v-if="opaqueDocument" role="alert" class="space-y-4 text-center">
      <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-amber-100 text-amber-700 dark:bg-amber-950/40 dark:text-amber-200">
        <Icon name="externalLink" size="lg" />
      </div>
      <div>
        <h2 class="text-xl font-semibold text-gray-900 dark:text-white">
          {{ t('auth.embeddedLoginTitle') }}
        </h2>
        <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
          {{ t('auth.embeddedLoginDescription') }}
        </p>
      </div>
      <a
        :href="topLevelLoginUrl"
        target="_blank"
        rel="noopener noreferrer"
        class="btn btn-primary inline-flex w-full items-center justify-center gap-2"
      >
        <Icon name="externalLink" size="md" />
        {{ t('auth.openTopLevelLogin') }}
      </a>
    </div>

    <div v-else class="space-y-6">
      <!-- Title -->
      <div class="text-center">
        <h2 class="text-2xl font-bold text-gray-900 dark:text-white">
          {{ t('auth.welcomeBack') }}
        </h2>
        <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
          {{ t('auth.signInToAccount') }}
        </p>
      </div>

      <div
        v-if="settingsLoadFailed"
        role="alert"
        class="rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/30 dark:text-amber-200"
      >
        <p>{{ t('auth.settingsLoadFailed') }}</p>
        <button
          type="button"
          class="mt-2 inline-flex items-center gap-2 font-medium text-amber-900 underline underline-offset-2 hover:text-amber-700 dark:text-amber-100 dark:hover:text-amber-50"
          :disabled="settingsLoading"
          @click="loadPublicSettings(true)"
        >
          <Icon name="refresh" size="sm" :class="{ 'animate-spin': settingsLoading }" />
          {{ t('common.retry') }}
        </button>
      </div>

      <!-- Login Form -->
      <form @submit.prevent="handleLogin" class="space-y-5">
        <!-- Email Input -->
        <div>
          <label for="email" class="input-label">
            {{ t('auth.emailLabel') }}
          </label>
          <div class="relative">
            <div class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-3.5">
              <Icon name="mail" size="md" class="text-gray-400 dark:text-dark-500" />
            </div>
            <input
              id="email"
              v-model="formData.email"
              type="email"
              required
              autofocus
              autocomplete="email"
              :disabled="authActionDisabled"
              class="input pl-11"
              :class="{ 'input-error': errors.email }"
              :placeholder="t('auth.emailPlaceholder')"
            />
          </div>
        </div>

        <!-- Password Input -->
        <div>
          <label for="password" class="input-label">
            {{ t('auth.passwordLabel') }}
          </label>
          <div class="relative">
            <div class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-3.5">
              <Icon name="lock" size="md" class="text-gray-400 dark:text-dark-500" />
            </div>
            <input
              id="password"
              v-model="formData.password"
              :type="showPassword ? 'text' : 'password'"
              required
              autocomplete="current-password"
              :disabled="authActionDisabled"
              class="input pl-11 pr-11"
              :class="{ 'input-error': errors.password }"
              :placeholder="t('auth.passwordPlaceholder')"
            />
            <button
              type="button"
              @click="showPassword = !showPassword"
              :disabled="authActionDisabled"
              class="absolute inset-y-0 right-0 flex items-center pr-3.5 text-gray-400 transition-colors hover:text-gray-600 dark:hover:text-dark-300"
            >
              <Icon v-if="showPassword" name="eyeOff" size="md" />
              <Icon v-else name="eye" size="md" />
            </button>
          </div>
          <div class="mt-1 flex items-center justify-between">
            <span></span>
            <router-link
              v-if="passwordResetEnabled && !backendModeEnabled"
              to="/forgot-password"
              class="text-sm font-medium text-primary-600 transition-colors hover:text-primary-500 dark:text-primary-400 dark:hover:text-primary-300"
            >
              {{ t('auth.forgotPassword') }}
            </router-link>
          </div>
        </div>

        <div v-if="externalHumanVerificationReady">
          <HumanVerificationWidget
            ref="turnstileRef"
            :provider="humanVerificationProvider"
            :site-key="turnstileSiteKey"
            :api-endpoint="humanVerificationAPIEndpoint"
            :tencent-region="tencentCaptchaRegion"
            :aliyun-scene-id="aliyunCaptchaSceneId"
            :aliyun-prefix="aliyunCaptchaPrefix"
            :aliyun-region="aliyunCaptchaRegion"
            @verify="onTurnstileVerify"
            @expire="onTurnstileExpire"
            @error="onTurnstileError"
          />
        </div>

        <LocalCaptchaWidget
          v-else-if="localCaptchaRequired"
          ref="localCaptchaRef"
          v-model:captcha-id="localCaptchaId"
          v-model:captcha-code="localCaptchaCode"
          :disabled="authActionDisabled"
          input-id="login-local-captcha"
        />

        <!-- Submit Button -->
        <button
          type="submit"
          :disabled="
            authActionDisabled ||
            (inlineHumanVerificationRequired && !turnstileToken) ||
            (localCaptchaRequired && (!localCaptchaId || !localCaptchaCode))
          "
          class="btn btn-primary w-full"
        >
          <svg
            v-if="isLoading"
            class="-ml-1 mr-2 h-4 w-4 animate-spin text-white"
            fill="none"
            viewBox="0 0 24 24"
          >
            <circle
              class="opacity-25"
              cx="12"
              cy="12"
              r="10"
              stroke="currentColor"
              stroke-width="4"
            ></circle>
            <path
              class="opacity-75"
              fill="currentColor"
              d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
            ></path>
          </svg>
          <Icon v-else name="login" size="md" class="mr-2" />
          {{ isLoading ? t('auth.signingIn') : t('auth.signIn') }}
        </button>

        <LoginAgreementPrompt
          v-if="loginAgreementEnabled"
          :accepted="agreementAccepted"
          :documents="loginAgreementDocuments"
          :mode="loginAgreementMode"
          :updated-at="loginAgreementUpdatedAt"
          :visible="showAgreementModal"
          @accept="acceptLoginAgreement"
          @reject="rejectLoginAgreement"
          @open="showAgreementModal = true"
        />

        <div v-if="showPasskeyLogin || showOAuthLogin" class="space-y-3 pt-1">
          <div class="flex items-center gap-3">
            <div class="h-px flex-1 bg-gray-200 dark:bg-dark-700"></div>
            <span class="text-xs text-gray-500 dark:text-dark-400">
              {{ t('auth.oauthOrContinue') }}
            </span>
            <div class="h-px flex-1 bg-gray-200 dark:bg-dark-700"></div>
          </div>

          <button
            v-if="showPasskeyLogin"
            type="button"
            class="btn btn-secondary w-full"
            :disabled="authActionDisabled"
            @click="handlePasskeyLogin"
          >
            <Icon name="key" size="md" class="mr-2" />
            {{ passkeyLoading ? t('auth.passkeySigningIn') : t('auth.passkeySignIn') }}
          </button>

          <EmailOAuthButtons
            :disabled="authActionDisabled"
            :github-enabled="githubOAuthEnabled"
            :google-enabled="googleOAuthEnabled"
            :show-divider="false"
            @start="handleOAuthStart"
          />

          <LinuxDoOAuthSection
            v-if="linuxdoOAuthEnabled"
            :disabled="authActionDisabled"
            :show-divider="false"
            @start="handleOAuthStart"
          />
          <DingTalkOAuthSection
            v-if="dingtalkOAuthEnabled"
            :disabled="authActionDisabled"
            :show-divider="false"
            @start="handleOAuthStart"
          />
          <WechatOAuthSection
            v-if="wechatOAuthEnabled"
            :disabled="authActionDisabled"
            :show-divider="false"
            @start="handleOAuthStart"
          />
          <OidcOAuthSection
            v-if="oidcOAuthEnabled"
            :disabled="authActionDisabled"
            :provider-name="oidcOAuthProviderName"
            :show-divider="false"
            @start="handleOAuthStart"
          />
        </div>
      </form>
    </div>

    <!-- Footer -->
    <template v-if="!backendModeEnabled && !opaqueDocument && publicSettingsLoaded && registrationEnabled" #footer>
      <p class="text-gray-500 dark:text-dark-400">
        {{ t('auth.dontHaveAccount') }}
        <router-link
          :to="registerTo"
          class="font-medium text-primary-600 transition-colors hover:text-primary-500 dark:text-primary-400 dark:hover:text-primary-300"
        >
          {{ t('auth.signUp') }}
        </router-link>
      </p>
    </template>
  </AuthLayout>

  <!-- 2FA Modal -->
  <TotpLoginModal
    v-if="show2FAModal"
    ref="totpModalRef"
    :temp-token="totpTempToken"
    :user-email-masked="totpUserEmailMasked"
    @verify="handle2FAVerify"
    @cancel="handle2FACancel"
  />
</template>

<script setup lang="ts">
import { computed, ref, reactive, onMounted, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AuthLayout from '@/common/widgets/layout/AuthLayout.vue'
import LinuxDoOAuthSection from '@/features/auth/presentation/widgets/LinuxDoOAuthSection.vue'
import DingTalkOAuthSection from '@/features/auth/presentation/widgets/DingTalkOAuthSection.vue'
import OidcOAuthSection from '@/features/auth/presentation/widgets/OidcOAuthSection.vue'
import WechatOAuthSection from '@/features/auth/presentation/widgets/WechatOAuthSection.vue'
import EmailOAuthButtons from '@/features/auth/presentation/widgets/EmailOAuthButtons.vue'
import LoginAgreementPrompt from '@/features/auth/presentation/widgets/LoginAgreementPrompt.vue'
import TotpLoginModal from '@/features/auth/presentation/widgets/TotpLoginDialog.vue'
import LocalCaptchaWidget from '@/features/auth/presentation/widgets/LocalCaptchaWidget.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import HumanVerificationWidget from '@/features/auth/presentation/widgets/HumanVerificationWidget.vue'
import { useAuthStore } from '@/features/auth/presentation/stores/authStore'
import { useAppStore } from '@/core/stores/appStore'
import {
  buildOAuthLoginStartURL,
  isWeChatWebOAuthEnabled,
  startOAuthLogin,
} from '@/features/auth/data/datasources/authOAuthActions'
import {
  clearCredentialKeyPrefetch,
  isTotp2FARequired,
  prefetchCredentialKey,
} from '@/features/auth/data/datasources/authSessionActions'
import type { OAuthLoginStart } from '@/features/auth/data/dtos/authDtos'
import type {
  ActionCaptchaRequestProof,
  LoginAgreementDocument,
  TotpLoginResponse
} from '@/types'
import { extractI18nErrorMessage } from '@/core/utils/apiError'
import { clearAllAffiliateReferralCodes } from '@/core/utils/oauthAffiliate'
import { buildPreservedRouteLocation, readQueryRecord } from '@/core/utils/referralQuery'
import { safeLocalStorage, safeSessionStorage } from '@/core/utils/safeStorage'
import { isOpaqueDocument } from '@/core/utils/embedded-url'
import {
  resolveHumanVerification,
  type AliyunCaptchaRegion,
  type ExternalHumanVerificationProvider,
  type TencentCaptchaRegion
} from '@/core/services/humanVerification'

const { t } = useI18n()
const LOGIN_AGREEMENT_STORAGE_KEY = 'sub2api_login_agreement_consent'

// ==================== Router & Stores ====================

const router = useRouter()
const authStore = useAuthStore()
const appStore = useAppStore()
const registerTo = computed(() =>
  buildPreservedRouteLocation(
    '/register',
    readQueryRecord(router.currentRoute?.value?.query),
    router.currentRoute?.value?.path || '/login',
  ),
)

// ==================== State ====================

const isLoading = ref<boolean>(false)
const passkeyLoading = ref<boolean>(false)
const errorMessage = ref<string>('')
const showPassword = ref<boolean>(false)
const publicSettingsLoaded = ref<boolean>(false)
const registrationEnabled = ref<boolean>(false)
const settingsLoading = ref<boolean>(false)
const settingsLoadFailed = ref<boolean>(false)
const opaqueDocument = computed(() => isOpaqueDocument())
const topLevelLoginUrl = computed(() => {
  if (typeof window === 'undefined') return '/login'
  try {
    const url = new URL(window.location.href)
    for (const key of ['ui_mode', 'src_host', 'src_url', 'user_id', 'theme', 'lang']) {
      url.searchParams.delete(key)
    }
    return url.toString()
  } catch {
    return '/login'
  }
})

// Public settings
const turnstileEnabled = ref<boolean>(false)
const turnstileSiteKey = ref<string>('')
const humanVerificationProvider = ref<ExternalHumanVerificationProvider>('turnstile')
const humanVerificationAPIEndpoint = ref<string>('')
const tencentCaptchaRegion = ref<TencentCaptchaRegion>('cn')
const aliyunCaptchaSceneId = ref<string>('')
const aliyunCaptchaPrefix = ref<string>('')
const aliyunCaptchaRegion = ref<AliyunCaptchaRegion>('cn')
const localCaptchaEnabled = ref<boolean>(false)
const linuxdoOAuthEnabled = ref<boolean>(false)
const dingtalkOAuthEnabled = ref<boolean>(false)
const wechatOAuthEnabled = ref<boolean>(false)
const backendModeEnabled = ref<boolean>(false)
const oidcOAuthEnabled = ref<boolean>(false)
const oidcOAuthProviderName = ref<string>('OIDC')
const githubOAuthEnabled = ref<boolean>(false)
const googleOAuthEnabled = ref<boolean>(false)
const passwordResetEnabled = ref<boolean>(false)
const passkeyEnabled = ref<boolean>(false)
const loginAgreementEnabled = ref<boolean>(false)
const loginAgreementMode = ref<'modal' | 'checkbox' | string>('modal')
const loginAgreementUpdatedAt = ref<string>('')
const loginAgreementRevision = ref<string>('')
const loginAgreementDocuments = ref<LoginAgreementDocument[]>([])
const agreementAccepted = ref<boolean>(false)
const showAgreementModal = ref<boolean>(false)

// Turnstile
const turnstileRef = ref<InstanceType<typeof HumanVerificationWidget> | null>(null)
const turnstileToken = ref<string>('')
const localCaptchaRef = ref<InstanceType<typeof LocalCaptchaWidget> | null>(null)
const localCaptchaId = ref<string>('')
const localCaptchaCode = ref<string>('')

// 2FA state
const show2FAModal = ref<boolean>(false)
const totpTempToken = ref<string>('')
const totpUserEmailMasked = ref<string>('')
const totpModalRef = ref<InstanceType<typeof TotpLoginModal> | null>(null)

const formData = reactive({
  email: '',
  password: ''
})

const errors = reactive({
  email: '',
  password: '',
  turnstile: '',
  localCaptcha: ''
})

const validationToastMessage = computed(
  () => errors.email || errors.password || errors.turnstile || errors.localCaptcha || ''
)

const agreementGateActive = computed(
  () => loginAgreementEnabled.value && !agreementAccepted.value
)

const authActionDisabled = computed(
  () =>
    isLoading.value ||
    passkeyLoading.value ||
    settingsLoading.value ||
    !publicSettingsLoaded.value ||
    agreementGateActive.value
)

const showPasskeyLogin = computed(
  () => passkeyEnabled.value && typeof window.PublicKeyCredential !== 'undefined'
)

const localCaptchaRequired = computed(
  () => publicSettingsLoaded.value && localCaptchaEnabled.value && !turnstileEnabled.value
)

const tencentCaptchaEnabled = computed(
  () => turnstileEnabled.value && humanVerificationProvider.value === 'tencent'
)

const aliyunCaptchaEnabled = computed(
  () => turnstileEnabled.value && humanVerificationProvider.value === 'aliyun'
)

const actionCaptchaEnabled = computed(
  () => tencentCaptchaEnabled.value || aliyunCaptchaEnabled.value
)

const externalHumanVerificationReady = computed(() => {
  if (!turnstileEnabled.value) return false
  if (humanVerificationProvider.value === 'cap') return Boolean(humanVerificationAPIEndpoint.value)
  if (humanVerificationProvider.value === 'aliyun') {
    return Boolean(aliyunCaptchaSceneId.value && aliyunCaptchaPrefix.value)
  }
  return Boolean(turnstileSiteKey.value)
})

const inlineHumanVerificationRequired = computed(
  () => turnstileEnabled.value && !tencentCaptchaEnabled.value
)

const showOAuthLogin = computed(
  () =>
    !backendModeEnabled.value &&
    (linuxdoOAuthEnabled.value ||
      dingtalkOAuthEnabled.value ||
      wechatOAuthEnabled.value ||
      oidcOAuthEnabled.value ||
      githubOAuthEnabled.value ||
      googleOAuthEnabled.value)
)

watch(validationToastMessage, (value, previousValue) => {
  if (value && value !== previousValue) {
    appStore.showError(value)
  }
})

// ==================== Lifecycle ====================

async function loadPublicSettings(force = false): Promise<void> {
  settingsLoading.value = true
  settingsLoadFailed.value = false

  try {
    const loadedSettings = await appStore.fetchPublicSettings(force)
    // A forced refresh may fail while an earlier injected/cache snapshot is
    // still usable. Keep that snapshot instead of blanking the login form.
    const settings = loadedSettings || appStore.cachedPublicSettings
    if (!settings) {
      throw new Error('Public settings are unavailable')
    }

    const verification = resolveHumanVerification(settings)
    turnstileEnabled.value = verification.external
    turnstileSiteKey.value = verification.siteKey
    humanVerificationAPIEndpoint.value = verification.apiEndpoint
    humanVerificationProvider.value = verification.externalProvider
    tencentCaptchaRegion.value = verification.tencentRegion
    aliyunCaptchaSceneId.value = verification.aliyunSceneId
    aliyunCaptchaPrefix.value = verification.aliyunPrefix
    aliyunCaptchaRegion.value = verification.aliyunRegion
    localCaptchaEnabled.value = verification.provider === 'local'
    linuxdoOAuthEnabled.value = settings.linuxdo_oauth_enabled
    dingtalkOAuthEnabled.value = settings.dingtalk_oauth_enabled ?? false
    wechatOAuthEnabled.value = isWeChatWebOAuthEnabled(settings)
    backendModeEnabled.value = settings.backend_mode_enabled
    oidcOAuthEnabled.value = settings.oidc_oauth_enabled
    oidcOAuthProviderName.value = settings.oidc_oauth_provider_name || 'OIDC'
    githubOAuthEnabled.value = settings.github_oauth_enabled
    googleOAuthEnabled.value = settings.google_oauth_enabled
    registrationEnabled.value = settings.registration_enabled === true
    passwordResetEnabled.value = settings.password_reset_enabled
    passkeyEnabled.value = settings.passkey_enabled === true
    applyLoginAgreementSettings(settings)
    publicSettingsLoaded.value = true
  } catch (error) {
    settingsLoadFailed.value = true
    console.error('Failed to load public settings:', error)
  } finally {
    settingsLoading.value = false
  }
}

onMounted(async () => {
  if (opaqueDocument.value) return

  clearCredentialKeyPrefetch()
  void prefetchCredentialKey()

  const expiredFlag = safeSessionStorage.getItem('auth_expired')
  if (expiredFlag) {
    safeSessionStorage.removeItem('auth_expired')
    const message = t('auth.reloginRequired')
    errorMessage.value = message
    appStore.showWarning(message)
  }

  await loadPublicSettings()
})

// ==================== Login Agreement ====================

function applyLoginAgreementSettings(settings: {
  login_agreement_enabled?: boolean
  login_agreement_mode?: string
  login_agreement_updated_at?: string
  login_agreement_revision?: string
  login_agreement_documents?: LoginAgreementDocument[]
}): void {
  const documents = Array.isArray(settings.login_agreement_documents)
    ? settings.login_agreement_documents.filter((doc) => doc.title?.trim())
    : []
  loginAgreementDocuments.value = documents
  loginAgreementEnabled.value = settings.login_agreement_enabled === true && documents.length > 0
  loginAgreementMode.value = settings.login_agreement_mode === 'checkbox' ? 'checkbox' : 'modal'
  loginAgreementUpdatedAt.value = settings.login_agreement_updated_at || ''
  loginAgreementRevision.value =
    settings.login_agreement_revision ||
    `${loginAgreementUpdatedAt.value}:${documents.map((doc) => `${doc.id}:${doc.title}`).join('|')}`

  agreementAccepted.value = !loginAgreementEnabled.value || hasAcceptedLoginAgreement(loginAgreementRevision.value)
  showAgreementModal.value =
    loginAgreementEnabled.value && !agreementAccepted.value && loginAgreementMode.value !== 'checkbox'
}

function hasAcceptedLoginAgreement(revision: string): boolean {
  if (!revision) {
    return false
  }
  try {
    const raw = safeLocalStorage.getItem(LOGIN_AGREEMENT_STORAGE_KEY)
    if (!raw) {
      return false
    }
    const parsed = JSON.parse(raw) as { revision?: string }
    return parsed.revision === revision
  } catch {
    return false
  }
}

function acceptLoginAgreement(): void {
  if (loginAgreementRevision.value) {
    safeLocalStorage.setItem(
      LOGIN_AGREEMENT_STORAGE_KEY,
      JSON.stringify({
        revision: loginAgreementRevision.value,
        accepted_at: new Date().toISOString()
      })
    )
  }
  agreementAccepted.value = true
  showAgreementModal.value = false
}

function rejectLoginAgreement(): void {
  safeLocalStorage.removeItem(LOGIN_AGREEMENT_STORAGE_KEY)
  agreementAccepted.value = false
  showAgreementModal.value = false
  appStore.showWarning(t('legal.loginAgreementPrompt.loginRejectedWarning'))
}

// ==================== Turnstile Handlers ====================

function onTurnstileVerify(token: string): void {
  turnstileToken.value = token
  errors.turnstile = ''
}

function onTurnstileExpire(): void {
  turnstileToken.value = ''
  errors.turnstile = t('auth.turnstileExpired')
}

function onTurnstileError(): void {
  turnstileToken.value = ''
  errors.turnstile = t('auth.turnstileFailed')
}

function resetHumanVerification(): void {
  turnstileRef.value?.reset()
  turnstileToken.value = ''
}

async function acquireActionCaptchaProof(): Promise<ActionCaptchaRequestProof | null> {
  if (!actionCaptchaEnabled.value) return null
  return (await turnstileRef.value?.verifyAction()) || null
}

// ==================== Validation ====================

function validateForm(): boolean {
  // Reset errors
  errors.email = ''
  errors.password = ''
  errors.turnstile = ''
  errors.localCaptcha = ''

  let isValid = true

  if (agreementGateActive.value) {
    appStore.showWarning(t('legal.loginAgreementPrompt.loginRequiredWarning'))
    if (loginAgreementMode.value !== 'checkbox') {
      showAgreementModal.value = true
    }
    return false
  }

  // Email validation
  if (!formData.email.trim()) {
    errors.email = t('auth.emailRequired')
    isValid = false
  } else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(formData.email)) {
    errors.email = t('auth.invalidEmail')
    isValid = false
  }

  // Password validation
  if (!formData.password) {
    errors.password = t('auth.passwordRequired')
    isValid = false
  } else if (formData.password.length < 6) {
    errors.password = t('auth.passwordMinLength')
    isValid = false
  }

  // Turnstile validation
  if (inlineHumanVerificationRequired.value && !turnstileToken.value) {
    errors.turnstile = t('auth.completeVerification')
    isValid = false
  }

  if (localCaptchaRequired.value && (!localCaptchaId.value || !localCaptchaCode.value)) {
    errors.localCaptcha = t('auth.localCaptchaRequired')
    isValid = false
  }

  return isValid
}

// ==================== Form Handlers ====================

async function handleLogin(): Promise<void> {
  // Clear previous error
  errorMessage.value = ''

  // Validate form
  if (!validateForm()) {
    return
  }

  isLoading.value = true

  try {
    const actionProof = await acquireActionCaptchaProof()
    if (actionCaptchaEnabled.value && !actionProof) return

    // Call auth store login
    const response = await authStore.login({
      email: formData.email,
      password: formData.password,
      captcha_token: inlineHumanVerificationRequired.value ? turnstileToken.value : undefined,
      captcha_id: localCaptchaRequired.value ? localCaptchaId.value : undefined,
      captcha_code: localCaptchaRequired.value ? localCaptchaCode.value : undefined,
      ...(actionProof || {})
    })

    // Check if 2FA is required
    if (isTotp2FARequired(response)) {
      const totpResponse = response as TotpLoginResponse
      totpTempToken.value = totpResponse.temp_token || ''
      totpUserEmailMasked.value = totpResponse.user_email_masked || ''
      show2FAModal.value = true
      isLoading.value = false
      return
    }

    // Show success toast
    clearAllAffiliateReferralCodes()
    appStore.showSuccess(t('auth.loginSuccess'))

    // Redirect to dashboard or intended route
    const redirectTo = (router.currentRoute.value.query.redirect as string) || '/dashboard'
    await router.push(redirectTo)
  } catch (error: unknown) {
    void prefetchCredentialKey()
    if (localCaptchaRequired.value) {
      await localCaptchaRef.value?.reset()
    }

    errorMessage.value = extractI18nErrorMessage(error, t, 'auth.errors', t('auth.loginFailed'))

    // Also show error toast
    appStore.showError(errorMessage.value)
  } finally {
    if (turnstileEnabled.value) resetHumanVerification()
    isLoading.value = false
  }
}

async function handlePasskeyLogin(): Promise<void> {
  if (agreementGateActive.value) {
    appStore.showWarning(t('legal.loginAgreementPrompt.loginRequiredWarning'))
    if (loginAgreementMode.value !== 'checkbox') {
      showAgreementModal.value = true
    }
    return
  }

  passkeyLoading.value = true
  try {
    const actionProof = await acquireActionCaptchaProof()
    if (actionCaptchaEnabled.value && !actionProof) return
    await authStore.loginWithPasskey(actionProof || undefined)
    clearAllAffiliateReferralCodes()
    appStore.showSuccess(t('auth.loginSuccess'))
    const redirectTo = (router.currentRoute.value.query.redirect as string) || '/dashboard'
    await router.push(redirectTo)
  } catch (error: unknown) {
    const fallback = error instanceof DOMException && error.name === 'NotAllowedError'
      ? t('auth.passkeyCancelled')
      : t('auth.passkeyFailed')
    errorMessage.value = extractI18nErrorMessage(error, t, 'auth.errors', fallback)
    appStore.showError(errorMessage.value)
  } finally {
    if (actionCaptchaEnabled.value) resetHumanVerification()
    passkeyLoading.value = false
  }
}

async function handleOAuthStart(request: OAuthLoginStart): Promise<void> {
  if (authActionDisabled.value) return
  if (!actionCaptchaEnabled.value) {
    window.location.href = buildOAuthLoginStartURL(request)
    return
  }

  isLoading.value = true
  try {
    const proof = await acquireActionCaptchaProof()
    if (!proof) return
    const result = await startOAuthLogin(request, proof)
    window.location.href = result.authorize_url
  } catch (error: unknown) {
    errorMessage.value = extractI18nErrorMessage(
      error,
      t,
      'auth.errors',
      t('auth.turnstileFailed')
    )
    appStore.showError(errorMessage.value)
  } finally {
    resetHumanVerification()
    isLoading.value = false
  }
}

// ==================== 2FA Handlers ====================

async function handle2FAVerify(code: string): Promise<void> {
  if (totpModalRef.value) {
    totpModalRef.value.setVerifying(true)
  }

  try {
    await authStore.login2FA(totpTempToken.value, code)

    // Close modal and show success
    show2FAModal.value = false
    clearAllAffiliateReferralCodes()
    appStore.showSuccess(t('auth.loginSuccess'))

    // Redirect to dashboard or intended route
    const redirectTo = (router.currentRoute.value.query.redirect as string) || '/dashboard'
    await router.push(redirectTo)
  } catch (error: unknown) {
    const err = error as { message?: string; response?: { data?: { message?: string } } }
    const message = err.response?.data?.message || err.message || t('auth.twoFactor.failed')

    if (totpModalRef.value) {
      totpModalRef.value.setError(message)
      totpModalRef.value.setVerifying(false)
    }
  }
}

function handle2FACancel(): void {
  show2FAModal.value = false
  totpTempToken.value = ''
  totpUserEmailMasked.value = ''
  if (localCaptchaRequired.value) {
    void localCaptchaRef.value?.reset()
  }
}
</script>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: all 0.3s ease;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}
</style>
