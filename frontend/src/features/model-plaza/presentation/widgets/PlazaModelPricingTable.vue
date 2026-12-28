<template>
  <div class="plaza-pricing-table" :style="accentStyle">
    <!-- Mobile compact two-line card layout (< 640px) -->
    <div v-if="isMobileViewport" class="divide-y divide-gray-100 dark:divide-dark-800" data-testid="plaza-mobile-pricing-cards">
      <div
        v-for="m in sortedModels"
        :key="`card-${m.platform}:${m.name}`"
        class="space-y-1.5 px-4 py-3"
      >
        <div class="flex items-start justify-between gap-2">
          <div class="flex min-w-0 flex-wrap items-center gap-1.5">
            <span class="break-all font-mono text-xs font-semibold text-gray-900 dark:text-white">{{ m.name }}</span>
            <button
              type="button"
              class="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded text-gray-400 hover:bg-gray-100 hover:text-primary-600 dark:text-dark-400 dark:hover:bg-dark-700"
              :title="t('modelPlaza.table.copyModelId', { model: m.name })"
              :aria-label="t('modelPlaza.table.copyModelId', { model: m.name })"
              @click="copyToClipboard(m.name)"
            >
              <Icon name="copy" size="xs" aria-hidden="true" />
            </button>
            <span
              v-if="supportsVideo(m) || billingMode(m) !== BILLING_MODE_TOKEN"
              class="rounded bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-500 dark:bg-dark-700 dark:text-dark-300"
            >
              {{ billingModeLabel(m) }}
            </span>
            <PlazaHealthBadge
              v-if="modelHealth(m)"
              :status="modelHealth(m)!.status"
              size="sm"
              :success-rate="modelHealth(m)!.success_rate"
              :p50-ttft-ms="modelHealth(m)!.p50_ttft_ms"
              :avg-duration-ms="modelHealth(m)!.avg_duration_ms"
              clickable
              @click="openHealth(m)"
            />
          </div>
          <span class="shrink-0 font-mono text-xs font-bold text-primary-600 dark:text-primary-400">
            {{ usesIndependentMediaRate(m) ? requestRate(m) : rowEffectiveTokenRate(m) }}x
          </span>
        </div>

        <div
          v-if="rowPeakSchedule(m).summaryText"
          class="flex flex-wrap items-center gap-1.5 text-[10px]"
        >
          <span
            class="max-w-full truncate rounded bg-amber-50 px-1.5 py-0.5 font-mono font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
            :title="rowPeakSchedule(m).summaryText"
          >
            {{ rowPeakSchedule(m).summaryText }}
          </span>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
          <span v-if="supportsVideo(m) && !m.pricing" class="text-gray-500 dark:text-dark-300">{{ t('modelPlaza.detail.noQuote') }}</span>
          <div v-else-if="billingMode(m) === BILLING_MODE_TOKEN" class="flex flex-col gap-1 font-mono tabular-nums text-gray-800 dark:text-gray-100">
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span>
                <span class="font-sans text-[11px] text-gray-400">{{ t('modelPlaza.table.input') }}</span>
                {{ tokenIntervals(m).length ? paidPerMillionForRate(m, tokenIntervals(m)[0].input_price, rowEffectiveTokenRate(m)) : paidPerMillionForRate(m, m.pricing?.input_price, rowEffectiveTokenRate(m)) }}
              </span>
              <span>
                <span class="font-sans text-[11px] text-gray-400">{{ t('modelPlaza.table.output') }}</span>
                {{ tokenIntervals(m).length ? paidPerMillionForRate(m, tokenIntervals(m)[0].output_price, rowEffectiveTokenRate(m)) : paidPerMillionForRate(m, m.pricing?.output_price, rowEffectiveTokenRate(m)) }}
                <span v-if="supportsVideo(m)" class="font-sans text-[11px] text-gray-500 dark:text-dark-300">{{ t('modelPlaza.table.unitPerMillion') }}</span>
              </span>
              <span v-if="hasCachePricing(m)" class="text-[11px] text-gray-500 dark:text-dark-300">
                {{ t('modelPlaza.table.cacheRead') }} {{ paidPerMillionForRate(m, m.pricing?.cache_read_price, rowEffectiveTokenRate(m)) }}
              </span>
            </div>
            <div
              v-if="rowPeakSchedule(m).hasPeakOffPeak"
              data-testid="plaza-mobile-valley-peak-price"
              class="flex flex-wrap items-center gap-x-2.5 text-[11px] text-gray-500 dark:text-dark-300"
            >
              <span>
                <span class="font-sans text-emerald-600 dark:text-emerald-400">{{ t('modelPlaza.peak.valleyLabel') }}</span>
                {{ paidPerMillionForRate(m, primaryTokenPrice(m, 'input'), rowOffPeakTokenRate(m)) }} / {{ paidPerMillionForRate(m, primaryTokenPrice(m, 'output'), rowOffPeakTokenRate(m)) }}
              </span>
              <span>
                <span class="font-sans text-amber-600 dark:text-amber-400">{{ t('modelPlaza.peak.peakLabel') }}</span>
                {{ paidPerMillionForRate(m, primaryTokenPrice(m, 'input'), rowPeakTokenRate(m)) }} / {{ paidPerMillionForRate(m, primaryTokenPrice(m, 'output'), rowPeakTokenRate(m)) }}
              </span>
            </div>
          </div>
          <div v-else class="flex flex-wrap items-center gap-1.5 font-mono text-xs text-gray-800 dark:text-gray-100">
            <template v-if="requestIntervals(m).length">
              <span
                v-for="(iv, idx) in requestIntervals(m)"
                :key="idx"
                class="rounded bg-gray-100 px-1.5 py-0.5 dark:bg-dark-700"
              >
                {{ tierLabel(iv) }} {{ paidRequestPrice(m, iv.per_request_price) }}{{ perUnitSuffix(m) }}
              </span>
            </template>
            <span v-else-if="m.pricing?.per_request_price != null">
              {{ paidRequestPrice(m, m.pricing.per_request_price) }} {{ perUnitSuffix(m) }}
            </span>
            <span v-else>-</span>
          </div>

          <button
            v-if="showQuickConnect"
            type="button"
            class="inline-flex items-center gap-1 rounded-lg border border-primary-200 bg-primary-50 px-2 py-0.5 text-[11px] font-medium text-primary-700 dark:border-primary-500/30 dark:bg-primary-900/25 dark:text-primary-300"
            @click="$emit('quickConnect', m)"
          >
            <Icon name="terminal" size="xs" />
            <span>{{ t('modelPlaza.quickConnect.shortAction') }}</span>
          </button>
        </div>
      </div>
    </div>

    <!-- Desktop / Tablet Table -->
    <div v-else class="overflow-x-auto">
      <table
        class="w-full table-fixed border-collapse text-sm tabular-nums"
        :class="showOfficial ? (hasGroupHealth ? 'min-w-[960px]' : 'min-w-[860px]') : (hasGroupHealth ? 'min-w-[680px]' : 'min-w-[580px]')"
      >
        <colgroup v-if="showOfficial && hasGroupHealth">
          <col class="w-[19%]" />
          <col class="w-[14%]" />
          <col class="w-[9%]" />
          <col class="w-[9%]" />
          <col class="w-[12%]" />
          <col class="w-[9%]" />
          <col class="w-[9%]" />
          <col class="w-[11%]" />
          <col class="w-[8%]" />
        </colgroup>
        <colgroup v-else-if="showOfficial">
          <col class="w-[22%]" />
          <col class="w-[10%]" />
          <col class="w-[10%]" />
          <col class="w-[14%]" />
          <col class="w-[10%]" />
          <col class="w-[10%]" />
          <col class="w-[14%]" />
          <col class="w-[10%]" />
        </colgroup>
        <colgroup v-else-if="hasGroupHealth">
          <col class="w-[27%]" />
          <col class="w-[17%]" />
          <col class="w-[12%]" />
          <col class="w-[12%]" />
          <col class="w-[18%]" />
          <col class="w-[14%]" />
        </colgroup>
        <colgroup v-else>
          <col class="w-[34%]" />
          <col class="w-[14%]" />
          <col class="w-[14%]" />
          <col class="w-[22%]" />
          <col class="w-[16%]" />
        </colgroup>
        <thead>
          <tr
            class="text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-dark-400"
          >
            <th
              rowspan="2"
              class="border-r border-gray-100 py-2.5 pl-5 pr-4 text-left align-middle dark:border-dark-700/60"
            >
              {{ t('modelPlaza.table.model') }}
            </th>
            <th
              v-if="hasGroupHealth"
              rowspan="2"
              class="border-r border-gray-100 px-3 py-2.5 text-left align-middle dark:border-dark-700/60"
            >
              {{ t('modelPlaza.table.health') }}
            </th>
            <th colspan="3" class="pz-bg pt-2 text-center">
              <div class="pz-title border-b pb-2 font-semibold">
                {{ t('modelPlaza.table.paidPrice') }}
                <span class="pz-unit ml-1 normal-case font-normal">{{ t('modelPlaza.table.unitPerMillion') }}</span>
              </div>
            </th>
            <th
              v-if="showOfficial"
              colspan="3"
              class="border-l border-gray-100 pt-2 text-center dark:border-dark-700/60"
            >
              <div class="border-b border-gray-200 pb-2 text-gray-400 dark:border-dark-600 dark:text-dark-500">
                {{ t('modelPlaza.table.officialPrice') }}
                <span class="ml-1 normal-case font-normal text-gray-400 dark:text-dark-500">{{ t('modelPlaza.table.unitPerMillion') }}</span>
              </div>
            </th>
            <th
              rowspan="2"
              class="border-l border-gray-100 py-2.5 pl-3 pr-5 text-right align-middle dark:border-dark-700/60"
            >
              {{ t('modelPlaza.table.rate') }}
            </th>
          </tr>
          <tr
            class="border-b border-gray-200 text-left text-[11px] font-medium uppercase leading-4 tracking-wide text-gray-400 dark:border-dark-700 dark:text-dark-500"
          >
            <th class="pz-bg px-3 py-2 font-medium">{{ t('modelPlaza.table.input') }}</th>
            <th class="pz-bg px-3 py-2 font-medium">{{ t('modelPlaza.table.output') }}</th>
            <th class="pz-bg px-3 py-2 font-medium">{{ t('modelPlaza.table.cache') }}</th>
            <template v-if="showOfficial">
              <th class="border-l border-gray-100 px-3 py-2 font-medium dark:border-dark-700/60">
                {{ t('modelPlaza.table.input') }}
              </th>
              <th class="px-3 py-2 font-medium">{{ t('modelPlaza.table.output') }}</th>
              <th class="px-3 py-2 font-medium">{{ t('modelPlaza.table.cache') }}</th>
            </template>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="m in sortedModels"
            :key="`${m.platform}:${m.name}`"
            class="border-b border-gray-100 transition-colors last:border-b-0 hover:bg-gray-50/70 dark:border-dark-800 dark:hover:bg-dark-800/50"
          >
            <!-- 模型名 + 非 token 计费模式徽章 -->
            <td class="border-r border-gray-100 py-2.5 pl-5 pr-4 align-middle dark:border-dark-700/60">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="inline-flex min-w-0 items-center gap-1">
                  <span class="min-w-0 break-words font-medium text-gray-900 dark:text-white">{{ m.name }}</span>
                  <button
                    type="button"
                    class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:text-dark-300 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                    :title="t('modelPlaza.table.copyModelId', { model: m.name })"
                    :aria-label="t('modelPlaza.table.copyModelId', { model: m.name })"
                    @click="copyToClipboard(m.name)"
                  >
                    <Icon name="copy" size="sm" aria-hidden="true" />
                  </button>
                </span>
                <span
                  v-if="platform && m.platform !== platform"
                  :class="[
                    'inline-flex items-center rounded-md px-1.5 py-0.5 text-[10px] font-medium',
                    platformBadgeLightClass(m.platform)
                  ]"
                >
                  {{ platformLabel(m.platform) }}
                </span>
                <span
                  v-if="supportsVideo(m) || billingMode(m) !== BILLING_MODE_TOKEN"
                  class="rounded-md bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-500 dark:bg-dark-700/70 dark:text-dark-300"
                >
                  {{ billingModeLabel(m) }}
                </span>
                <span
                  v-if="m.pricing?.time_pricing?.periods?.length"
                  class="max-w-full truncate rounded-md bg-amber-50 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
                  data-testid="plaza-time-pricing"
                  :title="timePricingSummary(m.pricing.time_pricing)"
                >
                  {{ t('modelPlaza.table.timePricing') }}: {{ timePricingSummary(m.pricing.time_pricing) }}
                </span>
              </div>
            </td>

            <!-- 被动健康度 / 性能列 -->
            <td
              v-if="hasGroupHealth"
              class="border-r border-gray-100 px-3 py-2.5 align-middle dark:border-dark-700/60"
            >
              <div v-if="modelHealth(m)" class="flex flex-col items-start gap-1">
                <PlazaHealthBadge
                  :status="modelHealth(m)!.status"
                  size="sm"
                  :success-rate="modelHealth(m)!.success_rate"
                  clickable
                  @click="openHealth(m)"
                />
                <span
                  v-if="modelHealth(m)!.p50_ttft_ms != null || modelHealth(m)!.avg_tps != null"
                  class="font-mono text-[11px] text-gray-500 dark:text-dark-400"
                >
                  {{ formatTtft(modelHealth(m)!.p50_ttft_ms) }}
                  <template v-if="modelHealth(m)!.avg_tps != null">
                    · {{ formatTps(modelHealth(m)!.avg_tps) }}
                  </template>
                </span>
                <span
                  v-else-if="modelHealth(m)!.avg_duration_ms != null"
                  class="font-mono text-[11px] text-gray-500 dark:text-dark-400"
                >
                  {{ formatDuration(modelHealth(m)!.avg_duration_ms) }}
                </span>
              </div>
              <PlazaHealthBadge v-else status="idle" size="sm" />
            </td>

            <!-- token 计费:输入 / 输出(阶梯内联)/ 缓存(写/读) -->
            <td v-if="supportsVideo(m) && !m.pricing" colspan="3" class="pz-cell px-3 py-2.5 text-gray-500 dark:text-dark-300">
              {{ t('modelPlaza.detail.noQuote') }}
            </td>
            <template v-else-if="billingMode(m) === BILLING_MODE_TOKEN">
              <td class="pz-cell px-3 py-2.5 align-middle font-mono font-semibold text-gray-900 dark:text-gray-50">
                <template v-if="tokenIntervals(m).length">
                  <div
                    v-for="(iv, idx) in tokenIntervals(m)"
                    :key="idx"
                    class="whitespace-nowrap text-xs leading-5"
                  >
                    <span class="mr-1 font-sans font-normal text-gray-400 dark:text-dark-500">{{ tierLabel(iv) }}</span>
                    {{ paidPerMillionForRate(m, iv.input_price, rowEffectiveTokenRate(m)) }}
                    <span
                      v-if="rowPeakSchedule(m).hasPeakOffPeak && iv.input_price != null"
                      class="ml-1 text-[10px] font-normal text-amber-600 dark:text-amber-400"
                    >
                      ({{ t('modelPlaza.peak.peakLabel') }} {{ paidPerMillionForRate(m, iv.input_price, rowPeakTokenRate(m)) }})
                    </span>
                  </div>
                </template>
                <template v-else>
                  <div>{{ paidPerMillionForRate(m, m.pricing?.input_price, rowEffectiveTokenRate(m)) }}</div>
                  <div
                    v-if="rowPeakSchedule(m).hasPeakOffPeak && m.pricing?.input_price != null"
                    data-testid="plaza-peak-offpeak-price"
                    class="mt-0.5 space-y-0.5 text-[11px] font-normal leading-tight"
                  >
                    <div :class="!rowPeakSchedule(m).isPeakActiveNow ? 'font-medium text-emerald-700 dark:text-emerald-400' : 'text-gray-500 dark:text-dark-400'">
                      <span class="font-sans">{{ t('modelPlaza.peak.valleyLabel') }}</span> {{ paidPerMillionForRate(m, m.pricing.input_price, rowOffPeakTokenRate(m)) }}
                    </div>
                    <div :class="rowPeakSchedule(m).isPeakActiveNow ? 'font-medium text-amber-700 dark:text-amber-400' : 'text-gray-500 dark:text-dark-400'">
                      <span class="font-sans">{{ t('modelPlaza.peak.peakLabel') }}</span> {{ paidPerMillionForRate(m, m.pricing.input_price, rowPeakTokenRate(m)) }}
                    </div>
                  </div>
                </template>
              </td>
              <td class="pz-cell px-3 py-2.5 align-middle font-mono font-semibold text-gray-900 dark:text-gray-50">
                <template v-if="tokenIntervals(m).length">
                  <div
                    v-for="(iv, idx) in tokenIntervals(m)"
                    :key="idx"
                    class="whitespace-nowrap text-xs leading-5"
                  >
                    <span class="mr-1 font-sans font-normal text-gray-400 dark:text-dark-500">{{ tierLabel(iv) }}</span>
                    {{ paidPerMillionForRate(m, iv.output_price, rowEffectiveTokenRate(m)) }}
                    <span
                      v-if="rowPeakSchedule(m).hasPeakOffPeak && iv.output_price != null"
                      class="ml-1 text-[10px] font-normal text-amber-600 dark:text-amber-400"
                    >
                      ({{ t('modelPlaza.peak.peakLabel') }} {{ paidPerMillionForRate(m, iv.output_price, rowPeakTokenRate(m)) }})
                    </span>
                  </div>
                </template>
                <template v-else>
                  <div>{{ paidPerMillionForRate(m, m.pricing?.output_price, rowEffectiveTokenRate(m)) }}</div>
                  <div
                    v-if="rowPeakSchedule(m).hasPeakOffPeak && m.pricing?.output_price != null"
                    class="mt-0.5 space-y-0.5 text-[11px] font-normal leading-tight"
                  >
                    <div :class="!rowPeakSchedule(m).isPeakActiveNow ? 'font-medium text-emerald-700 dark:text-emerald-400' : 'text-gray-500 dark:text-dark-400'">
                      <span class="font-sans">{{ t('modelPlaza.peak.valleyLabel') }}</span> {{ paidPerMillionForRate(m, m.pricing.output_price, rowOffPeakTokenRate(m)) }}
                    </div>
                    <div :class="rowPeakSchedule(m).isPeakActiveNow ? 'font-medium text-amber-700 dark:text-amber-400' : 'text-gray-500 dark:text-dark-400'">
                      <span class="font-sans">{{ t('modelPlaza.peak.peakLabel') }}</span> {{ paidPerMillionForRate(m, m.pricing.output_price, rowPeakTokenRate(m)) }}
                    </div>
                  </div>
                </template>
              </td>
              <td class="pz-cell px-3 py-2.5 align-middle">
                <div
                  v-if="hasCachePricing(m)"
                  class="space-y-0.5 font-mono text-xs text-gray-800 dark:text-gray-200"
                >
                  <div>
                    <span class="mr-1 font-sans font-normal text-gray-400 dark:text-dark-500">{{ t('modelPlaza.table.cacheWrite') }}</span>
                    {{ paidPerMillionForRate(m, m.pricing?.cache_write_price, rowEffectiveTokenRate(m))
                    }}<template v-if="m.pricing?.cache_write_1h_price != null"
                      ><span class="font-sans text-gray-400 dark:text-dark-500"> (1h </span>{{ paidPerMillionForRate(m, m.pricing.cache_write_1h_price, rowEffectiveTokenRate(m))
                      }}<span class="font-sans text-gray-400 dark:text-dark-500">)</span></template
                    ><template v-if="m.pricing?.cache_write_12h_price != null"
                      ><span class="font-sans text-gray-400 dark:text-dark-500"> (12h </span>{{ paidPerMillionForRate(m, m.pricing.cache_write_12h_price, rowEffectiveTokenRate(m))
                      }}<span class="font-sans text-gray-400 dark:text-dark-500">)</span></template
                    >
                  </div>
                  <div>
                    <span class="mr-1 font-sans font-normal text-gray-400 dark:text-dark-500">{{ t('modelPlaza.table.cacheRead') }}</span>
                    {{ paidPerMillionForRate(m, m.pricing?.cache_read_price, rowEffectiveTokenRate(m))
                    }}<template v-if="rowPeakSchedule(m).hasPeakOffPeak && m.pricing?.cache_read_price != null"
                      ><span class="ml-1 font-sans text-[10px] text-amber-600 dark:text-amber-400">({{ t('modelPlaza.peak.peakLabel') }} {{ paidPerMillionForRate(m, m.pricing.cache_read_price, rowPeakTokenRate(m)) }})</span></template
                    >
                  </div>
                </div>
                <span v-else class="text-gray-400 dark:text-dark-500">-</span>
              </td>
            </template>

            <!-- 按次 / 按图片计费:实付区整体合并,阶梯芯片或单一按次价 -->
            <template v-else>
              <td colspan="3" class="pz-cell px-3 py-2.5 align-middle">
                <div
                  v-if="requestIntervals(m).length"
                  class="flex flex-wrap items-center gap-1.5"
                >
                  <span
                    v-for="(iv, idx) in requestIntervals(m)"
                    :key="idx"
                    class="inline-flex items-center gap-1 rounded-md bg-gray-100 px-2 py-0.5 font-mono text-xs text-gray-800 dark:bg-dark-700/60 dark:text-gray-200"
                  >
                    <span class="font-sans text-gray-400 dark:text-dark-500">{{ tierLabel(iv) }}</span>
                    {{ paidRequestPrice(m, iv.per_request_price)
                    }}<span class="font-sans text-gray-400 dark:text-dark-500">{{ perUnitSuffix(m) }}</span>
                  </span>
                </div>
                <template v-else-if="m.pricing?.per_request_price != null">
                  <span class="font-mono font-semibold text-gray-900 dark:text-gray-50">
                    {{ paidRequestPrice(m, m.pricing.per_request_price) }}
                  </span>
                  <span class="ml-1 text-xs text-gray-400 dark:text-dark-500">{{ perUnitSuffix(m) }}</span>
                </template>
                <span v-else class="text-gray-400 dark:text-dark-500">-</span>
              </td>
            </template>

            <!-- 官方价格(LiteLLM 参考价,不乘倍率) -->
            <template v-if="showOfficial">
              <td
                class="border-l border-gray-100 px-3 py-2.5 align-middle font-mono text-xs text-gray-500 dark:border-dark-700/60 dark:text-dark-400"
              >
                {{ official(m, m.official_pricing?.input_price) }}
              </td>
              <td class="px-3 py-2.5 align-middle font-mono text-xs text-gray-500 dark:text-dark-400">
                {{ official(m, m.official_pricing?.output_price) }}
              </td>
              <td class="px-3 py-2.5 align-middle">
                <div
                  v-if="m.official_pricing && hasOfficialCache(m.official_pricing)"
                  class="space-y-0.5 font-mono text-xs text-gray-500 dark:text-dark-400"
                >
                  <div>
                    <span class="mr-1 font-sans font-normal text-gray-400 dark:text-dark-500">{{ t('modelPlaza.table.cacheWrite') }}</span>
                    {{ official(m, m.official_pricing.cache_write_price)
                    }}<template v-if="m.official_pricing.cache_write_1h_price != null"
                      ><span class="font-sans text-gray-400 dark:text-dark-500"> (1h </span>{{ official(m, m.official_pricing.cache_write_1h_price)
                      }}<span class="font-sans text-gray-400 dark:text-dark-500">)</span></template
                    >
                  </div>
                  <div>
                    <span class="mr-1 font-sans font-normal text-gray-400 dark:text-dark-500">{{ t('modelPlaza.table.cacheRead') }}</span>
                    {{ official(m, m.official_pricing.cache_read_price) }}
                  </div>
                </div>
                <span v-else class="text-gray-400 dark:text-dark-500">-</span>
              </td>
            </template>

            <!-- 折扣倍率(图片独立倍率优先;专属倍率划线展示原倍率) + 可选快捷接入按钮 -->
            <td
              class="border-l border-gray-100 py-2.5 pl-3 pr-5 text-right align-middle font-mono text-xs dark:border-dark-700/60"
            >
              <div class="flex flex-col items-end gap-0.5">
                <div class="inline-flex items-center justify-end gap-1.5">
                  <span
                    v-if="usesIndependentMediaRate(m)"
                    class="font-bold text-gray-700 dark:text-gray-300"
                  >{{ requestRate(m) }}x</span>
                  <template v-else-if="hasCustomRate">
                    <span class="mr-1 text-gray-400 line-through dark:text-dark-500">{{ rateMultiplier }}x</span>
                    <span class="font-bold text-primary-600 dark:text-primary-400">{{ rowEffectiveTokenRate(m) }}x</span>
                  </template>
                  <span v-else class="font-bold text-gray-700 dark:text-gray-300">{{ rowEffectiveTokenRate(m) }}x</span>
                  <button
                    v-if="showQuickConnect"
                    type="button"
                    class="inline-flex h-6 w-6 items-center justify-center rounded-md text-gray-400 transition hover:bg-primary-50 hover:text-primary-600 dark:text-dark-400 dark:hover:bg-primary-900/30 dark:hover:text-primary-300"
                    :title="t('modelPlaza.quickConnect.title')"
                    @click="$emit('quickConnect', m)"
                  >
                    <Icon name="terminal" size="xs" />
                  </button>
                </div>
                <span
                  v-if="rowPeakSchedule(m).hasPeakOffPeak"
                  class="text-[10px] font-normal text-gray-400 dark:text-dark-400"
                >
                  {{ t('modelPlaza.peak.valleyPeakRate', { valley: rowOffPeakTokenRate(m), peak: rowPeakTokenRate(m) }) }}
                </span>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlazaHealthBadge from './PlazaHealthBadge.vue'
