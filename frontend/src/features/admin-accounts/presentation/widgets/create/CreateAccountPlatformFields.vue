<template>
  <!-- Top Auth Type Strip -->
  <template v-if="showAuth">
    <div data-tour="account-form-type" class="space-y-3">
      <AccountAuthTypePicker v-model="authType" :platform="form.platform" />

      <div
        v-if="form.platform === 'anthropic' && accountCategory === 'service_account'"
        class="rounded-lg border border-sky-200 bg-sky-50 px-3 py-2 text-xs text-sky-800 dark:border-sky-800/40 dark:bg-sky-900/20 dark:text-sky-200"
      >
        <p>{{ t('admin.accounts.vertexAnthropicHint') }}</p>
      </div>

      <div v-if="form.platform === 'gemini'" class="space-y-2.5">
        <div class="flex items-center justify-between gap-2">
          <p class="text-xs text-gray-500 dark:text-gray-400">
            {{
              accountCategory === 'apikey'
                ? t('admin.accounts.gemini.accountType.apiKeyNote')
                : accountCategory === 'service_account'
                  ? t('admin.accounts.vertexGeminiHint')
                  : t('admin.accounts.oauth.gemini.oauthTypeLabel')
            }}
          </p>
          <div class="flex shrink-0 items-center gap-2">
            <a
              v-if="accountCategory === 'apikey'"
              :href="geminiHelpLinks.apiKey"
              class="text-xs font-medium text-blue-600 hover:underline dark:text-blue-400"
              target="_blank"
              rel="noreferrer"
            >
              {{ t('admin.accounts.gemini.accountType.apiKeyLink') }}
            </a>
            <button
              type="button"
              @click="showGeminiHelpDialog = true"
              class="flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/20"
            >
              <Icon name="questionCircle" size="sm" />
              {{ t('admin.accounts.gemini.helpButton') }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </template>

  <!-- Primary Identity: Account Name -->
  <template v-if="showName">
    <div>
      <label for="create-account-name" class="input-label">
        {{ t('admin.accounts.accountName') }}
        <span v-if="!isGrokSSOInputMethod" class="text-red-500">*</span>
      </label>
      <input
        id="create-account-name"
        v-model="form.name"
        type="text"
        :required="!isGrokSSOInputMethod"
        class="input"
        :placeholder="t('admin.accounts.enterAccountName')"
        data-tour="account-form-name"
      />
    </div>
  </template>

  <!-- Platform-specific Credentials & Options -->
  <template v-if="showPlatform">
    <div v-if="form.platform === 'gemini'" class="space-y-4">
      <!-- OAuth Type Selection (only show when oauth-based is selected) -->
      <div v-if="accountCategory === 'oauth-based'">
        <label class="input-label">{{ t('admin.accounts.oauth.gemini.oauthTypeLabel') }}</label>
        <div class="mt-2 grid grid-cols-1 gap-3 sm:grid-cols-2">
          <!-- Google One OAuth -->
          <button
            type="button"
            @click="handleSelectGeminiOAuthType('google_one')"
            :class="[
              'flex items-center gap-3 rounded-lg border-2 p-3 text-left transition-all',
              geminiOAuthType === 'google_one'
                ? 'border-purple-500 bg-purple-50 dark:bg-purple-900/20'
                : 'border-gray-200 hover:border-purple-300 dark:border-dark-600 dark:hover:border-purple-700'
            ]"
          >
            <div
              :class="[
                'flex h-8 w-8 shrink-0 items-center justify-center rounded-lg',
                geminiOAuthType === 'google_one'
                  ? 'bg-purple-500 text-white'
                  : 'bg-gray-100 text-gray-500 dark:bg-dark-600 dark:text-gray-400'
              ]"
            >
              <Icon name="user" size="sm" />
            </div>
            <div class="min-w-0">
              <span class="block text-sm font-medium text-gray-900 dark:text-white">Google One</span>
              <span class="text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.accounts.gemini.oauthType.googleOneDesc') }}
              </span>
              <div class="mt-2 flex flex-wrap gap-1">
                <span class="rounded bg-purple-100 px-2 py-0.5 text-[10px] font-semibold text-purple-700 dark:bg-purple-900/40 dark:text-purple-300">
                  {{ t('admin.accounts.gemini.oauthType.badges.individuals') }}
                </span>
                <span class="rounded bg-emerald-100 px-2 py-0.5 text-[10px] font-semibold text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300">
                  {{ t('admin.accounts.gemini.oauthType.badges.noGcp') }}
                </span>
              </div>
            </div>
          </button>

          <!-- GCP Code Assist OAuth -->
          <button
            type="button"
            @click="handleSelectGeminiOAuthType('code_assist')"
            :class="[
              'flex items-center gap-3 rounded-lg border-2 p-3 text-left transition-all',
              geminiOAuthType === 'code_assist'
                ? 'border-blue-500 bg-blue-50 dark:bg-blue-900/20'
                : 'border-gray-200 hover:border-blue-300 dark:border-dark-600 dark:hover:border-blue-700'
            ]"
          >
            <div
              :class="[
                'flex h-8 w-8 shrink-0 items-center justify-center rounded-lg',
                geminiOAuthType === 'code_assist'
                  ? 'bg-blue-500 text-white'
                  : 'bg-gray-100 text-gray-500 dark:bg-dark-600 dark:text-gray-400'
              ]"
            >
              <Icon name="cloud" size="sm" />
            </div>
            <div class="min-w-0">
              <span class="block text-sm font-medium text-gray-900 dark:text-white">GCP Code Assist</span>
              <span class="text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.accounts.gemini.oauthType.codeAssistDesc') }}
              </span>
              <div class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.accounts.gemini.oauthType.codeAssistRequirement') }}
                <a
                  :href="geminiHelpLinks.gcpProject"
                  class="ml-1 text-blue-600 hover:underline dark:text-blue-400"
                  target="_blank"
                  rel="noreferrer"
                >
                  {{ t('admin.accounts.gemini.oauthType.gcpProjectLink') }}
                </a>
              </div>
              <div class="mt-2 flex flex-wrap gap-1">
                <span class="rounded bg-blue-100 px-2 py-0.5 text-[10px] font-semibold text-blue-700 dark:bg-blue-900/40 dark:text-blue-300">
                  {{ t('admin.accounts.gemini.oauthType.badges.enterprise') }}
                </span>
                <span class="rounded bg-emerald-100 px-2 py-0.5 text-[10px] font-semibold text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300">
                  {{ t('admin.accounts.gemini.oauthType.badges.highConcurrency') }}
                </span>
              </div>
            </div>
          </button>
        </div>

        <!-- Advanced Options Toggle -->
        <div class="mt-3">
          <button
            type="button"
            @click="showAdvancedOAuth = !showAdvancedOAuth"
            class="flex items-center gap-2 text-sm text-gray-600 hover:text-gray-900 dark:text-gray-400 dark:hover:text-gray-200"
          >
            <Icon name="chevronRight" size="sm" :class="['transition-transform', showAdvancedOAuth ? 'rotate-90' : '']" />
            <span>
              {{
                showAdvancedOAuth
                  ? t('admin.accounts.gemini.oauthType.hideAdvanced')
                  : t('admin.accounts.gemini.oauthType.showAdvanced')
              }}
            </span>
          </button>
        </div>

        <!-- Custom OAuth Client (Advanced) -->
        <div v-if="showAdvancedOAuth" class="group relative mt-3">
          <button
            type="button"
            :disabled="!geminiAIStudioOAuthEnabled"
            @click="handleSelectGeminiOAuthType('ai_studio')"
            :class="[
              'flex w-full items-center gap-3 rounded-lg border-2 p-3 text-left transition-all',
              !geminiAIStudioOAuthEnabled ? 'cursor-not-allowed opacity-60' : '',
              geminiOAuthType === 'ai_studio'
                ? 'border-amber-500 bg-amber-50 dark:bg-amber-900/20'
                : 'border-gray-200 hover:border-amber-300 dark:border-dark-600 dark:hover:border-amber-700'
            ]"
          >
            <div
              :class="[
                'flex h-8 w-8 shrink-0 items-center justify-center rounded-lg',
                geminiOAuthType === 'ai_studio'
                  ? 'bg-amber-500 text-white'
                  : 'bg-gray-100 text-gray-500 dark:bg-dark-600 dark:text-gray-400'
              ]"
            >
              <Icon name="sparkles" size="sm" />
            </div>
            <div class="min-w-0">
              <span class="block text-sm font-medium text-gray-900 dark:text-white">
                {{ t('admin.accounts.gemini.oauthType.customTitle') }}
              </span>
              <span class="text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.accounts.gemini.oauthType.customDesc') }}
              </span>
              <div class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.accounts.gemini.oauthType.customRequirement') }}
              </div>
              <div class="mt-2 flex flex-wrap gap-1">
                <span class="rounded bg-amber-100 px-2 py-0.5 text-[10px] font-semibold text-amber-700 dark:bg-amber-900/40 dark:text-amber-300">
                  {{ t('admin.accounts.gemini.oauthType.badges.orgManaged') }}
                </span>
                <span class="rounded bg-amber-100 px-2 py-0.5 text-[10px] font-semibold text-amber-700 dark:bg-amber-900/40 dark:text-amber-300">
                  {{ t('admin.accounts.gemini.oauthType.badges.adminRequired') }}
                </span>
              </div>
            </div>
            <span
              v-if="!geminiAIStudioOAuthEnabled"
              class="ml-auto shrink-0 rounded bg-amber-100 px-2 py-0.5 text-xs text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
            >
              {{ t('admin.accounts.oauth.gemini.aiStudioNotConfiguredShort') }}
            </span>
          </button>

          <div
            v-if="!geminiAIStudioOAuthEnabled"
            class="pointer-events-none absolute right-0 top-full z-50 mt-2 w-80 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800 opacity-0 shadow-lg transition-opacity group-hover:opacity-100 dark:border-amber-700 dark:bg-amber-900/40 dark:text-amber-200"
          >
            {{ t('admin.accounts.oauth.gemini.aiStudioNotConfiguredTip') }}
          </div>
        </div>
      </div>

      <!-- Tier selection (used as fallback when auto-detection is unavailable/fails) -->
      <div v-if="accountCategory === 'oauth-based'">
        <label class="input-label">{{ t('admin.accounts.gemini.tier.label') }}</label>
        <div class="mt-1.5">
          <select v-if="geminiOAuthType === 'google_one'" v-model="geminiTierGoogleOne" class="input">
            <option value="google_one_free">{{ t('admin.accounts.gemini.tier.googleOne.free') }}</option>
            <option value="google_ai_pro">{{ t('admin.accounts.gemini.tier.googleOne.pro') }}</option>
            <option value="google_ai_ultra">{{ t('admin.accounts.gemini.tier.googleOne.ultra') }}</option>
          </select>
          <select v-else-if="geminiOAuthType === 'code_assist'" v-model="geminiTierGcp" class="input">
            <option value="gcp_standard">{{ t('admin.accounts.gemini.tier.gcp.standard') }}</option>
            <option value="gcp_enterprise">{{ t('admin.accounts.gemini.tier.gcp.enterprise') }}</option>
          </select>
          <select v-else v-model="geminiTierAIStudio" class="input">
            <option value="aistudio_free">{{ t('admin.accounts.gemini.tier.aiStudio.free') }}</option>
            <option value="aistudio_paid">{{ t('admin.accounts.gemini.tier.aiStudio.paid') }}</option>
          </select>
        </div>
        <p class="input-hint">{{ t('admin.accounts.gemini.tier.hint') }}</p>
      </div>
    </div>

    <div v-if="form.platform === 'antigravity' && antigravityAccountType === 'oauth'">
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

    <!-- Upstream config (only for Antigravity upstream type) -->
    <div v-if="form.platform === 'antigravity' && antigravityAccountType === 'upstream'" class="space-y-4">
      <div>
        <label class="input-label">{{ t('admin.accounts.upstream.baseUrl') }}</label>
        <input
          v-model="upstreamBaseUrl"
          type="text"
          required
          class="input"
          placeholder="https://cloudcode-pa.googleapis.com"
        />
        <p class="input-hint">{{ t('admin.accounts.upstream.baseUrlHint') }}</p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.upstream.apiKey') }}</label>
        <div class="relative">
          <input
            v-model="upstreamApiKey"
            :type="showUpstreamApiKey ? 'text' : 'password'"
            required
            class="input pr-10 font-mono"
            placeholder="sk-..."
          />
          <button
            type="button"
            class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
            :aria-label="showUpstreamApiKey ? t('admin.accounts.providerSetup.hideSecret') : t('admin.accounts.providerSetup.showSecret')"
            @click="showUpstreamApiKey = !showUpstreamApiKey"
          >
            <Icon :name="showUpstreamApiKey ? 'eyeOff' : 'eye'" size="sm" />
          </button>
        </div>
        <p class="input-hint">{{ t('admin.accounts.upstream.apiKeyHint') }}</p>
      </div>
    </div>

    <!-- Vertex Service Account -->
    <div v-if="(form.platform === 'gemini' || form.platform === 'anthropic') && accountCategory === 'service_account'" class="space-y-4">
      <div>
        <label class="input-label">Service Account JSON</label>
        <input
          ref="vertexServiceAccountFileInput"
          type="file"
          accept="application/json,.json"
          class="hidden"
          @change="handleVertexServiceAccountFile"
        />
        <div
          :class="[
            'rounded-lg border-2 border-dashed px-4 py-5 transition-colors',
            vertexServiceAccountDragActive
              ? 'border-sky-500 bg-sky-50 dark:border-sky-500 dark:bg-sky-900/20'
              : 'border-gray-300 bg-gray-50 hover:border-sky-400 hover:bg-sky-50/60 dark:border-dark-500 dark:bg-dark-700/40 dark:hover:border-sky-600 dark:hover:bg-sky-900/10'
          ]"
          @dragenter.prevent="vertexServiceAccountDragActive = true"
          @dragover.prevent="vertexServiceAccountDragActive = true"
          @dragleave.prevent="vertexServiceAccountDragActive = false"
          @drop.prevent="handleVertexServiceAccountDrop"
        >
          <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div class="min-w-0">
              <div class="flex items-center gap-2 text-sm font-medium text-gray-900 dark:text-white">
                <Icon name="upload" size="sm" />
                <span>{{ vertexClientEmail ? t('admin.accounts.vertexSaJsonLoaded') : t('admin.accounts.vertexSaJsonDrop') }}</span>
              </div>
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                {{ vertexClientEmail ? t('admin.accounts.vertexSaJsonKeyHidden') : t('admin.accounts.vertexSaJsonDropHint') }}
              </p>
            </div>
            <button
              type="button"
              class="btn btn-secondary shrink-0"
              @click="vertexServiceAccountFileInput?.click()"
            >
              <Icon name="upload" size="sm" />
              {{ t('admin.accounts.vertexSaJsonSelectBtn') }}
            </button>
          </div>
          <div
            v-if="vertexClientEmail"
            class="mt-3 rounded-md border border-sky-200 bg-white px-3 py-2 text-xs text-sky-900 dark:border-sky-800/50 dark:bg-dark-800 dark:text-sky-200"
          >
            <div class="truncate">Project ID: <span class="font-mono">{{ vertexProjectId }}</span></div>
            <div class="truncate">Client Email: <span class="font-mono">{{ vertexClientEmail }}</span></div>
          </div>
        </div>
        <p class="input-hint">{{ t('admin.accounts.vertexSaJsonUploadHint') }}</p>
      </div>

      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label class="input-label">Project ID</label>
          <input
            v-model="vertexProjectId"
            type="text"
            class="input font-mono"
            readonly
            :placeholder="t('admin.accounts.vertexProjectIdPlaceholder')"
          />
        </div>
        <div>
          <label class="input-label">Location</label>
          <select v-model="vertexLocation" required class="input font-mono">
            <optgroup v-for="group in VERTEX_LOCATION_OPTIONS" :key="group.label" :label="group.label">
              <option v-for="option in group.options" :key="option.value" :value="option.value">
                {{ option.label }}
              </option>
            </optgroup>
          </select>
          <p class="input-hint">{{ t('admin.accounts.vertexLocationHint') }}</p>
        </div>
      </div>
    </div>

    <!-- Antigravity model restriction (applies to OAuth + Upstream, collapsible) -->
    <div v-if="form.platform === 'antigravity'" class="rounded-lg border border-gray-200 dark:border-dark-600">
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
        <Icon name="chevronDown" size="sm" :class="['shrink-0 text-gray-400 transition-transform', antigravityModelsExpanded ? 'rotate-180' : '']" />
      </button>

      <div v-show="antigravityModelsExpanded" class="border-t border-gray-200 p-3.5 dark:border-dark-600">
        <div class="mb-3 rounded-lg bg-purple-50 p-3 dark:bg-purple-900/20">
          <p class="text-xs text-purple-700 dark:text-purple-400">
            {{ t('admin.accounts.mapRequestModels') }}
          </p>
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
  </template>

  <!-- Secondary Identity: Optional Notes -->
  <template v-if="showNotes">
    <div class="border-t border-gray-100 pt-3.5 dark:border-dark-700">
      <label for="create-account-notes" class="input-label">
        {{ t('admin.accounts.notes') }}
        <span class="font-normal text-gray-400 dark:text-gray-500">{{ t('common.optional') }}</span>
      </label>
      <textarea
        id="create-account-notes"
        v-model="form.notes"
        rows="2"
        class="input"
        :placeholder="t('admin.accounts.notesPlaceholder')"
      ></textarea>
    </div>
  </template>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import AccountAuthTypePicker from './AccountAuthTypePicker.vue'
