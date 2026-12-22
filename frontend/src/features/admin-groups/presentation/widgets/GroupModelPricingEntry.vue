<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import Select from "@/common/widgets/forms/Select.vue";
import Icon from "@/common/widgets/icons/Icon.vue";
import type { BillingMode } from "@/core/constants/channel";
import type { GroupPlatform } from "@/types/group";
import {
  GROUP_REASONING_EFFORT_BILLING_KEYS,
  type GroupPricingFormEntry,
} from "../groupsModelPricing";
import GroupModelTagInput from "./GroupModelTagInput.vue";

type GroupPricingPriceField =
  | "input_price"
  | "output_price"
  | "cache_write_price"
  | "cache_write_1h_price"
  | "cache_write_12h_price"
  | "cache_read_price"
  | "image_input_price"
  | "image_output_price"
  | "per_request_price"
  | "fast_multiplier"
  | "flex_multiplier"
  | "ultrafast_multiplier";

const props = defineProps<{
  entry: GroupPricingFormEntry;
  platform: GroupPlatform;
}>();

const emit = defineEmits<{
  update: [entry: GroupPricingFormEntry];
  remove: [];
  "update:models": [models: string[]];
}>();

const { t } = useI18n();
const $t = (key: string): string => t(key);
const collapsed = ref(props.entry.models.length > 0);
const billingModeOptions = computed(() => [
  { value: "token", label: $t("admin.channels.billingMode.token") },
  { value: "per_request", label: $t("admin.channels.billingMode.perRequest") },
  { value: "image", label: $t("admin.channels.billingMode.image") },
  { value: "video", label: $t("admin.channels.billingMode.video") },
]);
const billingModeLabel = computed(
  () =>
    billingModeOptions.value.find(
      (option) => option.value === props.entry.billing_mode,
    )?.label || props.entry.billing_mode,
);
// 按秒配置必须覆盖所有开放档位，原生 Seedance 也可直接使用内置 token 定价。
const showMultimodalVideoPriceHint = computed(
  () => props.platform === "multimodal" && props.entry.billing_mode === "video",
);
// multimodal 逐模型定价没有“默认价”：图片只认 1K/2K/4K、视频只认分辨率档位，
// 缺档位直接报错。这里不展示也不提交条目级默认价，避免又变成隐式兜底。
const showDefaultPriceInput = computed(() => props.platform !== "multimodal");
const isMultimodalVideoRequestTier = computed(
  () => props.platform === "multimodal" && props.entry.billing_mode === "per_request",
);
const tierLabelIsResolution = computed(
  () =>
    props.entry.billing_mode === "image" ||
    props.entry.billing_mode === "video" ||
    isMultimodalVideoRequestTier.value,
);
const videoResolutionTiers = ["480p", "720p", "1080p", "4k"];
const tokenPriceFields: Array<{
  key: GroupPricingPriceField;
  label: string;
  placeholder?: string;
}> = [
  { key: "input_price", label: "inputPrice" },
  { key: "output_price", label: "outputPrice" },
  { key: "cache_write_price", label: "cacheWritePrice" },
  {
    key: "cache_write_1h_price",
    label: "cacheWrite1hPrice",
    placeholder: "cacheWrite1hPricePlaceholder",
  },
  {
    key: "cache_write_12h_price",
    label: "cacheWrite12hPrice",
    placeholder: "cacheWrite12hPricePlaceholder",
  },
  { key: "cache_read_price", label: "cacheReadPrice" },
  { key: "image_input_price", label: "imageInputPrice" },
  { key: "image_output_price", label: "imageTokenPrice" },
];
const tierMultiplierFields: Array<{
  key: "fast_multiplier" | "flex_multiplier" | "ultrafast_multiplier";
  label: string;
}> = [
  { key: "fast_multiplier", label: "fastMultiplier" },
  { key: "flex_multiplier", label: "flexMultiplier" },
  { key: "ultrafast_multiplier", label: "ultrafastMultiplier" },
];