import { useClipboard } from '@/common/composables/useClipboard'
import { formatScaled } from '@/core/utils/pricing'
import { modelBillingMode as billingMode, supportsVideo } from '../utils/plazaPricing'
import { platformAccentColor, platformBadgeLightClass, platformLabel } from '@/core/utils/platformColors'
import {
  BILLING_MODE_TOKEN,
  BILLING_MODE_IMAGE,
  BILLING_MODE_VIDEO
} from '@/core/constants/channel'
import type {
  PlazaHealthSnapshot,
  PlazaModel,
  PlazaModelHealth
} from '../../data/datasources/modelPlazaDatasource'
import type { UserPricingInterval } from '@/features/channels-user/data/datasources/channelsUserDatasource'
import {
  formatDuration,
  formatTps,
  formatTtft,
  lookupGroupHealth,
  lookupModelHealth
} from '../utils/plazaHealth'
import {
  formatTimePricingSummary,
  resolvePeakOffPeakSchedule,
  type PeakOffPeakSchedule
} from '../utils/plazaPeakPricing'

const props = withDefaults(
  defineProps<{
    models: PlazaModel[]
    groupId?: number
    groupName?: string
    health?: PlazaHealthSnapshot | null
    /** 分组平台;实付分区底色随平台着色,未知平台回退品牌青。 */
    platform?: string
    /** 分组默认倍率。 */
    rateMultiplier: number
    /** 用户专属倍率;与默认不同,实付价按此计算并划线展示原倍率。 */
    userRateMultiplier?: number | null
    /** 实时峰谷叠加倍率（仅影响 token 计费；默认为 1）。 */
    realtimePeakMultiplier?: number
    /** 分组级高峰配置（用于直接展示谷/峰双价与时段）。 */
    peakRateEnabled?: boolean
    peakStart?: string
    peakEnd?: string
    peakRateMultiplier?: number
    /** 是否按当前服务器/分时实时倍率显示主价格。 */
    realtimePeak?: boolean
    serverUtcOffset?: string | null
    /** 图片计费模型启用独立倍率时，不取分组或用户专属倍率。 */
    imageRateIndependent?: boolean
    imageRateMultiplier?: number | null
    videoRateIndependent?: boolean
    videoRateMultiplier?: number | null
    /** 是否展示官方参考价列（默认 true，保持历史兼容；窄屏/双栏工作台可一键收起）。 */
    showOfficial?: boolean
    /** 是否在倍率列附带快捷接入按钮。 */
    showQuickConnect?: boolean
  }>(),
  {
    showOfficial: true,
    showQuickConnect: false,
    realtimePeakMultiplier: 1,
    peakRateEnabled: false,
    peakStart: '',
    peakEnd: '',
    peakRateMultiplier: 1,
    realtimePeak: false,
    serverUtcOffset: null
  }
)

