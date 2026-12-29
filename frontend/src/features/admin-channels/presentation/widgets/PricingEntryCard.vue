<template>
  <div class="rounded-lg border border-gray-200 bg-gray-50 p-3 dark:border-dark-600 dark:bg-dark-800">
    <!-- Collapsed summary header (clickable) -->
    <div
      class="flex cursor-pointer select-none items-center gap-2"
      @click="collapsed = !collapsed"
    >
      <Icon
        :name="collapsed ? 'chevronRight' : 'chevronDown'"
        size="sm"
        :stroke-width="2"
        class="flex-shrink-0 text-gray-400 transition-transform duration-200"
      />

      <!-- Summary: model tags + billing badge -->
      <div v-if="collapsed" class="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
        <!-- Compact model tags (show first 3) -->
        <div class="flex min-w-0 flex-1 flex-wrap items-center gap-1">
          <span
            v-for="(m, i) in entry.models.slice(0, 3)"
            :key="i"
            class="inline-flex max-w-full break-all rounded px-1.5 py-0.5 text-xs"
            :class="getPlatformTagClass(props.platform || '')"
          >
            {{ m }}
          </span>
          <span
            v-if="entry.models.length > 3"
            class="whitespace-nowrap text-xs text-gray-400"
          >
            +{{ entry.models.length - 3 }}
          </span>
          <span
            v-if="entry.models.length === 0"
            class="text-xs italic text-gray-400"
          >
            {{ t('admin.channels.form.noModels') }}
          </span>
        </div>

        <!-- Billing mode badge -->
        <span
          class="flex-shrink-0 rounded-full bg-primary-100 px-2 py-0.5 text-xs font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
        >
          {{ billingModeLabel }}
        </span>
      </div>

      <!-- Expanded: show the label "Pricing Entry" or similar -->
      <div v-else class="flex-1 text-xs font-medium text-gray-500 dark:text-gray-400">
        {{ t('admin.channels.form.pricingEntry') }}
      </div>

      <!-- Remove button (always visible, stop propagation) -->
      <button
        type="button"
        :aria-label="t('common.delete')"
        @click.stop="emit('remove')"
        class="flex-shrink-0 rounded p-1 text-gray-400 hover:text-red-500"
      >
        <Icon name="trash" size="sm" />
      </button>
    </div>

    <!-- Expandable content with transition -->
    <div
      v-if="!deferFields || !collapsed"
      class="collapsible-content"
      :class="{ 'collapsible-content--collapsed': collapsed }"
    >
      <div class="collapsible-inner">
        <!-- Header: Models + Billing Mode -->
        <div class="mt-3 flex flex-col items-stretch gap-2 sm:flex-row sm:items-start">
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <label class="text-xs font-medium text-gray-500 dark:text-gray-400">
                {{ t('admin.channels.form.models') }} <span class="text-red-500">*</span>
              </label>
              <button v-if="allowPick" type="button" data-testid="pick-channel-models"
                class="text-xs font-medium text-primary-700 dark:text-primary-400" @click="emit('pick')">
                {{ t('admin.channels.pricingSync.pick') }}
              </button>
            </div>
            <ModelTagInput
              :models="entry.models"
              :platform="props.platform"
              @update:models="onModelsUpdate($event)"
              :placeholder="t('admin.channels.form.modelsPlaceholder')"
              class="mt-1"
            />
          </div>
          <div class="w-40">
            <label class="text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.channels.form.billingMode') }}
            </label>
            <Select
              :modelValue="entry.billing_mode"
              @update:modelValue="emit('update', { ...entry, billing_mode: $event as BillingMode, intervals: [], time_pricing: { ...timePricingValue, periods: [] } })"
              :options="billingModeOptions"
              class="mt-1"
            />
          </div>
        </div>

        <!-- Token mode -->
        <div v-if="entry.billing_mode === 'token'">
          <p v-if="platform === 'multimodal' && entry.models.some(id => id.toLowerCase().includes('seedance'))" class="input-hint mt-3">
            {{ t('admin.channels.form.seedanceTokenHint') }}
          </p>
          <!-- Default prices (fallback when no interval matches) -->
          <label class="mt-3 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ t('admin.channels.form.defaultPrices') }}
            <span class="ml-1 font-normal text-gray-400">$/MTok</span>
          </label>
          <div class="pricing-default-grid mt-1 grid items-end gap-2">
            <div>
              <label class="text-xs text-gray-400">{{ t('admin.channels.form.inputPrice') }}</label>
              <input :value="entry.input_price" @input="emitField('input_price', ($event.target as HTMLInputElement).value)"
                type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
            </div>
            <div>
              <label class="text-xs text-gray-400">{{ t('admin.channels.form.outputPrice') }}</label>
              <input :value="entry.output_price" @input="emitField('output_price', ($event.target as HTMLInputElement).value)"
                type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
            </div>
            <div>
              <label class="text-xs text-gray-400">{{ t('admin.channels.form.cacheWritePrice') }}</label>
              <input :value="entry.cache_write_price" @input="emitField('cache_write_price', ($event.target as HTMLInputElement).value)"
                type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
            </div>
            <div>
              <label class="text-xs text-gray-400">{{ t('admin.channels.form.cacheWrite1hPrice') }}</label>
              <input :value="entry.cache_write_1h_price" @input="emitField('cache_write_1h_price', ($event.target as HTMLInputElement).value)"
                type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.cacheWrite1hPricePlaceholder')" data-testid="pricing-cache_write_1h_price" />
            </div>
            <div>
              <label class="text-xs text-gray-400">{{ t('admin.channels.form.cacheWrite12hPrice') }}</label>
              <input :value="entry.cache_write_12h_price" @input="emitField('cache_write_12h_price', ($event.target as HTMLInputElement).value)"
                type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.cacheWrite12hPricePlaceholder')" data-testid="pricing-cache_write_12h_price" />
            </div>
            <div>
              <label class="text-xs text-gray-400">{{ t('admin.channels.form.cacheReadPrice') }}</label>
              <input :value="entry.cache_read_price" @input="emitField('cache_read_price', ($event.target as HTMLInputElement).value)"
                type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
            </div>
            <div>
              <label class="text-xs text-gray-400">{{ t('admin.channels.form.imageInputPrice') }}</label>
              <input :value="entry.image_input_price" @input="emitField('image_input_price', ($event.target as HTMLInputElement).value)"
                type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
            </div>
            <div>
              <label class="text-xs text-gray-400">{{ t('admin.channels.form.imageTokenPrice') }}</label>
              <input :value="entry.image_output_price" @input="emitField('image_output_price', ($event.target as HTMLInputElement).value)"
                type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
            </div>
            <label class="col-span-full flex items-start gap-2 text-xs text-gray-500 dark:text-gray-400">
              <input type="checkbox" class="mt-0.5 h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700" :checked="entry.inherit_catalog_image_prices === true"
                @change="emit('update', { ...entry, inherit_catalog_image_prices: ($event.target as HTMLInputElement).checked })"
                data-testid="pricing-inherit_catalog_image_prices" />
              <span>
                {{ t('admin.channels.form.inheritCatalogImagePrices') }}
                <span class="block text-gray-400">{{ t('admin.channels.form.inheritCatalogImagePricesHint') }}</span>
              </span>
            </label>
          </div>

          <!-- Multipliers (×) -->
          <div
            v-if="props.enableTierMultipliers"
            class="mt-3 space-y-2.5 border-t border-gray-200 pt-3 dark:border-dark-600"
          >
            <label class="block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.channels.form.multipliersSection') }}
            </label>
            <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <div>
                <label class="text-xs text-gray-400">{{ t('admin.channels.form.fastMultiplier') }}</label>
                <input :value="entry.fast_multiplier" @input="emitField('fast_multiplier', ($event.target as HTMLInputElement).value)"
                  type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.tierMultiplierPlaceholder')" data-testid="pricing-fast_multiplier" />
              </div>
              <div>
                <label class="text-xs text-gray-400">{{ t('admin.channels.form.flexMultiplier') }}</label>
                <input :value="entry.flex_multiplier" @input="emitField('flex_multiplier', ($event.target as HTMLInputElement).value)"
                  type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.tierMultiplierPlaceholder')" data-testid="pricing-flex_multiplier" />
              </div>
              <div>
                <label class="text-xs text-gray-400">{{ t('admin.channels.form.ultrafastMultiplier') }}</label>
                <input :value="entry.ultrafast_multiplier" @input="emitField('ultrafast_multiplier', ($event.target as HTMLInputElement).value)"
                  type="number" step="any" min="0" class="input mt-0.5 text-sm" :placeholder="t('admin.channels.form.tierMultiplierPlaceholder')" data-testid="pricing-ultrafast_multiplier" />
              </div>
            </div>
            <div data-testid="pricing-reasoning-effort-multipliers">
              <label class="text-xs text-gray-400">{{ t('admin.channels.form.reasoningEffortMultipliers') }}</label>
              <p class="text-xs text-gray-400">{{ t('admin.channels.form.reasoningEffortMultipliersHint') }}</p>
              <div class="mt-0.5 grid grid-cols-4 gap-2 sm:grid-cols-6">
                <div v-for="effort in REASONING_EFFORT_BILLING_KEYS" :key="effort">
                  <label class="text-xs text-gray-400">{{ effort }}</label>
                  <input :value="entry.reasoning_effort_multipliers?.[effort] ?? ''" @input="emitReasoningMultiplier(effort, ($event.target as HTMLInputElement).value)"
                    type="number" step="any" min="0" class="input mt-0.5 text-sm" placeholder="1" :data-testid="`pricing-reasoning-${effort}`" />
                </div>
              </div>
            </div>
          </div>

          <!-- Token intervals -->
          <div class="mt-3">
            <div class="flex items-center justify-between">
              <label class="text-xs font-medium text-gray-500 dark:text-gray-400">
                {{ t('admin.channels.form.intervals') }}
                <span class="ml-1 font-normal text-gray-400">(min, max]</span>
              </label>
              <button type="button" @click="addInterval" class="text-xs text-primary-600 hover:text-primary-700">
                + {{ t('admin.channels.form.addInterval') }}
              </button>
            </div>
            <div v-if="entry.intervals && entry.intervals.length > 0" class="mt-2 space-y-2">
              <IntervalRow
                v-for="(iv, idx) in entry.intervals"
                :key="idx"
                :interval="iv"
                :mode="entry.billing_mode"
                @update="updateInterval(idx, $event)"
                @remove="removeInterval(idx)"
              />
            </div>
          </div>

          <TimePricingSection
            v-if="props.enableTimePricing"
            :model-value="timePricingValue"
            @update:model-value="emit('update', { ...entry, time_pricing: $event })"
          />
        </div>

        <!-- Per-request mode -->
        <div v-else-if="entry.billing_mode === 'per_request'">
          <!-- Default per-request price -->
          <label class="mt-3 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ t('admin.channels.form.defaultPerRequestPrice') }}
            <span class="ml-1 font-normal text-gray-400">$</span>
          </label>
          <div class="mt-1 w-48">
            <input :value="entry.per_request_price" @input="emitField('per_request_price', ($event.target as HTMLInputElement).value)"
              type="number" step="any" min="0" class="input text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
          </div>

          <!-- Tiers -->
          <div class="mt-3 flex items-center justify-between">
            <label class="text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.channels.form.requestTiers') }}
            </label>
            <button type="button" @click="addInterval" class="text-xs text-primary-600 hover:text-primary-700">
              + {{ t('admin.channels.form.addTier') }}
            </button>
          </div>
          <div v-if="entry.intervals && entry.intervals.length > 0" class="mt-2 space-y-2">
            <IntervalRow
              v-for="(iv, idx) in entry.intervals"
              :key="idx"
              :interval="iv"
              :mode="entry.billing_mode"
              @update="updateInterval(idx, $event)"
              @remove="removeInterval(idx)"
            />
          </div>
          <div v-else class="mt-2 rounded border border-dashed border-gray-300 p-3 text-center text-xs text-gray-400 dark:border-dark-500">
            {{ t('admin.channels.form.noTiersYet') }}
          </div>
          <div v-if="platform === 'multimodal'" class="mt-2 flex flex-wrap items-center gap-1.5">
            <button v-for="label in videoResolutionTiers" :key="label" type="button"
              @click="addTierWithLabel(label)"
              class="rounded border border-gray-300 px-2 py-0.5 text-xs text-gray-500 hover:border-primary-400 hover:text-primary-600 dark:border-dark-500 dark:text-gray-400">
              + {{ label }}
            </button>
          </div>
        </div>

        <div v-else-if="entry.billing_mode === 'image' || entry.billing_mode === 'video'">
          <label class="mt-3 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ entry.billing_mode === 'video' ? t('admin.channels.form.defaultVideoPrice') : t('admin.channels.form.defaultImagePrice') }}
            <span class="ml-1 font-normal text-gray-400">{{ entry.billing_mode === 'video' ? '$/s' : '$' }}</span>
          </label>
          <div class="mt-1 w-48">
            <input :value="entry.per_request_price" @input="emitField('per_request_price', ($event.target as HTMLInputElement).value)"
              type="number" step="any" min="0" class="input text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
          </div>

          <div class="mt-3 flex items-center justify-between">
            <label class="text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ entry.billing_mode === 'video' ? t('admin.channels.form.videoTiers') : t('admin.channels.form.imageTiers') }}
            </label>
            <button type="button" @click="addResolutionTier" class="text-xs text-primary-600 hover:text-primary-700">
              + {{ t('admin.channels.form.addTier') }}
            </button>
          </div>
          <div v-if="entry.intervals && entry.intervals.length > 0" class="mt-2 space-y-2">
            <IntervalRow
              v-for="(iv, idx) in entry.intervals"
              :key="idx"
              :interval="iv"
              :mode="entry.billing_mode"
              @update="updateInterval(idx, $event)"
              @remove="removeInterval(idx)"
            />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, toRaw } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/common/widgets/forms/Select.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import IntervalRow from './IntervalRow.vue'
