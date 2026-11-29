<template>
  <!-- Authentication bot protection settings -->
  <div class="card" data-settings-section="security-human-verification">
    <div
      class="border-b border-gray-100 px-6 py-4 dark:border-dark-700"
    >
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
        {{ t("admin.settings.turnstile.title") }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t("admin.settings.turnstile.description") }}
      </p>
    </div>
    <div class="space-y-5 p-6">
      <div
        v-for="provider in humanVerificationProviders"
        :key="provider.key"
        class="flex items-center justify-between gap-4 border-b border-gray-100 pb-4 last:border-0 last:pb-0 dark:border-dark-700"
      >
        <div>
          <label class="font-medium text-gray-900 dark:text-white">
            {{ t(provider.label) }}
          </label>
          <p class="text-sm text-gray-500 dark:text-gray-400">
            {{ t(provider.hint) }}
          </p>
        </div>
        <Toggle
          :model-value="form[provider.key]"
          @update:model-value="setHumanVerificationProvider(provider.key, $event)"
        />
      </div>

      <!-- Turnstile Keys - Only show when enabled -->
      <div
        v-if="form.turnstile_enabled"
        class="border-t border-gray-100 pt-4 dark:border-dark-700"
      >
        <div class="grid grid-cols-1 gap-6">
          <div>
            <label
              class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{ t("admin.settings.turnstile.siteKey") }}
            </label>
            <input
              v-model="form.turnstile_site_key"
              type="text"
              class="input font-mono text-sm"
              placeholder="0x4AAAAAAA..."
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.turnstile.siteKeyHint") }}
              <a
                href="https://dash.cloudflare.com/"
                target="_blank"
                class="text-primary-600 hover:text-primary-500"
                >{{
                  t("admin.settings.turnstile.cloudflareDashboard")
                }}</a
              >
            </p>
          </div>
          <div>
            <label
              class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{ t("admin.settings.turnstile.secretKey") }}
            </label>
            <input
              v-model="form.turnstile_secret_key"
              type="password"
              class="input font-mono text-sm"
              placeholder="0x4AAAAAAA..."
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                form.turnstile_secret_key_configured
                  ? t(
                      "admin.settings.turnstile.secretKeyConfiguredHint",
                    )
                  : t("admin.settings.turnstile.secretKeyHint")
              }}
            </p>
          </div>
        </div>
      </div>

      <div
        v-if="form.recaptcha_enabled"
        class="border-t border-gray-100 pt-4 dark:border-dark-700"
      >
        <div class="grid grid-cols-1 gap-6">
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.turnstile.siteKey") }}
            </label>
            <input
              v-model="form.recaptcha_site_key"
              type="text"
              class="input font-mono text-sm"
              placeholder="6Lc..."
            />
          </div>
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.turnstile.secretKey") }}
            </label>
            <input
              v-model="form.recaptcha_secret_key"
              type="password"
              class="input font-mono text-sm"
              placeholder="6Lc..."
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                form.recaptcha_secret_key_configured
                  ? t("admin.settings.turnstile.secretKeyConfiguredHint")
                  : t("admin.settings.turnstile.secretKeyHint")
              }}
            </p>
          </div>
        </div>
      </div>

      <div
        v-if="form.cap_enabled"
        class="border-t border-gray-100 pt-4 dark:border-dark-700"
      >
        <div class="grid grid-cols-1 gap-6">
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.turnstile.capEndpoint") }}
            </label>
            <input
              v-model="form.cap_api_endpoint"
              type="url"
              class="input font-mono text-sm"
              placeholder="https://cap.example.com/site-key"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.turnstile.capEndpointHint") }}
            </p>
          </div>
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.turnstile.secretKey") }}
            </label>
            <input
              v-model="form.cap_secret_key"
              type="password"
              class="input font-mono text-sm"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                form.cap_secret_key_configured
                  ? t("admin.settings.turnstile.secretKeyConfiguredHint")
                  : t("admin.settings.turnstile.secretKeyHint")
              }}
            </p>
          </div>
        </div>
      </div>

      <div
        v-if="form.tencent_captcha_enabled"
        class="border-t border-gray-100 pt-4 dark:border-dark-700"
        data-testid="tencent-captcha-settings"
      >
        <div class="grid grid-cols-1 gap-6">
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.turnstile.tencentRegion") }}
            </label>
            <Select
              :model-value="form.tencent_captcha_region"
              :options="tencentCaptchaRegionOptions"
              :searchable="false"
              data-testid="tencent-captcha-region"
              @update:model-value="form.tencent_captcha_region = $event as string"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.turnstile.tencentRegionHint") }}
            </p>
          </div>
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.turnstile.tencentAppId") }}
            </label>
            <input
              v-model="form.tencent_captcha_app_id"
              type="text"
              inputmode="numeric"
              class="input font-mono text-sm"
              placeholder="123456789"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.turnstile.tencentAppIdHint") }}
            </p>
          </div>
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.turnstile.tencentAppSecretKey") }}
            </label>
            <input
              v-model="form.tencent_captcha_app_secret_key"
              type="password"
              class="input font-mono text-sm"
              autocomplete="new-password"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                form.tencent_captcha_app_secret_key_configured
                  ? t("admin.settings.turnstile.secretKeyConfiguredHint")
                  : t("admin.settings.turnstile.tencentAppSecretKeyHint")
              }}
            </p>
          </div>
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.turnstile.tencentCloudSecretId") }}
            </label>
            <input
              v-model="form.tencent_captcha_cloud_secret_id"
              type="password"
              class="input font-mono text-sm"
              autocomplete="new-password"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                form.tencent_captcha_cloud_secret_id_configured
                  ? t("admin.settings.turnstile.secretKeyConfiguredHint")
                  : t("admin.settings.turnstile.tencentCloudSecretIdHint")
              }}
            </p>
          </div>
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.turnstile.tencentCloudSecretKey") }}
            </label>
            <input
              v-model="form.tencent_captcha_cloud_secret_key"
              type="password"
              class="input font-mono text-sm"
              autocomplete="new-password"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                form.tencent_captcha_cloud_secret_key_configured
                  ? t("admin.settings.turnstile.secretKeyConfiguredHint")
                  : t("admin.settings.turnstile.tencentCloudSecretKeyHint")
              }}
            </p>
          </div>
        </div>
      </div>

      <div
        v-if="form.aliyun_captcha_enabled"
        class="border-t border-gray-100 pt-4 dark:border-dark-700"
        data-testid="aliyun-captcha-settings"
      >
        <div class="grid grid-cols-1 gap-6 sm:grid-cols-2">
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.aliyunCaptcha.region") }}
            </label>
            <Select
              :model-value="form.aliyun_captcha_region"
              :options="aliyunCaptchaRegionOptions"
              :searchable="false"
              data-testid="aliyun-captcha-region"
              @update:model-value="form.aliyun_captcha_region = $event as string"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.aliyunCaptcha.regionHint") }}
            </p>
          </div>
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.aliyunCaptcha.prefix") }}
            </label>
            <input
              v-model="form.aliyun_captcha_prefix"
              type="text"
              class="input font-mono text-sm"
              placeholder="14xxxxx"
              data-testid="aliyun-captcha-prefix"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.aliyunCaptcha.prefixHint") }}
            </p>
          </div>
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.aliyunCaptcha.sceneId") }}
            </label>
            <input
              v-model="form.aliyun_captcha_scene_id"
              type="text"
              class="input font-mono text-sm"
              placeholder="1cxxxxxx"
              data-testid="aliyun-captcha-scene-id"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.aliyunCaptcha.sceneIdHint") }}
            </p>
          </div>
          <div>
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.aliyunCaptcha.accessKeyId") }}
            </label>
            <input
              v-model="form.aliyun_captcha_access_key_id"
              type="text"
              class="input font-mono text-sm"
              placeholder="LTAI..."
              autocomplete="off"
              data-testid="aliyun-captcha-access-key-id"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.aliyunCaptcha.accessKeyIdHint") }}
            </p>
          </div>
          <div class="sm:col-span-2">
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.aliyunCaptcha.accessKeySecret") }}
            </label>
            <input
              v-model="form.aliyun_captcha_access_key_secret"
              type="password"
              class="input font-mono text-sm"
              autocomplete="new-password"
              data-testid="aliyun-captcha-access-key-secret"
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                form.aliyun_captcha_access_key_secret_configured
                  ? t("admin.settings.aliyunCaptcha.accessKeySecretConfiguredHint")
                  : t("admin.settings.aliyunCaptcha.accessKeySecretHint")
              }}
            </p>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import Select from '@/common/widgets/forms/Select.vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const {
  aliyunCaptchaRegionOptions,
  form,
  humanVerificationProviders,
  setHumanVerificationProvider,
  t,
  tencentCaptchaRegionOptions,
} = useSettingsPageContext()
</script>