const emit = defineEmits<{
  quickConnect: [model: PlazaModel]
  inspectHealth: [groupId: number, groupName: string, modelName: string]
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const hasGroupHealth = computed(() => {
  if (!props.health || props.groupId == null) return false
  return Boolean(lookupGroupHealth(props.health, props.groupId))
})

function openHealth(model: PlazaModel) {
  if (props.groupId != null) emit('inspectHealth', props.groupId, props.groupName ?? '', model.name)
}

function modelHealth(model: PlazaModel): PlazaModelHealth | null {
  if (!props.health || props.groupId == null) return null
  return lookupModelHealth(props.health, props.groupId, model.name)
}

const isMobileViewport = ref(false)
let mediaQuery: MediaQueryList | null = null

function updateMobileState() {
  isMobileViewport.value = Boolean(mediaQuery?.matches)
}

onMounted(() => {
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    mediaQuery = window.matchMedia('(max-width: 639px)')
    updateMobileState()
    mediaQuery.addEventListener?.('change', updateMobileState)
  }
})

onUnmounted(() => {
  mediaQuery?.removeEventListener?.('change', updateMobileState)
})

function timePricingSummary(tp: { timezone: string; weekdays_only?: boolean; periods: { start_time: string; end_time: string; multiplier: number }[] }): string {
  return formatTimePricingSummary(tp, t('modelPlaza.table.timePricingWeekdaysOnly'))
}