import type { CreateAccountPlatformContext } from '../../accountEditorContext'

const props = withDefaults(defineProps<{
  context: CreateAccountPlatformContext
  section?: 'all' | 'auth' | 'name' | 'platform' | 'notes'
}>(), { section: 'all' })

const { VERTEX_LOCATION_OPTIONS, accountCategory, addAntigravityModelMapping, addAntigravityPresetMapping, antigravityAccountType, antigravityModelMappings, antigravityPresetMappings, antigravityProjectId, form, geminiAIStudioOAuthEnabled, geminiHelpLinks, geminiOAuthType, geminiTierAIStudio, geminiTierGcp, geminiTierGoogleOne, getAntigravityModelMappingKey, handleSelectGeminiOAuthType, handleVertexServiceAccountDrop, handleVertexServiceAccountFile, isGrokSSOInputMethod, isValidWildcardPattern, removeAntigravityModelMapping, showAdvancedOAuth, showGeminiHelpDialog, t, upstreamApiKey, upstreamBaseUrl, vertexClientEmail, vertexLocation, vertexProjectId, vertexServiceAccountDragActive, vertexServiceAccountFileInput } = props.context

const showAuth = computed(() => props.section === 'all' || props.section === 'auth')
const showName = computed(() => props.section === 'all' || props.section === 'name')
const showPlatform = computed(() => props.section === 'all' || props.section === 'platform')
const showNotes = computed(() => props.section === 'all' || props.section === 'notes')

const showUpstreamApiKey = ref(false)
const antigravityModelsExpanded = ref(false)

const authType = computed<CreateAccountPlatformContext['accountCategory']['value']>({
  get: () => form.platform === 'antigravity' ? (antigravityAccountType.value === 'upstream' ? 'apikey' : 'oauth-based') : accountCategory.value,
  set: value => {
    if (form.platform === 'antigravity') antigravityAccountType.value = value === 'apikey' ? 'upstream' : 'oauth'
    else accountCategory.value = value
  },
})
</script>