import ModelTagInput from './ModelTagInput.vue'
import TimePricingSection from './TimePricingSection.vue'
import type { PricingFormEntry, IntervalFormEntry } from '../adminChannelSignals'
import { perTokenToMTok, getPlatformTagClass } from '../adminChannelSignals'
import { REASONING_EFFORT_BILLING_KEYS } from '../channelFormCodec'
import type { BillingMode } from '@/features/admin-channels/data/datasources/adminChannelsDatasource'
import channelsAPI from '@/features/admin-channels/data/datasources/adminChannelsDatasource'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  entry: PricingFormEntry
  platform?: string
  enableTimePricing?: boolean
  enableTierMultipliers?: boolean
  allowPick?: boolean
  deferFields?: boolean
}>(), { enableTimePricing: false, enableTierMultipliers: true })

const emit = defineEmits<{
  update: [entry: PricingFormEntry]
  remove: []
  pick: []
}>()

// Collapse state: entries with existing models default to collapsed
const collapsed = ref(props.entry.models.length > 0)

const billingModeOptions = computed(() => [
  { value: 'token', label: t('admin.channels.billingMode.token') },
  { value: 'per_request', label: t('admin.channels.billingMode.perRequest') },
  { value: 'image', label: t('admin.channels.billingMode.image') },
  { value: 'video', label: t('admin.channels.billingMode.video') }
])

