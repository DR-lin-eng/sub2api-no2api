<template>
  <div v-if="form.platform === 'ollama_cloud'" class="grid gap-3 sm:grid-cols-2">
    <div><label class="input-label">{{ t('admin.accounts.ollamaCloud.mode') }}</label>
      <select v-model="ollamaCloudAccountMode" class="input">
        <option value="ollama_legacy">{{ t('admin.accounts.ollamaCloud.legacy') }}</option>
        <option value="ollama_credits">{{ t('admin.accounts.ollamaCloud.credits') }}</option>
      </select></div>
    <div><label class="input-label">{{ t('admin.accounts.ollamaCloud.protocol') }}</label>
      <select v-model="cnAPIProtocol" class="input">
        <option value="adaptive">{{ t('admin.accounts.ollamaCloud.adaptive') }}</option>
        <option value="chat_completions">Chat Completions</option>
        <option value="responses">Responses</option>
        <option value="anthropic">Anthropic Messages</option>
      </select></div>
  </div>

  <!-- Add Method (only for Anthropic OAuth-based type) -->
  <div v-if="form.platform === 'anthropic' && isOAuthFlow">
    <label class="input-label">{{ t('admin.accounts.addMethod') }}</label>
    <div class="mt-2 flex gap-4">
      <label class="flex cursor-pointer items-center">
        <input
          v-model="addMethod"
          type="radio"
          value="oauth"
          class="mr-2 text-primary-600 focus:ring-primary-500"
        />
        <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('admin.accounts.types.oauth') }}</span>
      </label>
      <label class="flex cursor-pointer items-center">
        <input
          v-model="addMethod"
          type="radio"
          value="setup-token"
          class="mr-2 text-primary-600 focus:ring-primary-500"
        />
        <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('admin.accounts.setupTokenLongLived') }}</span>
      </label>
    </div>
  </div>

  <!-- API Key input (only for apikey type, excluding Antigravity which has its own fields) -->
  <div v-if="form.type === 'apikey' && form.platform !== 'antigravity'" class="space-y-4">
    <MultimodalProviderFields
      v-if="form.platform === 'multimodal'"
      v-model:protocol="mediaProtocol"
      v-model:base="apiKeyBaseUrl"
      v-model:api-key="apiKeyValue"
      v-model:models="allowedModels"
      :has-mappings="modelMappings.length > 0"
      @update:protocol="value => { if (value === 'third_party_video') modelRestrictionExpanded = true }"
    />
    <div v-if="isCNAccountPlatform(form.platform)" class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="input-label" for="cn-account-mode">{{ t('admin.accounts.cnProvider.accountMode') }}</label>
        <select id="cn-account-mode" :value="cnAccountMode" class="input" data-testid="cn-account-mode" @change="selectCNAccountMode">
          <option value="payg">{{ t('admin.accounts.cnProvider.payg') }}</option>
          <option value="coding" :disabled="form.platform === 'deepseek'">{{ t('admin.accounts.cnProvider.coding') }}</option>
        </select>
      </div>
      <div>
        <label class="input-label" for="cn-api-protocol">{{ t('admin.accounts.cnProvider.apiProtocol') }}</label>
        <select id="cn-api-protocol" :value="cnAPIProtocol" class="input" data-testid="cn-api-protocol" @change="selectCNAPIProtocol">
          <option value="chat_completions">{{ t('admin.accounts.cnProvider.chatCompletions') }}</option>
          <option value="adaptive">{{ t('admin.accounts.cnProvider.adaptive') }}</option>
          <option value="anthropic">{{ t('admin.accounts.cnProvider.anthropic') }}</option>
          <option v-if="form.platform !== 'zhipu'" value="responses">{{ t('admin.accounts.cnProvider.responses') }}</option>
        </select>
      </div>
      <p class="input-hint sm:col-span-2">{{ t('admin.accounts.cnProvider.protocolHint') }}</p>
    </div>

    <div v-if="form.platform === 'opencode_go'">
      <label class="input-label" for="opencode-account-mode">{{ t('admin.accounts.opencode.plan') }}</label>
      <select id="opencode-account-mode" :value="openCodeAccountMode" class="input" data-testid="opencode-account-mode" @change="selectOpenCodeAccountMode">
        <option value="go">{{ t('admin.accounts.opencode.planGo') }}</option>
        <option value="zen">{{ t('admin.accounts.opencode.planZen') }}</option>
      </select>
    </div>

    <div v-if="form.platform === 'zhipu' && cnAccountMode === 'coding'" class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="input-label">{{ t('admin.accounts.cnProvider.zhipuOrganization') }}</label>
        <input v-model="zhipuOrganization" type="text" class="input" data-testid="zhipu-organization" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.cnProvider.zhipuProject') }}</label>
        <input v-model="zhipuProject" type="text" class="input" data-testid="zhipu-project" />
      </div>
      <p class="input-hint sm:col-span-2">{{ t('admin.accounts.cnProvider.zhipuTeamHint') }}</p>
    </div>

    <div v-if="!((isCNAccountPlatform(form.platform) && cnAPIProtocol === 'adaptive') || form.platform === 'opencode_go')">
      <label for="create-account-base-url" class="input-label">{{ t('admin.accounts.baseUrl') }}</label>
      <input
        id="create-account-base-url"
        v-model="apiKeyBaseUrl"
        type="text"
        class="input"
        :placeholder="isCNAccountPlatform(form.platform) ? defaultCNBaseURL(form.platform, cnAccountMode, cnAPIProtocol) : defaultAPIKeyBaseURL(form.platform)"
      />
      <p v-if="mediaProtocol === 'ark'" class="input-hint">{{ t('admin.accounts.multimodal.arkBaseUrlHint') }}</p>
      <p v-else-if="baseUrlHint" class="input-hint">{{ baseUrlHint }}</p>
      <GrokBaseUrlPresets
        v-if="form.platform === 'grok'"
        class="mt-2"
        @select="apiKeyBaseUrl = $event"
      />
    </div>

    <div v-else class="space-y-3" data-testid="cn-adaptive-base-urls">
      <label class="input-label">{{ t('admin.accounts.cnProvider.protocolEndpoints') }}</label>
      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.accounts.cnProvider.chatCompletions') }}</label>
        <input v-model="cnAdaptiveBaseURLs.chat_completions" type="text" class="input" data-testid="cn-adaptive-base-url-chat-completions" />
      </div>
      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.accounts.cnProvider.anthropic') }}</label>
        <input v-model="cnAdaptiveBaseURLs.anthropic" type="text" class="input" data-testid="cn-adaptive-base-url-anthropic" />
      </div>
      <div v-if="cnSupportsNativeResponses(form.platform)">
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.accounts.cnProvider.responses') }}</label>
        <input v-model="cnAdaptiveBaseURLs.responses" type="text" class="input" data-testid="cn-adaptive-base-url-responses" />
      </div>
    </div>

    <OpenCodeProtocolRulesEditor
      v-if="form.platform === 'opencode_go'"
      v-model:rows="openCodeProtocolRules"
      :plan="openCodeAccountMode"
    />

    <ModelRoutedProviderSetup v-if="isModelRoutedProviderPlatform(form.platform)" :platform="form.platform" />

    <div>
      <label for="create-account-api-key" class="input-label">{{ t('admin.accounts.apiKeyRequired') }}</label>
      <div class="relative">
        <input
          id="create-account-api-key"
          autocomplete="new-password"
          v-model="apiKeyValue"
          :type="showApiKey ? 'text' : 'password'"
          required
          class="input pr-10 font-mono"
          :placeholder="defaultAPIKeyPlaceholder(form.platform)"
        />
        <button
          type="button"
          class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
          :aria-label="showApiKey ? t('admin.accounts.providerSetup.hideSecret') : t('admin.accounts.providerSetup.showSecret')"
          @click="showApiKey = !showApiKey"
        >
          <Icon :name="showApiKey ? 'eyeOff' : 'eye'" size="sm" />
        </button>
      </div>
      <p v-if="mediaProtocol === 'ark'" class="input-hint">{{ t('admin.accounts.multimodal.arkKeyHint') }}</p>
      <p v-else-if="apiKeyHint" class="input-hint">{{ apiKeyHint }}</p>
    </div>

    <!-- Gemini API Key tier selection -->
    <div v-if="form.platform === 'gemini'">
      <label class="input-label">{{ t('admin.accounts.gemini.tier.label') }}</label>
      <select v-model="geminiTierAIStudio" class="input">
        <option value="aistudio_free">{{ t('admin.accounts.gemini.tier.aiStudio.free') }}</option>
        <option value="aistudio_paid">{{ t('admin.accounts.gemini.tier.aiStudio.paid') }}</option>
      </select>
      <p class="input-hint">{{ t('admin.accounts.gemini.tier.aiStudioHint') }}</p>
    </div>

    <!-- Gemini third-party explicit context cache -->
    <div v-if="form.platform === 'gemini'" class="rounded-lg border border-gray-200 p-3.5 dark:border-dark-600">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.geminiExplicitCacheUpstream.title') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.geminiExplicitCacheUpstream.hint') }}
          </p>
        </div>
        <Toggle
          v-model="geminiExplicitCacheUpstream"
          data-testid="gemini-explicit-cache-upstream-toggle"
          :aria-label="t('admin.accounts.geminiExplicitCacheUpstream.title')"
        />
      </div>
      <div v-if="geminiExplicitCacheUpstream" class="mt-3 border-t border-gray-100 pt-3 dark:border-dark-700">
        <label for="create-gemini-explicit-cache-max-ttl" class="input-label">
          {{ t('admin.accounts.geminiExplicitCacheUpstream.maxTtlLabel') }}
        </label>
        <input
          id="create-gemini-explicit-cache-max-ttl"
          v-model="geminiExplicitCacheUpstreamMaxTTL"
          type="number"
          min="1"
          step="1"
          data-testid="gemini-explicit-cache-max-ttl-input"
          class="input"
          :class="!geminiExplicitCacheMaxTTLValid && 'border-red-500 focus:border-red-500 focus:ring-red-500 dark:border-red-500'"
          :placeholder="t('admin.accounts.geminiExplicitCacheUpstream.maxTtlPlaceholder')"
        />
        <p
          v-if="!geminiExplicitCacheMaxTTLValid"
          role="alert"
          class="mt-1 text-xs text-red-600 dark:text-red-400"
        >
          {{ t('admin.accounts.geminiExplicitCacheUpstream.maxTtlInvalid') }}
        </p>
        <p v-else class="input-hint">
          {{ t('admin.accounts.geminiExplicitCacheUpstream.maxTtlHint') }}
        </p>
      </div>
    </div>
  </div>

  <!-- Bedrock credentials (only for Anthropic Bedrock type) -->
  <div v-if="form.platform === 'anthropic' && accountCategory === 'bedrock'" class="space-y-4">
    <div>
      <label class="input-label">{{ t('admin.accounts.bedrockAuthMode') }}</label>
      <div class="mt-2 flex gap-4">
        <label class="flex cursor-pointer items-center">
          <input v-model="bedrockAuthMode" type="radio" value="sigv4" class="mr-2 text-primary-600 focus:ring-primary-500" />
          <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('admin.accounts.bedrockAuthModeSigv4') }}</span>
        </label>
        <label class="flex cursor-pointer items-center">
          <input v-model="bedrockAuthMode" type="radio" value="apikey" class="mr-2 text-primary-600 focus:ring-primary-500" />
          <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('admin.accounts.bedrockAuthModeApikey') }}</span>
        </label>
      </div>
    </div>

    <template v-if="bedrockAuthMode === 'sigv4'">
      <div>
        <label class="input-label">{{ t('admin.accounts.bedrockAccessKeyId') }}</label>
        <input v-model="bedrockAccessKeyId" type="text" required class="input font-mono" placeholder="AKIA..." />
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.bedrockSecretAccessKey') }}</label>
        <div class="relative">
          <input
            v-model="bedrockSecretAccessKey"
            :type="showBedrockSecret ? 'text' : 'password'"
            required
            class="input pr-10 font-mono"
          />
          <button
            type="button"
            class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
            :aria-label="showBedrockSecret ? t('admin.accounts.providerSetup.hideSecret') : t('admin.accounts.providerSetup.showSecret')"
            @click="showBedrockSecret = !showBedrockSecret"
          >
            <Icon :name="showBedrockSecret ? 'eyeOff' : 'eye'" size="sm" />
          </button>
        </div>
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.bedrockSessionToken') }}</label>
        <input v-model="bedrockSessionToken" type="password" class="input font-mono" />
        <p class="input-hint">{{ t('admin.accounts.bedrockSessionTokenHint') }}</p>
      </div>
    </template>

    <div v-if="bedrockAuthMode === 'apikey'">
      <label class="input-label">{{ t('admin.accounts.bedrockApiKeyInput') }}</label>
      <div class="relative">
        <input
          v-model="bedrockApiKeyValue"
          :type="showBedrockApiKey ? 'text' : 'password'"
          required
          class="input pr-10 font-mono"
        />
        <button
          type="button"
          class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
          :aria-label="showBedrockApiKey ? t('admin.accounts.providerSetup.hideSecret') : t('admin.accounts.providerSetup.showSecret')"
          @click="showBedrockApiKey = !showBedrockApiKey"
        >
          <Icon :name="showBedrockApiKey ? 'eyeOff' : 'eye'" size="sm" />
        </button>
      </div>
    </div>

    <div>
      <label class="input-label">{{ t('admin.accounts.bedrockRegion') }}</label>
      <select v-model="bedrockRegion" class="input">
        <optgroup label="US">
          <option value="us-east-1">us-east-1 (N. Virginia)</option>
          <option value="us-east-2">us-east-2 (Ohio)</option>
          <option value="us-west-1">us-west-1 (N. California)</option>
          <option value="us-west-2">us-west-2 (Oregon)</option>
          <option value="us-gov-east-1">us-gov-east-1 (GovCloud US-East)</option>
          <option value="us-gov-west-1">us-gov-west-1 (GovCloud US-West)</option>
        </optgroup>
        <optgroup label="Europe">
          <option value="eu-west-1">eu-west-1 (Ireland)</option>
          <option value="eu-west-2">eu-west-2 (London)</option>
          <option value="eu-west-3">eu-west-3 (Paris)</option>
          <option value="eu-central-1">eu-central-1 (Frankfurt)</option>
          <option value="eu-central-2">eu-central-2 (Zurich)</option>
          <option value="eu-south-1">eu-south-1 (Milan)</option>
          <option value="eu-south-2">eu-south-2 (Spain)</option>
          <option value="eu-north-1">eu-north-1 (Stockholm)</option>
        </optgroup>
        <optgroup label="Asia Pacific">
          <option value="ap-northeast-1">ap-northeast-1 (Tokyo)</option>
          <option value="ap-northeast-2">ap-northeast-2 (Seoul)</option>
          <option value="ap-northeast-3">ap-northeast-3 (Osaka)</option>
          <option value="ap-south-1">ap-south-1 (Mumbai)</option>
          <option value="ap-south-2">ap-south-2 (Hyderabad)</option>
          <option value="ap-southeast-1">ap-southeast-1 (Singapore)</option>
          <option value="ap-southeast-2">ap-southeast-2 (Sydney)</option>
        </optgroup>
        <optgroup label="Canada">
          <option value="ca-central-1">ca-central-1 (Canada)</option>
        </optgroup>
        <optgroup label="South America">
          <option value="sa-east-1">sa-east-1 (São Paulo)</option>
        </optgroup>
      </select>
      <p class="input-hint">{{ t('admin.accounts.bedrockRegionHint') }}</p>
    </div>

    <div>
      <label class="flex cursor-pointer items-center gap-2">
        <input
          v-model="bedrockForceGlobal"
          type="checkbox"
          class="rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500"
        />
        <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('admin.accounts.bedrockForceGlobal') }}</span>
      </label>
      <p class="input-hint mt-1">{{ t('admin.accounts.bedrockForceGlobalHint') }}</p>
    </div>
  </div>

  <!-- Grok OAuth Custom Upstream URL -->
  <div
    v-if="form.platform === 'grok' && isOAuthFlow"
    class="rounded-lg border border-gray-200 p-3.5 dark:border-dark-600"
  >
    <div class="flex items-center justify-between gap-3">
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.grokCustomBaseUrl.title') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.grokCustomBaseUrl.hint') }}
        </p>
      </div>
      <Toggle
        v-model="grokOAuthCustomBaseUrlEnabled"
        data-testid="grok-custom-base-url-toggle"
        :aria-label="t('admin.accounts.grokCustomBaseUrl.title')"
      />
    </div>
    <div v-if="grokOAuthCustomBaseUrlEnabled" class="mt-3 space-y-2">
      <input
        v-model="grokOAuthBaseUrl"
        type="text"
        class="input"
        data-testid="grok-custom-base-url-input"
        :placeholder="t('admin.accounts.grokCustomBaseUrl.placeholder')"
      />
      <GrokBaseUrlPresets @select="grokOAuthBaseUrl = $event" />
    </div>
  </div>

  <!-- Collapsible Model Restriction Section (API Key, Bedrock, OpenAI/Grok OAuth) -->
  <div
    v-if="showModelRestriction"
    class="rounded-lg border border-gray-200 dark:border-dark-600"
  >
    <button
      type="button"
      data-testid="create-model-restriction-toggle"
      class="flex w-full items-center justify-between gap-2 px-3.5 py-2.5 text-left transition-colors hover:bg-gray-50 dark:hover:bg-dark-700/50"
      @click="modelRestrictionExpanded = !modelRestrictionExpanded"
    >
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <span class="text-sm font-medium text-gray-800 dark:text-gray-200">{{ t('admin.accounts.modelRestriction') }}</span>
        <span
          class="rounded-full px-2 py-0.5 text-[11px] font-medium"
          :class="modelRestrictionSummaryClass"
        >
          {{ modelRestrictionSummary }}
        </span>
      </div>
      <Icon
        name="chevronDown"
        size="sm"
        :class="['shrink-0 text-gray-400 transition-transform', modelRestrictionExpanded ? 'rotate-180' : '']"
      />
    </button>

    <div v-show="modelRestrictionExpanded" class="border-t border-gray-200 p-3.5 dark:border-dark-600">
      <div
        v-if="isOpenAIModelRestrictionDisabled"
        class="rounded-lg bg-amber-50 p-3 dark:bg-amber-900/20"
      >
        <p class="text-xs text-amber-700 dark:text-amber-400">
          {{ t('admin.accounts.openai.modelRestrictionDisabledByPassthrough') }}
        </p>
      </div>

      <template v-else>
        <div class="mb-3 flex gap-2">
          <button
            type="button"
            @click="modelRestrictionMode = 'whitelist'"
            :class="[
              'flex-1 rounded-lg px-3 py-1.5 text-sm font-medium transition-all',
              modelRestrictionMode === 'whitelist'
                ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/30 dark:text-primary-400'
                : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-600 dark:text-gray-400 dark:hover:bg-dark-500'
            ]"
          >
            {{ t('admin.accounts.modelWhitelist') }}
          </button>
          <button
            type="button"
            @click="modelRestrictionMode = 'mapping'"
            :class="[
              'flex-1 rounded-lg px-3 py-1.5 text-sm font-medium transition-all',
              modelRestrictionMode === 'mapping'
                ? 'bg-purple-100 text-purple-700 dark:bg-purple-900/30 dark:text-purple-400'
                : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-600 dark:text-gray-400 dark:hover:bg-dark-500'
            ]"
          >
            {{ t('admin.accounts.modelMapping') }}
          </button>
        </div>

        <div v-if="modelRestrictionMode === 'whitelist'">
          <ModelWhitelistSelector
            :model-mappings="modelMappings"
            @apply-mappings="modelMappings.push(...$event)"
            v-model="allowedModels"
            :platform="form.platform === 'anthropic' && accountCategory === 'bedrock' ? 'anthropic' : form.platform"
            :sync-credentials="syncPreviewCredentials"
            :suggested-models="suggestedModels"
            :video-provider="form.platform === 'multimodal' && mediaProtocol === 'third_party_video'"
          />
          <p class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.selectedModels', { count: allowedModels.length }) }}
            <span v-if="allowedModels.length === 0">{{ t('admin.accounts.supportsAllModels') }}</span>
          </p>
        </div>

        <div v-else>
          <div class="mb-3 rounded-lg bg-purple-50 p-3 dark:bg-purple-900/20">
            <p class="text-xs text-purple-700 dark:text-purple-400">
              {{ t('admin.accounts.mapRequestModels') }}
            </p>
          </div>

          <div v-if="modelMappings.length > 0" class="mb-3 max-h-52 space-y-2 overflow-y-auto pr-1">
            <div
              v-for="(mapping, index) in modelMappings"
              :key="getModelMappingKey(mapping)"
              class="flex items-center gap-2"
            >
              <input
                v-model="mapping.from"
                type="text"
                class="input flex-1"
                :placeholder="t('admin.accounts.requestModel')"
              />
              <span class="shrink-0 text-gray-400">→</span>
              <input
                v-model="mapping.to"
                type="text"
                class="input flex-1"
                :placeholder="t('admin.accounts.actualModel')"
              />
              <button
                type="button"
                @click="removeModelMapping(index)"
                class="rounded-lg p-2 text-red-500 transition-colors hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20"
              >
                <Icon name="trash" size="sm" />
              </button>
            </div>
          </div>

          <button
            type="button"
            @click="addModelMapping"
            class="mb-3 w-full rounded-lg border-2 border-dashed border-gray-300 px-4 py-2 text-sm text-gray-600 transition-colors hover:border-gray-400 hover:text-gray-700 dark:border-dark-500 dark:text-gray-400 dark:hover:border-dark-400 dark:hover:text-gray-300"
          >
            + {{ t('admin.accounts.addMapping') }}
          </button>

          <div class="flex flex-wrap gap-2">
            <button
              v-for="preset in activePresetMappings"
              :key="preset.label"
              type="button"
              @click="addPresetMapping(preset.from, preset.to)"
              :class="['rounded-lg px-3 py-1 text-xs transition-colors', preset.color]"
            >
              + {{ preset.label }}
            </button>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import GrokBaseUrlPresets from '../GrokBaseUrlPresets.vue'