function roundRate(n: number): number {
  return Math.round(n * 10000) / 10000
}

function rowPeakSchedule(m: PlazaModel): PeakOffPeakSchedule {
  return resolvePeakOffPeakSchedule(
    {
      peak_rate_enabled: props.peakRateEnabled && !usesIndependentMediaRate(m),
      peak_start: props.peakStart,
      peak_end: props.peakEnd,
      peak_rate_multiplier: props.peakRateMultiplier
    },
    m,
    {
      realtimePeak: props.realtimePeak,
      serverUtcOffset: props.serverUtcOffset
    },
    t('modelPlaza.table.timePricingWeekdaysOnly')
  )
}

function rowEffectiveTokenRate(m: PlazaModel): number {
  if (usesIndependentMediaRate(m)) return requestRate(m)
  if (props.realtimePeak) {
    return roundRate(effectiveRate.value * rowPeakSchedule(m).liveFactor)
  }
  return effectiveTokenRate.value
}

function rowOffPeakTokenRate(m: PlazaModel): number {
  return roundRate(rowBaseRate(m) * rowPeakSchedule(m).offPeakFactor)
}

function rowPeakTokenRate(m: PlazaModel): number {
  return roundRate(rowBaseRate(m) * rowPeakSchedule(m).peakFactor)
}