const updateField = (
  field: GroupPricingPriceField,
  value: string | BillingMode,
) => {
  emit("update", {
    ...props.entry,
    [field]: value === "" ? null : value,
  });
};

const updateReasoningMultiplier = (effort: string, value: string) => {
  const next = { ...(props.entry.reasoning_effort_multipliers || {}) };
  if (value === "") delete next[effort];
  else next[effort] = value;
  emit("update", {
    ...props.entry,
    reasoning_effort_multipliers: Object.keys(next).length > 0 ? next : null,
  });
};

const changeBillingMode = (mode: BillingMode) => {
  emit("update", { ...props.entry, billing_mode: mode, intervals: [] });
};

const addTierWithLabel = (label: string) => {
  const intervals = [...props.entry.intervals];
  if (intervals.some((interval) => interval.tier_label === label)) return;
  intervals.push({
    min_tokens: 0,
    max_tokens: null,
    tier_label: label,
    input_price: null,
    output_price: null,
    cache_write_price: null,
    cache_read_price: null,
    per_request_price: null,
    sort_order: intervals.length,
  });
  emit("update", { ...props.entry, intervals });
};

const addTier = () => {
  const intervals = [...props.entry.intervals];
  const labels =
    props.entry.billing_mode === "video" || isMultimodalVideoRequestTier.value
      ? videoResolutionTiers
      : props.entry.billing_mode === "image"
        ? props.platform === "multimodal"
          ? ["1K", "2K", "4K"]
          : ["1K", "2K", "4K", "8K", "HD"]
        : ["realtime", "tts", "stt"];
  intervals.push({
    min_tokens: 0,
    max_tokens: null,
    tier_label: labels[intervals.length] || "",
    input_price: null,
    output_price: null,
    cache_write_price: null,
    cache_read_price: null,
    per_request_price: null,
    sort_order: intervals.length,
  });
  emit("update", { ...props.entry, intervals });
};

const updateTier = (
  index: number,
  field: "tier_label" | "per_request_price",
  value: string,
) => {
  const intervals = [...props.entry.intervals];
  intervals[index] = {
    ...intervals[index],
    [field]: value === "" ? null : value,
  };
  emit("update", { ...props.entry, intervals });
};

const removeTier = (index: number) => {
  const intervals = [...props.entry.intervals];
  intervals.splice(index, 1);
  emit("update", {
    ...props.entry,
    intervals: intervals.map((interval, sortOrder) => ({
      ...interval,
      sort_order: sortOrder,
    })),
  });
};
</script>