import MultimodalProviderFields from '../MultimodalProviderFields.vue'
import { seedanceModels } from '../../seedance'
import Icon from '@/common/widgets/icons/Icon.vue'
import ModelWhitelistSelector from '../ModelWhitelistSelector.vue'
import OpenCodeProtocolRulesEditor from '../OpenCodeProtocolRulesEditor.vue'
import ModelRoutedProviderSetup from '../ModelRoutedProviderSetup.vue'
import { isModelRoutedProviderPlatform } from '../../modelRoutedProviderCatalog'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import {
  cnSupportsNativeResponses,
  defaultAPIKeyBaseURL,
  defaultAPIKeyPlaceholder,
  defaultCNBaseURL,
  isCNAccountPlatform,
  updateCNAdaptiveDefaults,
  updateOpenCodeProtocolRuleDefaults,
  type CNNativeAPIProtocol,
} from '@/core/constants/account'
import { parseGeminiExplicitCacheMaxTTL } from '../../accountEditorFlags'
import type { CreateAccountCredentialContext } from '../../accountEditorContext'

const props = defineProps<{ context: CreateAccountCredentialContext }>()
const {
  accountCategory, addMethod, addModelMapping, addPresetMapping, allowedModels,
  apiKeyBaseUrl, apiKeyHint, apiKeyValue, baseUrlHint, bedrockAccessKeyId,
  bedrockApiKeyValue, bedrockAuthMode, bedrockForceGlobal, bedrockPresets,
  bedrockRegion, bedrockSecretAccessKey, bedrockSessionToken, cnAccountMode, ollamaCloudAccountMode,
  cnAPIProtocol, cnAdaptiveBaseURLs, form, geminiExplicitCacheUpstream,
  geminiExplicitCacheUpstreamMaxTTL, geminiTierAIStudio, getModelMappingKey,
  grokOAuthBaseUrl, grokOAuthCustomBaseUrlEnabled, isOAuthFlow,
  isOpenAIModelRestrictionDisabled, modelMappings, modelRestrictionMode,
  openCodeAccountMode, openCodeProtocolRules, presetMappings, removeModelMapping,
  mediaProtocol, syncPreviewCredentials, t, zhipuOrganization, zhipuProject,
} = props.context