function primaryTokenPrice(m: PlazaModel, kind: 'input' | 'output'): number | null | undefined {
  const ivs = tokenIntervals(m)
  if (ivs.length > 0) {
    return kind === 'input' ? ivs[0].input_price : ivs[0].output_price
  }
  return kind === 'input' ? m.pricing?.input_price : m.pricing?.output_price
}

/** 实付分区只从平台拿一个主色,浅底/标题/下划线全部由 scoped CSS 用 color-mix 派生。 */
const accentStyle = computed(() => ({ '--plaza-accent': platformAccentColor(props.platform ?? '') }))

const PER_MILLION = 1_000_000

/** token 模型先按官方输出价降序；非 token 模型沉底；同价按名称降序。 */
const sortedModels = computed(() => {
  return [...props.models].sort((a, b) => {
    const ta = billingMode(a) === BILLING_MODE_TOKEN
    const tb = billingMode(b) === BILLING_MODE_TOKEN
    if (ta !== tb) return ta ? -1 : 1
    const pa = a.official_pricing?.output_price ?? null
    const pb = b.official_pricing?.output_price ?? null
    if (pa != null && pb != null && pa !== pb) return pb - pa
    if (pa != null && pb == null) return -1
    if (pa == null && pb != null) return 1
    return b.name.localeCompare(a.name)
  })
})

