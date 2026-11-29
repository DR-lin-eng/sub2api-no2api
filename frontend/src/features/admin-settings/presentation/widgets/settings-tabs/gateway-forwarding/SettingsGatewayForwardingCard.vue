<template>
    <!-- Gateway Forwarding Behavior -->
    <div class="card" data-settings-section="gateway-forwarding">
      <div
        class="border-b border-gray-100 px-6 py-4 dark:border-dark-700"
      >
        <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
          {{ t("admin.settings.gatewayForwarding.title") }}
        </h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ t("admin.settings.gatewayForwarding.description") }}
        </p>
      </div>
      <div class="space-y-5 p-6">
        <SettingsOpenAIRequestTimezoneFields />
        <SettingsOpenAILocationFields />
        <SettingsOpenAIImagesModeFields />
        <div class="border-b border-gray-100 pb-5 dark:border-dark-700">
          <div class="flex items-center justify-between gap-4">
            <div>
              <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                {{ t("admin.settings.gatewayForwarding.openAIOAuthForceRelay") }}
              </label>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ t("admin.settings.gatewayForwarding.openAIOAuthForceRelayHint") }}
              </p>
            </div>
            <Toggle
              v-model="form.openai_oauth_force_relay_enabled"
              data-testid="openai-oauth-force-relay-toggle"
            />
          </div>
          <div class="mt-4">
            <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.gatewayForwarding.openAIOAuthForceRelayBaseURL") }}
            </label>
            <input
              v-model="form.openai_oauth_force_relay_base_url"
              class="input w-full"
              type="url"
              autocomplete="off"
              :placeholder="t('admin.settings.gatewayForwarding.openAIOAuthForceRelayBaseURLPlaceholder')"
              data-testid="openai-oauth-force-relay-url"
            />
          </div>
        </div>
        <div class="flex items-center justify-between gap-4 border-b border-gray-100 pb-5 dark:border-dark-700">
          <div>
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.gatewayForwarding.openAIOAuthAttestation") }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.gatewayForwarding.openAIOAuthAttestationHint") }}
            </p>
          </div>
          <Toggle
            v-model="form.openai_oauth_attestation_enabled"
            data-testid="openai-oauth-attestation-toggle"
          />
        </div>
        <div class="flex items-center justify-between gap-4 border-b border-gray-100 pb-5 dark:border-dark-700">
          <div>
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.gatewayForwarding.openAILenovoAttribution") }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.gatewayForwarding.openAILenovoAttributionHint") }}
            </p>
          </div>
          <Toggle
            v-model="form.openai_lenovo_attribution_enabled"
            data-testid="openai-lenovo-attribution-toggle"
          />
        </div>
        <div class="flex items-center justify-between gap-4">
          <div>
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.gatewayForwarding.openAIWSModeRouterV2") }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.gatewayForwarding.openAIWSModeRouterV2Hint") }}
            </p>
          </div>
          <Toggle
            v-model="form.openai_ws_mode_router_v2_enabled"
            data-testid="openai-ws-mode-router-v2-toggle"
          />
        </div>

        <div class="flex items-center justify-between border-t border-gray-100 pt-5 dark:border-dark-700">
          <div>
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.gatewayForwarding.openAIVisibleOutputTTFT") }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.gatewayForwarding.openAIVisibleOutputTTFTHint") }}
            </p>
          </div>
          <Toggle
            v-model="form.openai_visible_output_ttft_enabled"
            data-testid="openai-visible-output-ttft-toggle"
          />
        </div>

        <!-- Fingerprint Unification -->
        <div class="flex items-center justify-between">
          <div>
            <label
              class="text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{
                t(
                  "admin.settings.gatewayForwarding.fingerprintUnification",
                )
              }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                t(
                  "admin.settings.gatewayForwarding.fingerprintUnificationHint",
                )
              }}
            </p>
          </div>
          <Toggle v-model="form.enable_fingerprint_unification" />
        </div>

        <!-- Metadata Passthrough -->
        <div class="flex items-center justify-between">
          <div>
            <label
              class="text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{
                t("admin.settings.gatewayForwarding.metadataPassthrough")
              }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                t(
                  "admin.settings.gatewayForwarding.metadataPassthroughHint",
                )
              }}
            </p>
          </div>
          <Toggle v-model="form.enable_metadata_passthrough" />
        </div>

        <!-- CCH Signing -->
        <div class="flex items-center justify-between">
          <div>
            <label
              class="text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{ t("admin.settings.gatewayForwarding.cchSigning") }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.gatewayForwarding.cchSigningHint") }}
            </p>
          </div>
          <Toggle v-model="form.enable_cch_signing" />
        </div>

        <SettingsClaudeOAuthPromptSection />

        <!-- Anthropic Cache TTL 1h Injection -->
        <div class="flex items-center justify-between">
          <div>
            <label
              class="text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{
                t(
                  "admin.settings.gatewayForwarding.anthropicCacheTTL1hInjection",
                )
              }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                t(
                  "admin.settings.gatewayForwarding.anthropicCacheTTL1hInjectionHint",
                )
              }}
            </p>
          </div>
          <Toggle
            v-model="form.enable_anthropic_cache_ttl_1h_injection"
          />
        </div>

        <!-- messages cache_control 改写 -->
        <div class="flex items-center justify-between">
          <div>
            <label
              class="text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{
                t(
                  "admin.settings.gatewayForwarding.rewriteMessageCacheControl",
                )
              }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                t(
                  "admin.settings.gatewayForwarding.rewriteMessageCacheControlHint",
                )
              }}
            </p>
          </div>
          <Toggle v-model="form.rewrite_message_cache_control" />
        </div>

        <!-- 客户端 dateline 归一化（仅 Anthropic OAuth/SetupToken） -->
        <div class="flex items-center justify-between">
          <div>
            <label
              class="text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{
                t(
                  "admin.settings.gatewayForwarding.clientDatelineNormalization",
                )
              }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                t(
                  "admin.settings.gatewayForwarding.clientDatelineNormalizationHint",
                )
              }}
            </p>
          </div>
          <Toggle
            v-model="form.enable_client_dateline_normalization"
          />
        </div>

        <!-- Antigravity UA 版本 -->
        <div>
          <label
            class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300"
          >
            {{
              t(
                "admin.settings.gatewayForwarding.antigravityUserAgentVersion",
              )
            }}
          </label>
          <input
            v-model="form.antigravity_user_agent_version"
            type="text"
            class="input max-w-xs font-mono text-sm"
            :placeholder="
              t(
                'admin.settings.gatewayForwarding.antigravityUserAgentVersionPlaceholder',
              )
            "
          />
          <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
            {{
              t(
                "admin.settings.gatewayForwarding.antigravityUserAgentVersionHint",
              )
            }}
          </p>
        </div>

        <!-- OpenAI Codex identity -->
        <div>
          <label
            class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300"
          >
            {{
              t(
                "admin.settings.gatewayForwarding.openaiCodexUserAgent",
              )
            }}
          </label>
          <input
            v-model="form.openai_codex_user_agent"
            type="text"
            class="input w-full font-mono text-sm"
            :placeholder="
              t(
                'admin.settings.gatewayForwarding.openaiCodexUserAgentPlaceholder',
              )
            "
          />
          <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
            {{
              t(
                "admin.settings.gatewayForwarding.openaiCodexUserAgentHint",
              )
            }}
          </p>
        </div>

        <div class="grid gap-4 md:grid-cols-2">
          <div>
            <label
              class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{
                t(
                  "admin.settings.gatewayForwarding.openaiCodexClientVersion",
                )
              }}
            </label>
            <input
              v-model="form.openai_codex_client_version"
              data-testid="openai-codex-client-version"
              type="text"
              class="input max-w-xs font-mono text-sm"
              :placeholder="
                t(
                  'admin.settings.gatewayForwarding.openaiCodexClientVersionPlaceholder',
                )
              "
            />
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                t(
                  "admin.settings.gatewayForwarding.openaiCodexClientVersionHint",
                )
              }}
            </p>
          </div>

          <div>
            <label
              class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{
                t(
                  "admin.settings.gatewayForwarding.openaiCodexSyncedVersion",
                )
              }}
            </label>
            <div
              data-testid="openai-codex-synced-version"
              class="input flex max-w-xs items-center font-mono text-sm text-gray-600 dark:text-gray-300"
            >
              {{
                form.openai_codex_client_version_synced ||
                t(
                  "admin.settings.gatewayForwarding.openaiCodexSyncedVersionEmpty",
                )
              }}
            </div>
            <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                t(
                  "admin.settings.gatewayForwarding.openaiCodexSyncedVersionHint",
                )
              }}
            </p>
          </div>
        </div>

        <div class="flex items-center justify-between gap-4">
          <div>
            <label
              class="text-sm font-medium text-gray-700 dark:text-gray-300"
            >
              {{
                t(
                  "admin.settings.gatewayForwarding.openaiCodexVersionAutoSync",
                )
              }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{
                t(
                  "admin.settings.gatewayForwarding.openaiCodexVersionAutoSyncHint",
                )
              }}
            </p>
          </div>
          <Toggle
            v-model="form.openai_codex_version_auto_sync_enabled"
            data-testid="openai-codex-version-auto-sync"
          />
        </div>

      </div>
    </div>
</template>

<script setup lang="ts">
import Toggle from '@/common/widgets/forms/Toggle.vue'
import SettingsOpenAIRequestTimezoneFields from '../SettingsOpenAIRequestTimezoneFields.vue'
import SettingsOpenAILocationFields from '../SettingsOpenAILocationFields.vue'
import SettingsOpenAIImagesModeFields from '../SettingsOpenAIImagesModeFields.vue'
import SettingsClaudeOAuthPromptSection from './SettingsClaudeOAuthPromptSection.vue'
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const { form, t } = useSettingsPageContext()
</script>