const suggestedModels = computed(() =>
  mediaProtocol.value === 'ark' ? seedanceModels(apiKeyBaseUrl.value) : undefined
)

const geminiExplicitCacheMaxTTLValid = computed(
  () => parseGeminiExplicitCacheMaxTTL(geminiExplicitCacheUpstreamMaxTTL.value).valid
)

const showApiKey = ref(false)
const showBedrockSecret = ref(false)
const showBedrockApiKey = ref(false)
const modelRestrictionExpanded = ref(mediaProtocol.value === 'ark')

const showModelRestriction = computed(() =>
  (form.type === 'apikey' && form.platform !== 'antigravity') ||
  (form.platform === 'anthropic' && accountCategory.value === 'bedrock') ||
  ((form.platform === 'openai' || form.platform === 'grok') && isOAuthFlow.value)
)

const activePresetMappings = computed(() =>
  form.platform === 'anthropic' && accountCategory.value === 'bedrock'
    ? bedrockPresets.value
    : presetMappings.value
)

const modelRestrictionSummary = computed(() => {
  if (isOpenAIModelRestrictionDisabled.value) {
    return t('admin.accounts.providerSetup.passthroughManagedSummary')
  }
  if (modelRestrictionMode.value === 'mapping' && modelMappings.value.length > 0) {
    return t('admin.accounts.providerSetup.mappingCountSummary', { count: modelMappings.value.length })
  }
  if (allowedModels.value.length > 0) {
    return t('admin.accounts.providerSetup.whitelistCountSummary', { count: allowedModels.value.length })
  }
  return t('admin.accounts.providerSetup.allModelsSummary')
})