const effectiveRate = computed(() => props.userRateMultiplier ?? props.rateMultiplier)
const effectiveTokenRate = computed(() => {
  const peak = props.realtimePeakMultiplier > 0 ? props.realtimePeakMultiplier : 1
  return Math.round(effectiveRate.value * peak * 10000) / 10000
})
const hasCustomRate = computed(
  () => props.userRateMultiplier != null && props.userRateMultiplier !== props.rateMultiplier
)

function billingModeLabel(m: PlazaModel): string {
  if (billingMode(m) === BILLING_MODE_VIDEO) return t('modelPlaza.table.perVideo')
  if (supportsVideo(m)) {
    const unit = billingMode(m) === BILLING_MODE_TOKEN ? t('modelPlaza.modes.token') : t('modelPlaza.table.perRequest')
    return m.pricing ? `${t('modelPlaza.modes.video')} · ${unit}` : t('modelPlaza.modes.video')
  }
  return billingMode(m) === BILLING_MODE_IMAGE
    ? t('modelPlaza.table.perImage')
    : t('modelPlaza.table.perRequest')
}

/** 价格统一保底 2 位小数,更长的有效小数原样保留。 */
const MIN_DECIMALS = 2

/** 实付价 = 渠道单价 × 指定倍率,按 $/1M token 展示。 */
function paidPerMillionForRate(m: PlazaModel, value: number | null | undefined, rate: number): string {
  if (value == null) return '-'
  return formatScaled(value * rate, PER_MILLION, MIN_DECIMALS, m.currency)
}

