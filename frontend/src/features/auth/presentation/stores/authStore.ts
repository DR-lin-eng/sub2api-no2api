/**
 * Authentication Store
 * Manages user authentication state, login/logout, token refresh, and token persistence
 */

import { defineStore } from 'pinia'
import { ref, computed, readonly } from 'vue'
import {
  isTotp2FARequired,
  login as requestLogin,
  login2FA as requestLogin2FA,
  logout as requestLogout,
  refreshToken,
  register as requestRegister,
} from '@/features/auth/data/datasources/authSessionActions'
import { getCurrentUser } from '@/features/auth/data/datasources/authQueries'
import {
  clearTokenMemory,
  getTokenExpiresAtMemory,
  getAccessToken,
  getSessionVersion,
  sessionChangedError,
  rotateAccessToken,
  setAccessToken,
  setRefreshTokenMemory,
  setTokenExpiresAtMemory,
} from '@/core/networks/tokenStore'
import { safeLocalStorage } from '@/core/utils/safeStorage'
import { clearAllAffiliateReferralCodes } from '@/core/utils/oauthAffiliate'
import type {
  User,
  LoginRequest,
  RegisterRequest,
  EncryptedRegisterRequest,
  AuthResponse,
  ActionCaptchaRequestProof
} from '@/types'
import type { LoginResponse, RefreshTokenResponse } from '@/features/auth/data/dtos/authDtos'
import { passkeyAPI } from '@/features/passkeys/data/datasources/passkeyDatasource'

const clearAuthToken = clearTokenMemory
const getTokenExpiresAt = getTokenExpiresAtMemory
const setAuthToken = setAccessToken
const setRefreshToken = setRefreshTokenMemory
function setTokenExpiresAt(expiresIn: number): void {
  setTokenExpiresAtMemory(Date.now() + expiresIn * 1000)
}

const AUTH_USER_KEY = 'auth_user'
const PENDING_AUTH_SESSION_KEY = 'pending_auth_session'
const AUTO_REFRESH_INTERVAL = 60 * 1000 // 60 seconds for user data refresh
const TOKEN_REFRESH_BUFFER = 120 * 1000 // 120 seconds before expiry to refresh token

type PendingAuthTokenField = 'pending_auth_token' | 'pending_oauth_token'

interface PendingAuthSessionSummary {
  token: string
  token_field: PendingAuthTokenField
  provider: string
  redirect?: string
  adoption_required?: boolean
  suggested_display_name?: string
  suggested_avatar_url?: string
}

function normalizePendingAuthTokenField(value: unknown): PendingAuthTokenField {
  return value === 'pending_oauth_token' ? 'pending_oauth_token' : 'pending_auth_token'
}

function getPersistedPendingAuthSession(): PendingAuthSessionSummary | null {
  const raw = safeLocalStorage.getItem(PENDING_AUTH_SESSION_KEY)
  if (!raw) {
    return null
  }

  try {
    const parsed = JSON.parse(raw) as Partial<PendingAuthSessionSummary> | null
    const provider = typeof parsed?.provider === 'string' ? parsed.provider.trim() : ''
    if (!provider) {
      safeLocalStorage.removeItem(PENDING_AUTH_SESSION_KEY)
      return null
    }
    return {
      token: typeof parsed?.token === 'string' ? parsed.token : '',
      token_field: normalizePendingAuthTokenField(parsed?.token_field),
      provider,
      redirect: typeof parsed?.redirect === 'string' ? parsed.redirect : undefined,
      adoption_required: typeof parsed?.adoption_required === 'boolean' ? parsed.adoption_required : undefined,
      suggested_display_name: typeof parsed?.suggested_display_name === 'string' ? parsed.suggested_display_name : undefined,
      suggested_avatar_url: typeof parsed?.suggested_avatar_url === 'string' ? parsed.suggested_avatar_url : undefined
    }
  } catch {
    safeLocalStorage.removeItem(PENDING_AUTH_SESSION_KEY)
    return null
  }
}

function persistPendingAuthSession(session: PendingAuthSessionSummary): void {
  safeLocalStorage.setItem(PENDING_AUTH_SESSION_KEY, JSON.stringify(session))
}

function clearPendingAuthSessionStorage(): void {
  safeLocalStorage.removeItem(PENDING_AUTH_SESSION_KEY)
}