const modelRestrictionSummaryClass = computed(() => {
  if (isOpenAIModelRestrictionDisabled.value) {
    return 'bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300'
  }
  if (modelRestrictionMode.value === 'mapping' && modelMappings.value.length > 0) {
    return 'bg-purple-100 text-purple-700 dark:bg-purple-900/40 dark:text-purple-300'
  }
  if (allowedModels.value.length > 0) {
    return 'bg-primary-100 text-primary-700 dark:bg-primary-900/40 dark:text-primary-300'
  }
  return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
})

const selectCNAccountMode = (event: Event) => {
  const mode = (event.target as HTMLSelectElement).value === 'coding' ? 'coding' : 'payg'
  const previousMode = cnAccountMode.value
  const currentURLs = { ...cnAdaptiveBaseURLs.value }
  if (cnAPIProtocol.value !== 'adaptive') {
    currentURLs[cnAPIProtocol.value as CNNativeAPIProtocol] = apiKeyBaseUrl.value
  }
  cnAccountMode.value = mode
  if (isCNAccountPlatform(form.platform)) {
    cnAdaptiveBaseURLs.value = updateCNAdaptiveDefaults(currentURLs, form.platform, previousMode, mode)
    apiKeyBaseUrl.value = cnAPIProtocol.value === 'adaptive'
      ? cnAdaptiveBaseURLs.value.chat_completions
      : cnAdaptiveBaseURLs.value[cnAPIProtocol.value]
  }
}