const billingModeLabel = computed(() => {
  const opt = billingModeOptions.value.find(o => o.value === props.entry.billing_mode)
  return opt ? opt.label : props.entry.billing_mode
})

const timePricingValue = computed(() => props.entry.time_pricing || { timezone: 'Asia/Shanghai', periods: [] })

function emitField(field: keyof PricingFormEntry, value: string) {
  emit('update', { ...props.entry, [field]: value === '' ? null : value })
}

function emitReasoningMultiplier(effort: string, value: string) {
  const next = { ...(props.entry.reasoning_effort_multipliers || {}) }
  if (value === '') delete next[effort]
  else next[effort] = value
  emit('update', { ...props.entry, reasoning_effort_multipliers: Object.keys(next).length > 0 ? next : null })
}

function addInterval() {
  const intervals = [...(props.entry.intervals || [])]
  intervals.push({
    min_tokens: 0, max_tokens: null, tier_label: '',
    input_price: null, output_price: null, cache_write_price: null, cache_write_1h_price: null, cache_write_12h_price: null,
    cache_read_price: null, per_request_price: null,
    sort_order: intervals.length
  })
  emit('update', { ...props.entry, intervals })
}

function addResolutionTier() {
  const intervals = [...(props.entry.intervals || [])]
  const labels = props.entry.billing_mode === 'video' ? videoResolutionTiers : ['1K', '2K', '4K', '8K', 'HD']
  intervals.push({
    min_tokens: 0, max_tokens: null, tier_label: labels.find(label => !intervals.some(iv => iv.tier_label === label)) || '',
    input_price: null, output_price: null, cache_write_price: null, cache_write_1h_price: null, cache_write_12h_price: null,
    cache_read_price: null, per_request_price: null,
    sort_order: intervals.length
  })
  emit('update', { ...props.entry, intervals })
}