export const useAuthStore = defineStore('auth', () => {
  // ==================== State ====================

  const user = ref<User | null>(null)
  const token = ref<string | null>(null)
  const tokenExpiresAt = ref<number | null>(null) // 过期时间戳（毫秒）
  const roleVerified = ref(false)
  const runMode = ref<'standard' | 'simple'>('standard')
  const pendingAuthSession = ref<PendingAuthSessionSummary | null>(null)
  let refreshIntervalId: ReturnType<typeof setInterval> | null = null
  let tokenRefreshTimeoutId: ReturnType<typeof setTimeout> | null = null
  let authCheckPromise: Promise<void> | null = null

  let profileRequest = 0
  let appliedProfileRequest = 0

  // ==================== Computed ====================

  const isAuthenticated = computed(() => {
    return !!token.value && !!user.value
  })

  const isAdmin = computed(() => {
    return roleVerified.value && user.value?.role === 'admin'
  })

  const canAccessAdmin = computed(() => roleVerified.value && !!user.value &&
    (user.value.role === 'admin' || (user.value.permissions?.length ?? 0) > 0))

  const hasPermission = (permission: string): boolean => {
    if (!roleVerified.value || !user.value) return false
    return user.value.role === 'admin' || (user.value.permissions ?? []).includes(permission)
  }

  const isRoleVerified = computed(() => roleVerified.value)
  const isSimpleMode = computed(() => runMode.value === 'simple')
  const hasPendingAuthSession = computed(() => pendingAuthSession.value !== null)

  // ==================== Actions ====================

  /**
   * Restore an in-memory access token through the backend's HttpOnly refresh
   * cookie. Only the non-sensitive cached profile remains in localStorage.
   */
  async function checkAuth(): Promise<void> {
    if (token.value && user.value) {
      return
    }
    if (authCheckPromise) {
      return authCheckPromise
    }

    authCheckPromise = (async () => {
      pendingAuthSession.value = getPersistedPendingAuthSession()
      // Cached profile data is display-only until /auth/me confirms the role
      // for the access token restored in this tab.
      roleVerified.value = false
      const savedUser = safeLocalStorage.getItem(AUTH_USER_KEY)
      if (savedUser) {
        try {
          user.value = JSON.parse(savedUser)
        } catch {
          safeLocalStorage.removeItem(AUTH_USER_KEY)
        }
      }

      const session = getSessionVersion()
      let response: RefreshTokenResponse
      try {
        response = await refreshToken()
      } catch {
        if (session === getSessionVersion()) clearAuth({ preservePendingAuthSession: true })
        return
      }

      if (session !== getSessionVersion()) return
      setAuthFromResponse(response)
      try {
        await refreshUser()
      } catch {
        // A transient profile request failure must not discard a freshly
        // restored session. refreshUser already clears auth for a real 401.
      }
    })().finally(() => {
      authCheckPromise = null
    })

    return authCheckPromise
  }

  /**
   * Start auto-refresh interval for user data
   * Refreshes user data every 60 seconds
   */
  function startAutoRefresh(): void {
    // Clear existing interval if any
    stopAutoRefresh()

    refreshIntervalId = setInterval(() => {
      if (token.value) {
        refreshUser().catch((error) => {
          console.error('Auto-refresh user failed:', error)
        })
      }
    }, AUTO_REFRESH_INTERVAL)
  }

  /**
   * Stop auto-refresh interval
   */
  function stopAutoRefresh(): void {
    if (refreshIntervalId) {
      clearInterval(refreshIntervalId)
      refreshIntervalId = null
    }
  }

  /**
   * Schedule proactive token refresh before expiry (based on expiry timestamp)
   * @param expiresAtMs - Token expiry timestamp in milliseconds
   */
  function scheduleTokenRefreshAt(expiresAtMs: number): void {
    // Clear any existing timeout
    if (tokenRefreshTimeoutId) {
      clearTimeout(tokenRefreshTimeoutId)
      tokenRefreshTimeoutId = null
    }

    // Calculate remaining time until refresh (buffer time before expiry)
    const now = Date.now()
    const refreshInMs = Math.max(0, expiresAtMs - now - TOKEN_REFRESH_BUFFER)

    if (refreshInMs <= 0) {
      // Token is about to expire or already expired, refresh immediately
      performTokenRefresh()
      return
    }

    tokenRefreshTimeoutId = setTimeout(() => {
      performTokenRefresh()
    }, refreshInMs)
  }

  /**
   * Schedule proactive token refresh before expiry (based on expires_in seconds)
   * @param expiresInSeconds - Token expiry time in seconds from now
   */
  function scheduleTokenRefresh(expiresInSeconds: number): void {
    const expiresAtMs = Date.now() + expiresInSeconds * 1000
    tokenExpiresAt.value = expiresAtMs
    setTokenExpiresAt(expiresInSeconds)
    scheduleTokenRefreshAt(expiresAtMs)
  }

  /**
   * Perform the actual token refresh
   */
  async function performTokenRefresh(): Promise<void> {
    try {
      const session = getSessionVersion()
      const response = await refreshToken()
      if (session !== getSessionVersion()) return

      // Update state
      token.value = response.access_token
      rotateAccessToken(response.access_token)
      if (response.refresh_token) {
        setRefreshToken(response.refresh_token)
      }

      // Schedule next refresh (this also updates the in-memory expiry timestamp)
      scheduleTokenRefresh(response.expires_in)
    } catch (error) {
      console.error('Token refresh failed:', error)
      // Don't clear auth here - the interceptor will handle 401 errors
    }
  }

  /**
   * Stop token refresh timeout
   */
  function stopTokenRefresh(): void {
    if (tokenRefreshTimeoutId) {
      clearTimeout(tokenRefreshTimeoutId)
      tokenRefreshTimeoutId = null
    }
  }

  /**
   * User login
   * @param credentials - Login credentials (email and password)
   * @returns Promise resolving to the login response (may require 2FA)
   * @throws Error if login fails
   */
  async function login(credentials: LoginRequest): Promise<LoginResponse> {
    try {
      const response = await requestLogin(credentials)

      // If 2FA is required, return the response without setting auth state
      if (isTotp2FARequired(response)) {
        return response
      }

      // Set auth state from the response
      setAuthFromResponse(response)

      return response
    } catch (error) {
      // Clear any partial state on error
      clearAuth({ preservePendingAuthSession: pendingAuthSession.value !== null })
      throw error
    }
  }

  /**
   * Complete login with 2FA code
   * @param tempToken - Temporary token from initial login
   * @param totpCode - 6-digit TOTP code
   * @returns Promise resolving to the authenticated user
   * @throws Error if 2FA verification fails
   */
  async function login2FA(tempToken: string, totpCode: string): Promise<User> {
    try {
      const response = await requestLogin2FA({ temp_token: tempToken, totp_code: totpCode })
      setAuthFromResponse(response)
      return user.value!
    } catch (error) {
      clearAuth({ preservePendingAuthSession: pendingAuthSession.value !== null })
      throw error
    }
  }

  async function loginWithPasskey(proof?: ActionCaptchaRequestProof): Promise<User> {
    try {
      const response = await passkeyAPI.login(proof)
      setAuthFromResponse(response)
      return user.value!
    } catch (error) {
      clearAuth({ preservePendingAuthSession: pendingAuthSession.value !== null })
      throw error
    }
  }

  /**
   * Set auth state from an AuthResponse
   * Internal helper function
   */
  function setAuthFromResponse(response: AuthResponse | RefreshTokenResponse): void {
    // Store token and user
    token.value = response.access_token

    // Store refresh token if present
    if (response.refresh_token) {
      setRefreshToken(response.refresh_token)
    }

    // Extract run_mode if present
    if ('user' in response && response.user.run_mode) {
      runMode.value = response.user.run_mode
    }
    if ('user' in response) {
      const { run_mode: _run_mode, ...userData } = response.user
      user.value = userData
      roleVerified.value = true
      safeLocalStorage.setItem(AUTH_USER_KEY, JSON.stringify(userData))
    }

    // Persist to localStorage
    setAuthToken(response.access_token)
    clearPendingAuthSession()

    // Start auto-refresh interval for user data
    startAutoRefresh()

    // Start proactive token refresh if we have refresh token and expiry info
    // scheduleTokenRefresh will also store the expiry timestamp
    if (response.refresh_token && response.expires_in) {
      scheduleTokenRefresh(response.expires_in)
    }
  }

  /**
   * User registration
   * @param userData - Registration data (username, email, password)
   * @returns Promise resolving to the newly registered and authenticated user
   * @throws Error if registration fails
   */
  async function register(userData: RegisterRequest | EncryptedRegisterRequest): Promise<User> {
    try {
      const response = await requestRegister(userData)

      // Use the common helper to set auth state
      setAuthFromResponse(response)

      return user.value!
    } catch (error) {
      // Clear any partial state on error
      clearAuth({ preservePendingAuthSession: pendingAuthSession.value !== null })
      throw error
    }
  }

  /**
   * 直接设置 token（用于 OAuth/SSO 回调），并加载当前用户信息。
   * OAuth 回调可能已将 token 上下文放入内存；长期 refresh 凭证由 HttpOnly cookie 承载。
   * @param newToken - 后端签发的 JWT access token
   */
  async function setToken(newToken: string): Promise<User> {
    // Clear any previous state first (avoid mixing sessions)
    // Keep the pending OAuth summary until the authenticated user refresh succeeds.
    stopAutoRefresh()
    stopTokenRefresh()
    token.value = null
    user.value = null
    roleVerified.value = false

    setAuthToken(newToken)
    const session = getSessionVersion()
    token.value = newToken
    const savedExpiresAt = getTokenExpiresAt()
    tokenExpiresAt.value = savedExpiresAt

    try {
      const userData = await refreshUser()
      if (session !== getSessionVersion()) throw sessionChangedError()
      startAutoRefresh()

      // Start proactive token refresh if we have refresh token and expiry info
      // Note: use !== null to handle case when tokenExpiresAt.value is 0 (expired)
      if (tokenExpiresAt.value !== null) {
        scheduleTokenRefreshAt(tokenExpiresAt.value)
      }

      clearPendingAuthSession()
      return userData
    } catch (error) {
      if (session === getSessionVersion() && (error as { code?: string } | null)?.code !== 'AUTH_SESSION_CHANGED') {
        clearAuth({ preservePendingAuthSession: pendingAuthSession.value !== null })
      }
      throw error
    }
  }

  function setPendingAuthSession(session: PendingAuthSessionSummary | null): void {
    pendingAuthSession.value = session

    if (session) {
      persistPendingAuthSession(session)
      return
    }

    clearPendingAuthSessionStorage()
  }

  function clearPendingAuthSession(): void {
    setPendingAuthSession(null)
  }

  /**
   * User logout
   * Clears all authentication state and persisted data
   */
  async function logout(): Promise<void> {
    try {
      // Call API logout (revokes refresh token on server)
      await requestLogout()
    } catch (err) {
      // 服务端吊销失败（网络/5xx/超时）不应阻止本地登出，否则用户点了退出仍处于登录态。
      console.warn('Logout API call failed, clearing local session anyway', err)
    } finally {
      // Always clear local state (tokens, user data, refresh timers)
      clearAuth()
      clearAllAffiliateReferralCodes()
    }
  }

  /**
   * Refresh current user data
   * Fetches latest user info from the server
   * @returns Promise resolving to the updated user
   * @throws Error if not authenticated or request fails
   */
  async function refreshUser(): Promise<User> {
    if (!token.value) {
      throw new Error('Not authenticated')
    }

    const session = getSessionVersion()
    const request = ++profileRequest
    const cached = safeLocalStorage.getItem(AUTH_USER_KEY)
    const replaced = () => {
      if (session !== getSessionVersion()) return true
      const current = safeLocalStorage.getItem(AUTH_USER_KEY)
      if (cached === current) return false
      // A different tab may have logged out or switched users. Cached data
      // only invalidates stale reads and never grants permissions.
      try {
        return !current || JSON.parse(current)?.id !== user.value?.id
      } catch {
        return true
      }
    }
    try {
      const response = await getCurrentUser(() => request === profileRequest && !replaced())
      if (replaced() || (roleVerified.value && user.value && response.data.id !== user.value.id)) {
        throw sessionChangedError()
      }
      if (request < appliedProfileRequest && user.value) return user.value
      appliedProfileRequest = request
      if (response.data.run_mode) {
        runMode.value = response.data.run_mode
      }
      const { run_mode: _run_mode, ...userData } = response.data
      user.value = userData
      roleVerified.value = true

      // Update localStorage
      safeLocalStorage.setItem(AUTH_USER_KEY, JSON.stringify(userData))

      return userData
    } catch (error) {
      const failure = error as { status?: number; code?: string; expiredSession?: number } | null
      const expired = failure?.code === 'TOKEN_REFRESH_FAILED' &&
        failure.expiredSession === session && !getAccessToken() && !safeLocalStorage.getItem(AUTH_USER_KEY)
      if (failure?.status === 401 && failure.code !== 'AUTH_SESSION_CHANGED' &&
          request === profileRequest && (expired || !replaced())) {
        clearAuth({ preservePendingAuthSession: pendingAuthSession.value !== null })
      }
      throw error
    }
  }

  /**
   * Clear all authentication state
   * Internal helper function
   */
  function clearAuth(options?: { preservePendingAuthSession?: boolean }): void {
    // Stop auto-refresh
    stopAutoRefresh()
    // Stop token refresh
    stopTokenRefresh()

    token.value = null
    tokenExpiresAt.value = null
    user.value = null
    roleVerified.value = false
    clearAuthToken()
    safeLocalStorage.removeItem(AUTH_USER_KEY)

    if (options?.preservePendingAuthSession) {
      pendingAuthSession.value = getPersistedPendingAuthSession()
      return
    }

    pendingAuthSession.value = null
    clearPendingAuthSessionStorage()
  }

  // ==================== Return Store API ====================

  return {
    // State
    user,
    token,
    runMode: readonly(runMode),
    pendingAuthSession: readonly(pendingAuthSession),

    // Computed
    isAuthenticated,
    isAdmin,
    canAccessAdmin,
    hasPermission,
    isRoleVerified,
    isSimpleMode,
    hasPendingAuthSession,

    // Actions
    login,
    loginWithPasskey,
    login2FA,
    register,
    setToken,
    logout,
    checkAuth,
    refreshUser,
    setPendingAuthSession,
    clearPendingAuthSession
  }
})