<template>
  <div class="rounded border border-gray-200 bg-gray-50 p-3 dark:border-dark-600 dark:bg-dark-800">
    <div class="flex items-center gap-2">
      <button
        type="button"
        class="rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-700 dark:hover:bg-dark-700 dark:hover:text-gray-200"
        :title="collapsed ? $t('common.expand') : $t('common.collapse')"
        @click="collapsed = !collapsed"
      >
        <Icon :name="collapsed ? 'chevronRight' : 'chevronDown'" size="sm" />
      </button>
      <div class="min-w-0 flex-1">
        <div v-if="collapsed" class="flex items-center gap-2">
          <span class="min-w-0 flex-1 truncate text-sm text-gray-700 dark:text-gray-300">
            {{ entry.models.join(", ") || $t("admin.channels.form.noModels") }}
          </span>
          <span class="rounded bg-primary-100 px-2 py-0.5 text-xs font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300">
            {{ billingModeLabel }}
          </span>
        </div>
        <span v-else class="text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ $t("admin.channels.form.pricingEntry") }}
        </span>
      </div>
      <button
        type="button"
        class="rounded p-1 text-gray-400 hover:bg-red-50 hover:text-red-500 dark:hover:bg-red-950/30"
        :title="$t('common.delete')"
        @click="emit('remove')"
      >
        <Icon name="trash" size="sm" />
      </button>
    </div>

    <div v-if="!collapsed" class="mt-3 space-y-3">
      <div class="grid gap-3 md:grid-cols-[minmax(0,1fr)_10rem]">
        <div>
          <label class="input-label">
            {{ $t("admin.channels.form.models") }}
          </label>
          <GroupModelTagInput
            :models="entry.models"
            :platform="platform"
            :placeholder="$t('admin.channels.form.modelsPlaceholder')"
            @update:models="emit('update:models', $event)"
          />
        </div>
        <div>
          <label class="input-label">
            {{ $t("admin.channels.form.billingMode") }}
          </label>
          <Select
            :model-value="entry.billing_mode"
            :options="billingModeOptions"
            @update:model-value="changeBillingMode($event as BillingMode)"
          />
        </div>
      </div>

      <div v-if="entry.billing_mode === 'token'" class="space-y-3">
        <p v-if="platform === 'multimodal' && entry.models.some(id => id.toLowerCase().includes('seedance'))" class="input-hint">
          {{ $t("admin.channels.form.seedanceTokenHint") }}
        </p>
        <div>
          <div class="mb-1 flex items-center gap-2">
            <span class="text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ $t("admin.channels.form.defaultPrices") }}
            </span>
            <span class="text-xs text-gray-400">$/MTok</span>
          </div>
          <div class="grid grid-cols-2 gap-2 lg:grid-cols-4">
            <label v-for="field in tokenPriceFields" :key="field.key" class="text-xs text-gray-400">
              {{ $t(`admin.channels.form.${field.label}`) }}
              <input
                :value="entry[field.key]"
                type="number"
                min="0"
                step="any"
                class="input mt-1 text-sm"
                :placeholder="$t(`admin.channels.form.${field.placeholder || 'pricePlaceholder'}`)"
                @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
              />
            </label>
          </div>
          <label class="mt-2.5 flex items-start gap-2 text-xs text-gray-500 dark:text-gray-400">
            <input
              type="checkbox"
              class="mt-0.5 h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
              :checked="entry.inherit_catalog_image_prices === true"
              @change="
                emit('update', {
                  ...entry,
                  inherit_catalog_image_prices: ($event.target as HTMLInputElement).checked,
                })
              "
            />
            <span>
              {{ $t("admin.channels.form.inheritCatalogImagePrices") }}
              <span class="block text-gray-400">
                {{ $t("admin.channels.form.inheritCatalogImagePricesHint") }}
              </span>
            </span>
          </label>
        </div>

        <div class="border-t border-gray-200 pt-3 dark:border-dark-600 space-y-2.5">
          <div class="text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ $t("admin.channels.form.multipliersSection") }}
          </div>
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
            <label v-for="field in tierMultiplierFields" :key="field.key" class="text-xs text-gray-400">
              {{ $t(`admin.channels.form.${field.label}`) }}
              <input
                :value="entry[field.key]"
                type="number"
                min="0"
                step="any"
                class="input mt-1 text-sm"
                :placeholder="$t('admin.channels.form.tierMultiplierPlaceholder')"
                @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
              />
            </label>
          </div>
          <div>
            <div class="text-xs text-gray-400">
              {{ $t("admin.channels.form.reasoningEffortMultipliers") }}
            </div>
            <p class="text-xs text-gray-400">
              {{ $t("admin.channels.form.reasoningEffortMultipliersHint") }}
            </p>
            <div class="mt-1 grid grid-cols-3 gap-2 sm:grid-cols-6">
              <label
                v-for="effort in GROUP_REASONING_EFFORT_BILLING_KEYS"
                :key="effort"
                class="text-xs text-gray-400"
              >
                {{ effort }}
                <input
                  :value="entry.reasoning_effort_multipliers?.[effort] ?? ''"
                  type="number"
                  min="0"
                  step="any"
                  class="input mt-0.5 text-sm"
                  placeholder="1"
                  @input="updateReasoningMultiplier(effort, ($event.target as HTMLInputElement).value)"
                />
              </label>
            </div>
          </div>
        </div>
      </div>

      <div v-else>
        <label v-if="showDefaultPriceInput" class="block max-w-64 text-xs text-gray-400">
          {{
            $t(
              entry.billing_mode === 'video'
                ? 'admin.channels.form.defaultVideoPrice'
                : entry.billing_mode === 'image'
                  ? 'admin.channels.form.defaultImagePrice'
                  : 'admin.channels.form.defaultPerRequestPrice',
            )
          }}
          <input
            :value="entry.per_request_price"
            type="number"
            min="0"
            step="any"
            class="input mt-1 text-sm"
            :placeholder="$t('admin.channels.form.pricePlaceholder')"
            @input="updateField('per_request_price', ($event.target as HTMLInputElement).value)"
          />
        </label>
        <div class="mt-3 flex items-center justify-between gap-3">
          <span class="text-xs font-medium text-gray-500 dark:text-gray-400">
            {{
              $t(
                entry.billing_mode === 'video'
                  ? 'admin.channels.form.videoTiers'
                  : isMultimodalVideoRequestTier
                    ? 'admin.channels.form.multimodalVideoRequestTiers'
                    : entry.billing_mode === 'image'
                      ? 'admin.channels.form.imageTiers'
                      : 'admin.channels.form.requestTiers',
              )
            }}
          </span>
          <button
            type="button"
            class="inline-flex items-center gap-1 text-xs text-primary-600 hover:text-primary-700"
            @click="addTier"
          >
            <Icon name="plus" size="xs" />
            {{ $t("admin.channels.form.addTier") }}
          </button>
        </div>
        <div v-if="entry.intervals.length" class="mt-2 space-y-2">
          <div
            v-for="(interval, index) in entry.intervals"
            :key="index"
            class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_2rem] items-end gap-2 rounded border border-gray-200 bg-white p-2 dark:border-dark-600 dark:bg-dark-700"
          >
            <label class="text-xs text-gray-400">
              {{
                $t(
                  tierLabelIsResolution
                    ? 'admin.channels.form.resolution'
                    : 'admin.channels.form.tierLabel',
                )
              }}
              <input
                :value="interval.tier_label"
                type="text"
                class="input mt-1 text-sm"
                @input="updateTier(index, 'tier_label', ($event.target as HTMLInputElement).value)"
              />
            </label>
            <label class="text-xs text-gray-400">
              {{
                $t(
                  entry.billing_mode === 'video'
                    ? 'admin.channels.form.perSecondPrice'
                    : 'admin.channels.form.perRequestPrice',
                )
              }}
              ($)
              <input
                :value="interval.per_request_price"
                type="number"
                min="0"
                step="any"
                class="input mt-1 text-sm"
                @input="updateTier(index, 'per_request_price', ($event.target as HTMLInputElement).value)"
              />
            </label>
            <button
              type="button"
              class="mb-1 rounded p-1 text-gray-400 hover:text-red-500"
              :title="$t('common.delete')"
              @click="removeTier(index)"
            >
              <Icon name="x" size="sm" />
            </button>
          </div>
        </div>
        <div
          v-if="entry.billing_mode === 'video' || isMultimodalVideoRequestTier"
          class="mt-2 flex flex-wrap items-center gap-1.5"
        >
          <button
            v-for="label in videoResolutionTiers"
            :key="label"
            type="button"
            class="rounded border border-gray-300 px-2 py-0.5 text-xs text-gray-500 hover:border-primary-400 hover:text-primary-600 dark:border-dark-500 dark:text-gray-400"
            @click="addTierWithLabel(label)"
          >
            + {{ label }}
          </button>
        </div>
        <p
          v-if="showMultimodalVideoPriceHint"
          class="mt-3 rounded-lg border border-amber-300 bg-amber-50 px-3 py-2 text-xs text-amber-800 dark:border-amber-700 dark:bg-amber-900/30 dark:text-amber-200"
        >
          {{ $t("admin.channels.form.multimodalVideoPriceHint") }}
        </p>
      </div>
    </div>
  </div>
</template>