const videoResolutionTiers = ['480p', '720p', '1080p', '4k']

function addTierWithLabel(label: string) {
  const intervals = [...(props.entry.intervals || [])]
  if (intervals.some(iv => iv.tier_label === label)) return
  intervals.push({
    min_tokens: 0, max_tokens: null, tier_label: label,
    input_price: null, output_price: null, cache_write_price: null, cache_write_1h_price: null, cache_write_12h_price: null,
    cache_read_price: null, per_request_price: null,
    sort_order: intervals.length
  })
  emit('update', { ...props.entry, intervals })
}

function updateInterval(idx: number, updated: IntervalFormEntry) {
  const intervals = [...(props.entry.intervals || [])]
  intervals[idx] = updated
  emit('update', { ...props.entry, intervals })
}

function removeInterval(idx: number) {
  const intervals = [...(props.entry.intervals || [])]
  intervals.splice(idx, 1)
  emit('update', { ...props.entry, intervals })
}

async function onModelsUpdate(newModels: string[]) {
  const previous = props.entry
  const draft = { ...previous, models: newModels }
  emit('update', draft)

  if (previous.billing_mode !== 'token' || previous.models.length || newModels.length !== 1) return
  const prices = [
    previous.input_price,
    previous.output_price,
    previous.cache_write_price,
    previous.cache_write_1h_price,
    previous.cache_write_12h_price,
    previous.cache_read_price,
    previous.image_input_price,
    previous.image_output_price,
  ]
  if (prices.some(price => price != null && price !== '')) return

  try {
    const result = await channelsAPI.getModelDefaultPricing(newModels[0])
    // The parent replaces the entry on every edit. Apply only to the draft that requested these prices.
    if (!result.found || result.video_reference_resolution || toRaw(props.entry) !== draft) return
    emit('update', {
      ...draft,
      input_price: perTokenToMTok(result.input_price ?? null),
      output_price: perTokenToMTok(result.output_price ?? null),
      cache_write_price: perTokenToMTok(result.cache_write_price ?? null),
      cache_write_1h_price: perTokenToMTok(result.cache_write_1h_price ?? null),
      cache_write_12h_price: perTokenToMTok(result.cache_write_12h_price ?? null),
      cache_read_price: perTokenToMTok(result.cache_read_price ?? null),
      image_input_price: perTokenToMTok(result.image_input_price ?? null),
      image_output_price: perTokenToMTok(result.image_output_price ?? null),
    })
  } catch {
    // 查询失败不影响用户操作
  }
}
</script>

<style scoped>
.pricing-default-grid {
  grid-template-columns: repeat(auto-fit, minmax(8rem, 1fr));
}

.collapsible-content {
  display: grid;
  grid-template-rows: 1fr;
  transition: grid-template-rows 0.25s ease;
}

.collapsible-content--collapsed {
  grid-template-rows: 0fr;
}

.collapsible-inner {
  overflow: hidden;
}
</style>