const selectCNAPIProtocol = (event: Event) => {
  const protocol = (event.target as HTMLSelectElement).value as typeof cnAPIProtocol.value
  const previousProtocol = cnAPIProtocol.value
  const currentURLs = { ...cnAdaptiveBaseURLs.value }
  if (previousProtocol !== 'adaptive') {
    currentURLs[previousProtocol] = apiKeyBaseUrl.value.trim()
  }
  cnAdaptiveBaseURLs.value = currentURLs
  cnAPIProtocol.value = protocol
  apiKeyBaseUrl.value = protocol === 'adaptive'
    ? currentURLs.chat_completions
    : currentURLs[protocol]
}

const selectOpenCodeAccountMode = (event: Event) => {
  const mode = (event.target as HTMLSelectElement).value === 'zen' ? 'zen' : 'go'
  const previousMode = openCodeAccountMode.value
  openCodeAccountMode.value = mode
  cnAdaptiveBaseURLs.value = updateCNAdaptiveDefaults(cnAdaptiveBaseURLs.value, 'opencode_go', previousMode, mode)
  openCodeProtocolRules.value = updateOpenCodeProtocolRuleDefaults(openCodeProtocolRules.value, previousMode, mode)
  apiKeyBaseUrl.value = cnAdaptiveBaseURLs.value.chat_completions
}
</script>