function usesIndependentMediaRate(m: PlazaModel): boolean {
  return (billingMode(m) === BILLING_MODE_IMAGE && props.imageRateIndependent === true) ||
    (supportsVideo(m) && props.videoRateIndependent === true)
}

function rowBaseRate(m: PlazaModel): number {
  if (billingMode(m) === BILLING_MODE_IMAGE && props.imageRateIndependent === true) return props.imageRateMultiplier ?? 1
  if (supportsVideo(m) && props.videoRateIndependent === true) {
    return Math.max(0, props.videoRateMultiplier ?? 1)
  }
  return effectiveRate.value
}

function requestRate(m: PlazaModel): number {
  if (!usesIndependentMediaRate(m)) return effectiveTokenRate.value
  const factor = props.realtimePeak ? rowPeakSchedule(m).liveFactor : 1
  return roundRate(rowBaseRate(m) * factor)
}

/** 按次 / 按图片单价(乘该行生效倍率,不换算 1M)。 */
function paidRequestPrice(m: PlazaModel, value: number | null | undefined): string {
  if (value == null) return '-'
  return formatScaled(value * requestRate(m), 1, MIN_DECIMALS, m.currency)
}

/** 官方参考价不乘倍率。 */
function official(m: PlazaModel, value: number | null | undefined): string {
  if (value == null) return '-'
  return formatScaled(value, PER_MILLION, MIN_DECIMALS, m.official_pricing?.currency)
}

