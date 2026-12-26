<template>
  <div v-if="account?.platform === 'ollama_cloud'" class="grid gap-3 sm:grid-cols-2">
    <div><label class="input-label">{{ t('admin.accounts.ollamaCloud.mode') }}</label>
      <select v-model="ollamaCloudAccountMode" class="input">
        <option value="ollama_legacy">{{ t('admin.accounts.ollamaCloud.legacy') }}</option>
        <option value="ollama_credits">{{ t('admin.accounts.ollamaCloud.credits') }}</option>
      </select></div>
    <div><label class="input-label">{{ t('admin.accounts.ollamaCloud.protocol') }}</label>
      <select v-model="editCNAPIProtocol" class="input">
        <option value="adaptive">{{ t('admin.accounts.ollamaCloud.adaptive') }}</option>
        <option value="chat_completions">Chat Completions</option>
        <option value="responses">Responses</option>
        <option value="anthropic">Anthropic Messages</option>
      </select></div>
  </div>

  <div>
    <label class="input-label">{{ t('common.name') }} <span class="text-red-500">*</span></label>
    <input v-model="form.name" type="text" required class="input" data-tour="edit-account-form-name" />
  </div>

  <!-- API Key fields (only for apikey type) -->
  <div v-if="account.type === 'apikey'" class="space-y-4">
    <MultimodalProviderFields
      v-if="account.platform === 'multimodal'"
      v-model:protocol="mediaProtocol"
      v-model:base="editBaseUrl"
      v-model:api-key="editApiKey"
      v-model:models="allowedModels"
      :has-mappings="modelMappings.length > 0"
      @update:protocol="value => { if (value === 'third_party_video') modelRestrictionExpanded = true }"
    />
    <div v-if="isCNAccountPlatform(account.platform)" class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="input-label" for="edit-cn-account-mode">{{ t('admin.accounts.cnProvider.accountMode') }}</label>
        <select id="edit-cn-account-mode" :value="editCNAccountMode" class="input" data-testid="edit-cn-account-mode" @change="selectCNAccountMode">
          <option value="payg">{{ t('admin.accounts.cnProvider.payg') }}</option>
          <option value="coding" :disabled="account.platform === 'deepseek'">{{ t('admin.accounts.cnProvider.coding') }}</option>
        </select>
      </div>
      <div>
        <label class="input-label" for="edit-cn-api-protocol">{{ t('admin.accounts.cnProvider.apiProtocol') }}</label>
        <select id="edit-cn-api-protocol" :value="editCNAPIProtocol" class="input" data-testid="edit-cn-api-protocol" @change="selectCNAPIProtocol">
          <option value="chat_completions">{{ t('admin.accounts.cnProvider.chatCompletions') }}</option>
          <option value="adaptive">{{ t('admin.accounts.cnProvider.adaptive') }}</option>
          <option value="anthropic">{{ t('admin.accounts.cnProvider.anthropic') }}</option>
          <option v-if="account.platform !== 'zhipu'" value="responses">{{ t('admin.accounts.cnProvider.responses') }}</option>
        </select>
      </div>
      <p class="input-hint sm:col-span-2">{{ t('admin.accounts.cnProvider.protocolHint') }}</p>
    </div>

    <div v-if="account.platform === 'opencode_go'">
      <label class="input-label" for="edit-opencode-account-mode">{{ t('admin.accounts.opencode.plan') }}</label>
      <select id="edit-opencode-account-mode" :value="editOpenCodeAccountMode" class="input" data-testid="edit-opencode-account-mode" @change="selectOpenCodeAccountMode">
        <option value="go">{{ t('admin.accounts.opencode.planGo') }}</option>
        <option value="zen">{{ t('admin.accounts.opencode.planZen') }}</option>
      </select>
    </div>

    <div v-if="account.platform === 'zhipu' && editCNAccountMode === 'coding'" class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="input-label">{{ t('admin.accounts.cnProvider.zhipuOrganization') }}</label>
        <input v-model="editZhipuOrganization" type="text" class="input" data-testid="edit-zhipu-organization" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.cnProvider.zhipuProject') }}</label>
        <input v-model="editZhipuProject" type="text" class="input" data-testid="edit-zhipu-project" />
      </div>
      <p class="input-hint sm:col-span-2">{{ t('admin.accounts.cnProvider.zhipuTeamHint') }}</p>
    </div>

    <div v-if="!((isCNAccountPlatform(account.platform) && editCNAPIProtocol === 'adaptive') || account.platform === 'opencode_go')">
      <label for="edit-account-base-url" class="input-label">{{ t('admin.accounts.baseUrl') }}</label>
      <input
        id="edit-account-base-url"
        v-model="editBaseUrl"
        type="text"
        class="input"
        :placeholder="isCNAccountPlatform(account.platform) ? defaultCNBaseURL(account.platform, editCNAccountMode, editCNAPIProtocol) : defaultAPIKeyBaseURL(account.platform)"
      />
      <p v-if="mediaProtocol === 'ark'" class="input-hint">{{ t('admin.accounts.multimodal.arkBaseUrlHint') }}</p>
      <p v-else-if="baseUrlHint" class="input-hint">{{ baseUrlHint }}</p>
      <GrokBaseUrlPresets
        v-if="account.platform === 'grok'"
        class="mt-2"
        @select="editBaseUrl = $event"
      />
    </div>

    <div v-else class="space-y-3" data-testid="edit-cn-adaptive-base-urls">
      <label class="input-label">{{ t('admin.accounts.cnProvider.protocolEndpoints') }}</label>
      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.accounts.cnProvider.chatCompletions') }}</label>
        <input v-model="editCNAdaptiveBaseURLs.chat_completions" type="text" class="input" data-testid="edit-cn-adaptive-base-url-chat-completions" />
      </div>
      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.accounts.cnProvider.anthropic') }}</label>
        <input v-model="editCNAdaptiveBaseURLs.anthropic" type="text" class="input" data-testid="edit-cn-adaptive-base-url-anthropic" />
      </div>
      <div v-if="cnSupportsNativeResponses(account.platform)">
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.accounts.cnProvider.responses') }}</label>
        <input v-model="editCNAdaptiveBaseURLs.responses" type="text" class="input" data-testid="edit-cn-adaptive-base-url-responses" />
      </div>
    </div>

    <OpenCodeProtocolRulesEditor
      v-if="account.platform === 'opencode_go'"
      v-model:rows="editOpenCodeProtocolRules"
      :plan="editOpenCodeAccountMode"
    />

    <div>
      <label for="edit-account-api-key" class="input-label">{{ t('admin.accounts.apiKey') }}</label>
      <div class="relative">
        <input
          id="edit-account-api-key"
          v-model="editApiKey"
          :type="showEditApiKey ? 'text' : 'password'"
          class="input pr-10 font-mono"
          autocomplete="new-password"
          data-1p-ignore
          data-lpignore="true"
          data-bwignore="true"
          :placeholder="defaultAPIKeyPlaceholder(account.platform)"
        />
        <button
          type="button"
          class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
          :aria-label="showEditApiKey ? t('admin.accounts.providerSetup.hideSecret') : t('admin.accounts.providerSetup.showSecret')"
          @click="showEditApiKey = !showEditApiKey"
        >
          <Icon :name="showEditApiKey ? 'eyeOff' : 'eye'" size="sm" />
        </button>
      </div>
      <p class="input-hint">{{ requiresMediaKey ? t('admin.accounts.multimodal.replaceKey') : t('admin.accounts.leaveEmptyToKeep') }}</p>
    </div>
  </div>

  <ModelRoutedProviderSetup v-if="isModelRoutedProviderPlatform(account.platform) && account.type === 'apikey'" :platform="account.platform" />

  <div v-if="account.platform === 'gemini' && account.type === 'apikey'" class="rounded-lg border border-gray-200 p-3.5 dark:border-dark-600">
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
      <label for="edit-gemini-explicit-cache-max-ttl" class="input-label">
        {{ t('admin.accounts.geminiExplicitCacheUpstream.maxTtlLabel') }}
      </label>
      <input
        id="edit-gemini-explicit-cache-max-ttl"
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

  <!-- Grok OAuth client-tool prompt cache & custom upstream URL -->
  <div v-if="account.platform === 'grok' && account.type === 'oauth'" class="space-y-3">
    <div class="rounded-lg border border-gray-200 p-3.5 dark:border-dark-600">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.grokClientToolCache.title') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.grokClientToolCache.hint') }}
          </p>
        </div>
        <Toggle
          v-model="grokClientToolCacheEnabled"
          data-testid="grok-client-tool-cache-toggle"
          :aria-label="t('admin.accounts.grokClientToolCache.title')"
        />
      </div>
    </div>

    <div class="rounded-lg border border-gray-200 p-3.5 dark:border-dark-600">
      <div class="flex items-center justify-between gap-4">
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
  </div>

  <!-- Upstream fields (only for upstream type) -->
  <div v-if="account.type === 'upstream'" class="space-y-4">
    <div>
      <label class="input-label">{{ t('admin.accounts.upstream.baseUrl') }}</label>
      <input v-model="editBaseUrl" type="text" class="input" placeholder="https://cloudcode-pa.googleapis.com" />
      <p class="input-hint">{{ t('admin.accounts.upstream.baseUrlHint') }}</p>
    </div>
    <div>
      <label class="input-label">{{ t('admin.accounts.upstream.apiKey') }}</label>
      <div class="relative">
        <input
          v-model="editApiKey"
          :type="showEditApiKey ? 'text' : 'password'"
          class="input pr-10 font-mono"
          placeholder="sk-..."
        />
        <button
          type="button"
          class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
          :aria-label="showEditApiKey ? t('admin.accounts.providerSetup.hideSecret') : t('admin.accounts.providerSetup.showSecret')"
          @click="showEditApiKey = !showEditApiKey"
        >
          <Icon :name="showEditApiKey ? 'eyeOff' : 'eye'" size="sm" />
        </button>
      </div>
      <p class="input-hint">{{ t('admin.accounts.leaveEmptyToKeep') }}</p>
    </div>
  </div>

  <!-- Vertex Service Account -->
  <div v-if="(account.platform === 'gemini' || account.platform === 'anthropic') && account.type === 'service_account'" class="grid grid-cols-1 gap-4 sm:grid-cols-2">
    <div>
      <label class="input-label">Project ID</label>
      <input
        v-model="editVertexProjectId"
        type="text"
        class="input font-mono"
        readonly
        :placeholder="t('admin.accounts.vertexProjectIdPlaceholder')"
      />
      <p class="input-hint">{{ t('admin.accounts.vertexSaJsonEditHint') }}</p>
    </div>
    <div>
      <label class="input-label">Location</label>
      <select v-model="editVertexLocation" required class="input font-mono">
        <optgroup v-for="group in VERTEX_LOCATION_OPTIONS" :key="group.label" :label="group.label">
          <option v-for="option in group.options" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </optgroup>
      </select>
      <p class="input-hint">{{ t('admin.accounts.vertexLocationHint') }}</p>
    </div>
  </div>

  <!-- Bedrock fields -->
  <div v-if="account.type === 'bedrock'" class="space-y-4">
    <template v-if="!isBedrockAPIKeyMode">
      <div>
        <label class="input-label">{{ t('admin.accounts.bedrockAccessKeyId') }}</label>
        <input v-model="editBedrockAccessKeyId" type="text" class="input font-mono" placeholder="AKIA..." />
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.bedrockSecretAccessKey') }}</label>
        <div class="relative">
          <input
            v-model="editBedrockSecretAccessKey"
            :type="showBedrockSecret ? 'text' : 'password'"
            class="input pr-10 font-mono"
            :placeholder="t('admin.accounts.bedrockSecretKeyLeaveEmpty')"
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
        <p class="input-hint">{{ t('admin.accounts.bedrockSecretKeyLeaveEmpty') }}</p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.bedrockSessionToken') }}</label>
        <input
          v-model="editBedrockSessionToken"
          type="password"
          class="input font-mono"
          :placeholder="t('admin.accounts.bedrockSecretKeyLeaveEmpty')"
        />
        <p class="input-hint">{{ t('admin.accounts.bedrockSessionTokenHint') }}</p>
      </div>
    </template>

    <div v-if="isBedrockAPIKeyMode">
      <label class="input-label">{{ t('admin.accounts.bedrockApiKeyInput') }}</label>
      <div class="relative">
        <input
          v-model="editBedrockApiKeyValue"
          :type="showBedrockApiKey ? 'text' : 'password'"
          class="input pr-10 font-mono"
          :placeholder="t('admin.accounts.bedrockApiKeyLeaveEmpty')"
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
      <p class="input-hint">{{ t('admin.accounts.bedrockApiKeyLeaveEmpty') }}</p>
    </div>

    <div>
      <label class="input-label">{{ t('admin.accounts.bedrockRegion') }}</label>
      <input v-model="editBedrockRegion" type="text" class="input" placeholder="us-east-1" />
      <p class="input-hint">{{ t('admin.accounts.bedrockRegionHint') }}</p>
    </div>

    <div>
      <label class="flex cursor-pointer items-center gap-2">
        <input
          v-model="editBedrockForceGlobal"
          type="checkbox"
          class="rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500"
        />
        <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('admin.accounts.bedrockForceGlobal') }}</span>
      </label>
      <p class="input-hint mt-1">{{ t('admin.accounts.bedrockForceGlobalHint') }}</p>
    </div>
  </div>

  <!-- Antigravity OAuth Project ID -->
  <div v-if="account.platform === 'antigravity' && account.type === 'oauth'">
    <label class="input-label">{{ t('admin.accounts.antigravityProjectIdLabel') }}</label>
    <input
      v-model="antigravityProjectId"
      data-testid="antigravity-project-id-input"
      type="text"
      class="input font-mono"
      :placeholder="t('admin.accounts.antigravityProjectIdPlaceholder')"
    />
    <p class="input-hint">{{ t('admin.accounts.antigravityProjectIdHint') }}</p>
  </div>

  <!-- Collapsible Model Restriction (API Key, OpenAI/Grok OAuth, Vertex SA, Bedrock) -->
  <div v-if="showStandardModelRestriction" class="rounded-lg border border-gray-200 dark:border-dark-600">
    <button
      type="button"
      data-testid="edit-model-restriction-toggle"
      class="flex w-full items-center justify-between gap-2 px-3.5 py-2.5 text-left transition-colors hover:bg-gray-50 dark:hover:bg-dark-700/50"
      @click="modelRestrictionExpanded = !modelRestrictionExpanded"
    >
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <span class="text-sm font-medium text-gray-800 dark:text-gray-200">{{ t('admin.accounts.modelRestriction') }}</span>
        <span class="rounded-full px-2 py-0.5 text-[11px] font-medium" :class="modelRestrictionSummaryClass">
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
            :platform="account.type === 'bedrock' ? 'anthropic' : (account?.platform || 'anthropic')"
            :account-id="account.type === 'bedrock' || mediaProtocol === 'ark' ? undefined : account?.id"
            :suggested-models="suggestedModels"
            :video-provider="account.platform === 'multimodal' && mediaProtocol === 'third_party_video'"
          />
          <p class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.selectedModels', { count: allowedModels.length }) }}
            <span v-if="allowedModels.length === 0 && modelMappings.length === 0">{{ t('admin.accounts.supportsAllModels') }}</span>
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
              <input v-model="mapping.from" type="text" class="input flex-1" :placeholder="t('admin.accounts.requestModel')" />
              <span class="shrink-0 text-gray-400">→</span>
              <input v-model="mapping.to" type="text" class="input flex-1" :placeholder="t('admin.accounts.actualModel')" />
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

  <!-- Collapsible Antigravity Model Mapping -->
  <div v-if="account.platform === 'antigravity'" class="rounded-lg border border-gray-200 dark:border-dark-600">
    <button
      type="button"
      class="flex w-full items-center justify-between gap-2 px-3.5 py-2.5 text-left transition-colors hover:bg-gray-50 dark:hover:bg-dark-700/50"
      @click="antigravityModelsExpanded = !antigravityModelsExpanded"
    >
      <div class="flex min-w-0 items-center gap-2">
        <span class="text-sm font-medium text-gray-800 dark:text-gray-200">{{ t('admin.accounts.modelRestriction') }}</span>
        <span class="rounded-full bg-purple-100 px-2 py-0.5 text-[11px] font-medium text-purple-700 dark:bg-purple-900/40 dark:text-purple-300">
          {{
            antigravityModelMappings.length > 0
              ? t('admin.accounts.providerSetup.mappingCountSummary', { count: antigravityModelMappings.length })
              : t('admin.accounts.providerSetup.allModelsSummary')
          }}
        </span>
      </div>
      <Icon
        name="chevronDown"
        size="sm"
        :class="['shrink-0 text-gray-400 transition-transform', antigravityModelsExpanded ? 'rotate-180' : '']"
      />
    </button>

    <div v-show="antigravityModelsExpanded" class="border-t border-gray-200 p-3.5 dark:border-dark-600">
      <div class="mb-3 rounded-lg bg-purple-50 p-3 dark:bg-purple-900/20">
        <p class="text-xs text-purple-700 dark:text-purple-400">{{ t('admin.accounts.mapRequestModels') }}</p>
      </div>

      <div class="mb-3 flex flex-wrap gap-2">
        <button
          type="button"
          @click="syncAntigravityUpstreamModels"
          :disabled="isSyncingAntigravityUpstream || !account?.id"
          class="rounded-lg border border-emerald-200 px-3 py-1.5 text-sm text-emerald-600 hover:bg-emerald-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-emerald-800 dark:text-emerald-400 dark:hover:bg-emerald-900/30"
        >
          {{ isSyncingAntigravityUpstream ? t('admin.accounts.syncUpstreamModelsLoading') : t('admin.accounts.syncUpstreamModels') }}
        </button>
      </div>

      <div v-if="antigravityModelMappings.length > 0" class="mb-3 max-h-56 space-y-2 overflow-y-auto pr-1">
        <div
          v-for="(mapping, index) in antigravityModelMappings"
          :key="getAntigravityModelMappingKey(mapping)"
          class="space-y-1"
        >
          <div class="flex items-center gap-2">
            <input
              v-model="mapping.from"
              type="text"
              :class="[
                'input flex-1',
                !isValidWildcardPattern(mapping.from) ? 'border-red-500 dark:border-red-500' : ''
              ]"
              :placeholder="t('admin.accounts.requestModel')"
            />
            <span class="shrink-0 text-gray-400">→</span>
            <input
              v-model="mapping.to"
              type="text"
              :class="[
                'input flex-1',
                mapping.to.includes('*') ? 'border-red-500 dark:border-red-500' : ''
              ]"
              :placeholder="t('admin.accounts.actualModel')"
            />
            <button
              type="button"
              @click="removeAntigravityModelMapping(index)"
              class="rounded-lg p-2 text-red-500 transition-colors hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20"
            >
              <Icon name="trash" size="sm" />
            </button>
          </div>
          <p v-if="!isValidWildcardPattern(mapping.from)" class="text-xs text-red-500">
            {{ t('admin.accounts.wildcardOnlyAtEnd') }}
          </p>
          <p v-if="mapping.to.includes('*')" class="text-xs text-red-500">
            {{ t('admin.accounts.targetNoWildcard') }}
          </p>
        </div>
      </div>

      <button
        type="button"
        @click="addAntigravityModelMapping"
        class="mb-3 w-full rounded-lg border-2 border-dashed border-gray-300 px-4 py-2 text-sm text-gray-600 transition-colors hover:border-gray-400 hover:text-gray-700 dark:border-dark-500 dark:text-gray-400 dark:hover:border-dark-400 dark:hover:text-gray-300"
      >
        + {{ t('admin.accounts.addMapping') }}
      </button>

      <div class="flex flex-wrap gap-2">
        <button
          v-for="preset in antigravityPresetMappings"
          :key="preset.label"
          type="button"
          @click="addAntigravityPresetMapping(preset.from, preset.to)"
          :class="['rounded-lg px-3 py-1 text-xs transition-colors', preset.color]"
        >
          + {{ preset.label }}
        </button>
      </div>
    </div>
  </div>

  <!-- Optional Notes at bottom of Left Card -->
  <div class="border-t border-gray-100 pt-3.5 dark:border-dark-700">
    <label class="input-label">
      {{ t('admin.accounts.notes') }}
      <span class="font-normal text-gray-400 dark:text-gray-500">{{ t('common.optional') }}</span>
    </label>
    <textarea
      v-model="form.notes"
      rows="2"
      class="input"
      :placeholder="t('admin.accounts.notesPlaceholder')"
    ></textarea>
    <p class="input-hint">{{ t('admin.accounts.notesHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import GrokBaseUrlPresets from '../GrokBaseUrlPresets.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import ModelWhitelistSelector from '../ModelWhitelistSelector.vue'
import OpenCodeProtocolRulesEditor from '../OpenCodeProtocolRulesEditor.vue'
import MultimodalProviderFields from '../MultimodalProviderFields.vue'
import { changedMediaOrigin, mediaProtocolFromCredentials, seedanceModels } from '../../seedance'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import ModelRoutedProviderSetup from '../ModelRoutedProviderSetup.vue'
import { isModelRoutedProviderPlatform } from '../../modelRoutedProviderCatalog'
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
import type { EditAccountCredentialContext } from '../../accountEditorContext'

const props = defineProps<{ context: EditAccountCredentialContext }>()
const {
  VERTEX_LOCATION_OPTIONS, account, addAntigravityModelMapping, addAntigravityPresetMapping,
  addModelMapping, addPresetMapping, allowedModels, antigravityModelMappings,
  antigravityPresetMappings, antigravityProjectId, baseUrlHint, bedrockPresets,
  editApiKey, editBaseUrl, editCNAccountMode, ollamaCloudAccountMode, editCNAPIProtocol, editCNAdaptiveBaseURLs,
  editOpenCodeAccountMode, editOpenCodeProtocolRules, editZhipuOrganization, editZhipuProject,
  editBedrockAccessKeyId, editBedrockApiKeyValue, editBedrockForceGlobal, editBedrockRegion,
  editBedrockSecretAccessKey, editBedrockSessionToken, editVertexLocation, editVertexProjectId,
  form, geminiExplicitCacheUpstream, geminiExplicitCacheUpstreamMaxTTL,
  getAntigravityModelMappingKey, getModelMappingKey, grokClientToolCacheEnabled,
  grokOAuthBaseUrl, grokOAuthCustomBaseUrlEnabled, isBedrockAPIKeyMode,
  isOpenAIModelRestrictionDisabled, isSyncingAntigravityUpstream, isValidWildcardPattern,
  mediaProtocol, modelMappings, modelRestrictionMode, presetMappings, removeAntigravityModelMapping,
  removeModelMapping, syncAntigravityUpstreamModels, t,
} = props.context

const suggestedModels = computed(() =>
  mediaProtocol.value === 'ark' ? seedanceModels(editBaseUrl.value) : undefined
)
const requiresMediaKey = computed(() => account.value.platform === 'multimodal' &&
  (mediaProtocol.value !== 'relay' || mediaProtocolFromCredentials(account.value.credentials) !== 'relay') &&
  changedMediaOrigin(account.value.credentials?.base_url, editBaseUrl.value)
)

const geminiExplicitCacheMaxTTLValid = computed(
  () => parseGeminiExplicitCacheMaxTTL(geminiExplicitCacheUpstreamMaxTTL.value).valid
)

const showEditApiKey = ref(false)
const showBedrockSecret = ref(false)
const showBedrockApiKey = ref(false)
const modelRestrictionExpanded = ref(false)
const antigravityModelsExpanded = ref(false)

watch(
  () => account.value?.id,
  () => {
    showEditApiKey.value = false
    showBedrockSecret.value = false
    showBedrockApiKey.value = false
    modelRestrictionExpanded.value = mediaProtocol.value === 'third_party_video' ||
      allowedModels.value.length > 0 || modelMappings.value.length > 0
    antigravityModelsExpanded.value = antigravityModelMappings.value.length > 0
  },
  { immediate: true }
)

const showStandardModelRestriction = computed(() =>
  (account.value.type === 'apikey' && account.value.platform !== 'antigravity') ||
  ((account.value.platform === 'openai' || account.value.platform === 'grok') && account.value.type === 'oauth') ||
  ((account.value.platform === 'gemini' || account.value.platform === 'anthropic') && account.value.type === 'service_account') ||
  account.value.type === 'bedrock'
)

const activePresetMappings = computed(() =>
  account.value.type === 'bedrock' ? bedrockPresets.value : presetMappings.value
)

const modelRestrictionSummary = computed(() => {
  if (isOpenAIModelRestrictionDisabled.value) {
    return t('admin.accounts.providerSetup.passthroughManagedSummary')
  }
  const mappingCount = modelMappings.value.length
  const whitelistCount = allowedModels.value.length
  if (mappingCount > 0 && whitelistCount === 0) {
    return t('admin.accounts.providerSetup.mappingCountSummary', { count: mappingCount })
  }
  if (whitelistCount > 0 && mappingCount > 0) {
    return t('admin.accounts.providerSetup.whitelistAndMappingSummary', {
      whitelist: whitelistCount,
      mapping: mappingCount,
    })
  }
  if (whitelistCount > 0) {
    return t('admin.accounts.providerSetup.whitelistCountSummary', { count: whitelistCount })
  }
  return t('admin.accounts.providerSetup.allModelsSummary')
})

const modelRestrictionSummaryClass = computed(() => {
  if (isOpenAIModelRestrictionDisabled.value) {
    return 'bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300'
  }
  if (modelMappings.value.length > 0 && allowedModels.value.length === 0) {
    return 'bg-purple-100 text-purple-700 dark:bg-purple-900/40 dark:text-purple-300'
  }
  if (allowedModels.value.length > 0 || modelMappings.value.length > 0) {
    return 'bg-primary-100 text-primary-700 dark:bg-primary-900/40 dark:text-primary-300'
  }
  return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
})

const selectCNAccountMode = (event: Event) => {
  const mode = (event.target as HTMLSelectElement).value === 'coding' ? 'coding' : 'payg'
  const previousMode = editCNAccountMode.value
  const currentURLs = { ...editCNAdaptiveBaseURLs.value }
  if (editCNAPIProtocol.value !== 'adaptive') {
    currentURLs[editCNAPIProtocol.value as CNNativeAPIProtocol] = editBaseUrl.value
  }
  editCNAccountMode.value = mode
  if (isCNAccountPlatform(account.value.platform)) {
    editCNAdaptiveBaseURLs.value = updateCNAdaptiveDefaults(currentURLs, account.value.platform, previousMode, mode)
    editBaseUrl.value = editCNAPIProtocol.value === 'adaptive'
      ? editCNAdaptiveBaseURLs.value.chat_completions
      : editCNAdaptiveBaseURLs.value[editCNAPIProtocol.value]
  }
}

const selectCNAPIProtocol = (event: Event) => {
  const protocol = (event.target as HTMLSelectElement).value as typeof editCNAPIProtocol.value
  const previousProtocol = editCNAPIProtocol.value
  const currentURLs = { ...editCNAdaptiveBaseURLs.value }
  if (previousProtocol !== 'adaptive') {
    currentURLs[previousProtocol] = editBaseUrl.value.trim()
  }
  editCNAdaptiveBaseURLs.value = currentURLs
  editCNAPIProtocol.value = protocol
  editBaseUrl.value = protocol === 'adaptive'
    ? currentURLs.chat_completions
    : currentURLs[protocol]
}

const selectOpenCodeAccountMode = (event: Event) => {
  const mode = (event.target as HTMLSelectElement).value === 'zen' ? 'zen' : 'go'
  const previousMode = editOpenCodeAccountMode.value
  editOpenCodeAccountMode.value = mode
  editCNAdaptiveBaseURLs.value = updateCNAdaptiveDefaults(editCNAdaptiveBaseURLs.value, 'opencode_go', previousMode, mode)
  editOpenCodeProtocolRules.value = updateOpenCodeProtocolRuleDefaults(editOpenCodeProtocolRules.value, previousMode, mode)
  editBaseUrl.value = editCNAdaptiveBaseURLs.value.chat_completions
}
</script>