/** 非 token 计费的单位后缀:按图片 → “/ 张”,按次 → “/ 次”。 */
function perUnitSuffix(m: PlazaModel): string {
  if (billingMode(m) === BILLING_MODE_VIDEO) return t('modelPlaza.table.perUnitSecond')
  return billingMode(m) === BILLING_MODE_IMAGE
    ? t('modelPlaza.table.perUnitImage')
    : t('modelPlaza.table.perUnitRequest')
}

function hasCachePricing(m: PlazaModel): boolean {
  return (
    m.pricing?.cache_write_price != null ||
    m.pricing?.cache_write_1h_price != null ||
    m.pricing?.cache_write_12h_price != null ||
    m.pricing?.cache_read_price != null
  )
}

function hasOfficialCache(o: NonNullable<PlazaModel['official_pricing']>): boolean {
  return o.cache_write_price != null || o.cache_read_price != null || o.cache_write_1h_price != null
}

/** token 模式的阶梯定价(内联进输入/输出列)。 */
function tokenIntervals(m: PlazaModel): UserPricingInterval[] {
  return m.pricing?.intervals ?? []
}

/** 按次/按图模式的阶梯定价(仅保留配了按次价的档位)。 */
function requestIntervals(m: PlazaModel): UserPricingInterval[] {
  return (m.pricing?.intervals ?? []).filter((iv) => iv.per_request_price != null)
}

/** 档位标签:优先管理员配置的 tier_label,否则按 token 区间生成(≤200K / >200K / 200K–1M)。 */
function tierLabel(iv: UserPricingInterval): string {
  if (iv.tier_label) return iv.tier_label
  const { min_tokens: min, max_tokens: max } = iv
  if (max == null) return `>${formatTokenCount(min)}`
  if (min === 0) return `≤${formatTokenCount(max)}`
  return `${formatTokenCount(min)}–${formatTokenCount(max)}`
}

function formatTokenCount(n: number): string {
  if (n >= 1_000_000) return `${trimZero(n / 1_000_000)}M`
  if (n >= 1_000) return `${trimZero(n / 1_000)}K`
  return String(n)
}

function trimZero(n: number): string {
  return String(Math.round(n * 100) / 100)
}
</script>

<style scoped>
/* 实付分区配色统一从 --plaza-accent(平台主色)派生,新增平台无需扩展样式 */
.plaza-pricing-table {
  --pz-title: color-mix(in srgb, var(--plaza-accent) 88%, black);
  --pz-bg: color-mix(in srgb, var(--plaza-accent) 7%, transparent);
  --pz-bg-hover: color-mix(in srgb, var(--plaza-accent) 13%, transparent);
}

.dark .plaza-pricing-table {
  --pz-title: color-mix(in srgb, var(--plaza-accent) 70%, white);
  --pz-bg: color-mix(in srgb, var(--plaza-accent) 6%, transparent);
  --pz-bg-hover: color-mix(in srgb, var(--plaza-accent) 10%, transparent);
}

.pz-bg,
.pz-cell {
  background-color: var(--pz-bg);
}

.pz-cell {
  transition: background-color 150ms cubic-bezier(0.4, 0, 0.2, 1);
}

tbody tr:hover .pz-cell {
  background-color: var(--pz-bg-hover);
}

.pz-title {
  /* color-mix 不可用的老浏览器回退为平台原色 */
  color: var(--plaza-accent);
  color: var(--pz-title);
  border-color: color-mix(in srgb, var(--pz-title) 30%, transparent);
}

.pz-unit {
  color: color-mix(in srgb, var(--pz-title) 62%, transparent);
}
</style>
