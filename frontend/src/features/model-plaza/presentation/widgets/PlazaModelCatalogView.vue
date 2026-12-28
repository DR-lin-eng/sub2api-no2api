<template>
  <section
    data-testid="plaza-model-catalog-view"
    class="overflow-hidden rounded-2xl border border-gray-200/80 bg-white shadow-card dark:border-dark-700/60 dark:bg-dark-800/50"
  >
    <!-- Top bar: Vendor / Modality Tabs + Sort + Scale summary -->
    <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 bg-gray-50/70 px-4 py-2.5 dark:border-dark-700/60 dark:bg-dark-900/40">
      <div class="flex flex-wrap items-center gap-1" role="tablist">
        <button
          v-for="tab in visibleVendorTabs"
          :key="tab.id"
          type="button"
          role="tab"
          :data-testid="`plaza-vendor-tab-${tab.id}`"
          :aria-selected="selectedVendor === tab.id"
          class="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition"
          :class="
            selectedVendor === tab.id
              ? 'bg-primary-600 text-white shadow-sm'
              : 'text-gray-600 hover:bg-gray-200/70 hover:text-gray-900 dark:text-dark-300 dark:hover:bg-dark-700 dark:hover:text-white'
          "
          @click="$emit('update:vendor', tab.id)"
        >
          <span>{{ tab.label }}</span>
          <span
            class="rounded-full px-1.5 py-0.2 font-mono text-[10px]"
            :class="
              selectedVendor === tab.id
                ? 'bg-white/20 text-white'
                : 'bg-gray-200/80 text-gray-500 dark:bg-dark-700 dark:text-dark-400'
            "
          >
            {{ tab.count }}
          </span>
        </button>
      </div>

      <div class="flex items-center gap-3 text-xs">
        <span
          data-testid="plaza-catalog-summary"
          class="hidden font-mono text-gray-500 sm:inline dark:text-dark-400"
        >
          {{ t('modelPlaza.catalog.summary', { models: filteredEntries.length, groups: totalGroupCount }) }}
        </span>
        <select
          :value="sortMode"
          data-testid="plaza-catalog-sort"
          class="h-8 rounded-lg border border-gray-200 bg-white px-2.5 text-xs font-medium text-gray-700 focus:border-primary-500 focus:outline-none dark:border-dark-700 dark:bg-dark-800 dark:text-dark-200"
          @change="sortMode = ($event.target as HTMLSelectElement).value as CatalogViewSortMode"
        >
          <option value="recommended">{{ t('modelPlaza.catalog.sortRecommended') }}</option>
          <option value="price_asc">{{ t('modelPlaza.catalog.sortPriceAsc') }}</option>
          <option v-if="hasHealthData" value="ttft_asc">{{ t('modelPlaza.catalog.sortTtftAsc') }}</option>
          <option v-if="hasHealthData" value="tps_desc">{{ t('modelPlaza.catalog.sortTpsDesc') }}</option>
          <option value="groups_desc">{{ t('modelPlaza.catalog.sortGroupsDesc') }}</option>
          <option value="name_asc">{{ t('modelPlaza.catalog.sortNameAsc') }}</option>
        </select>
      </div>
    </div>

    <!-- Empty state -->
    <div
      v-if="filteredEntries.length === 0"
      class="px-5 py-14 text-center text-sm text-gray-500 dark:text-dark-400"
    >
      {{ t('modelPlaza.noSearchResult') }}
    </div>

    <!-- Deduplicated Model Rows -->
    <div v-else class="divide-y divide-gray-100 dark:divide-dark-700/60">
      <div
        v-for="entry in visibleEntries"
        :key="entry.key"
        data-testid="plaza-catalog-row"
        class="transition-colors"
        :class="
          isExpanded(entry.key)
            ? 'bg-primary-50/35 dark:bg-primary-900/10'
            : 'hover:bg-gray-50/75 dark:hover:bg-dark-800/60'
        "
      >
        <!-- Summary Row -->
        <div
          class="flex cursor-pointer flex-col gap-2.5 px-4 py-3.5 sm:px-5 lg:flex-row lg:items-center lg:justify-between"
          @click="toggleExpand(entry.key)"
        >
          <!-- Left: Model ID + Copy + Capabilities + Platforms -->
          <div class="min-w-0 flex-1 space-y-1.5">
            <div class="flex flex-wrap items-center gap-2">
              <span class="break-all font-mono text-sm font-semibold text-gray-900 dark:text-white">
                {{ entry.name }}
              </span>
              <button
                type="button"
                class="inline-flex h-6 w-6 items-center justify-center rounded text-gray-400 transition hover:bg-gray-200/70 hover:text-primary-600 dark:text-dark-400 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                :title="t('modelPlaza.table.copyModelId', { model: entry.name })"
                :aria-label="t('modelPlaza.table.copyModelId', { model: entry.name })"
                @click.stop="copyToClipboard(entry.name)"
              >
                <Icon name="copy" size="xs" class="h-3.5 w-3.5" />
              </button>

              <!-- Non-token billing badge -->
              <span
                v-if="entry.billingMode !== BILLING_MODE_TOKEN"
                class="rounded-md bg-fuchsia-50 px-1.5 py-0.5 text-[10px] font-semibold text-fuchsia-700 dark:bg-fuchsia-900/30 dark:text-fuchsia-300"
              >
                {{ billingModeLabel(entry.billingMode) }}
              </span>

              <!-- Capability micro-badges -->
              <span
                v-if="entry.supportsVideo && entry.billingMode !== BILLING_MODE_VIDEO"
                class="rounded-md bg-fuchsia-50 px-1.5 py-0.5 text-[10px] font-semibold text-fuchsia-700 dark:bg-fuchsia-900/30 dark:text-fuchsia-300"
              >
                {{ t('modelPlaza.modes.video') }}
              </span>
              <span
                v-if="entry.capabilities?.long_context_threshold"
                class="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-medium text-slate-600 dark:bg-dark-700 dark:text-dark-300"
              >
                {{ formatContextThreshold(entry.capabilities.long_context_threshold) }}+
              </span>
              <span
                v-if="entry.capabilities?.supports_prompt_caching"
                class="rounded-md bg-sky-50 px-1.5 py-0.5 text-[10px] font-medium text-sky-700 dark:bg-sky-900/30 dark:text-sky-300"
              >
                Cache
              </span>
              <span
                v-if="entry.capabilities?.supports_reasoning"
                class="rounded-md bg-indigo-50 px-1.5 py-0.5 text-[10px] font-medium text-indigo-700 dark:bg-indigo-900/30 dark:text-indigo-300"
              >
                {{ t('modelPlaza.capabilities.reasoning') }}
              </span>
              <span
                v-if="entry.capabilities?.supports_vision"
                class="rounded-md bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
              >
                {{ t('modelPlaza.capabilities.vision') }}
              </span>
            </div>

            <!-- Subline: platforms + group availability -->
            <div class="flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-dark-400">
              <div class="inline-flex flex-wrap items-center gap-1">
                <span
                  v-for="plat in entry.platforms.slice(0, 3)"
                  :key="plat"
                  class="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] font-medium"
                  :class="platformBadgeLightClass(plat)"
                >
                  <PlatformIcon :platform="plat as GroupPlatform" size="xs" />
                  <span>{{ platformLabel(plat) }}</span>
                </span>
                <span
                  v-if="entry.platforms.length > 3"
                  class="rounded-md bg-gray-100 px-1.5 py-0.5 text-[11px] font-medium text-gray-500 dark:bg-dark-700 dark:text-dark-300"
                >
                  +{{ entry.platforms.length - 3 }}
                </span>
              </div>
              <span class="text-gray-300 dark:text-dark-600">·</span>
              <span>
                {{ t('modelPlaza.catalog.availableGroups', { count: entry.groupCount, rate: entry.minRate }) }}
              </span>
              <span
                v-if="entry.hasPeakActive"
                data-testid="plaza-catalog-peak-active-badge"
                class="inline-flex items-center gap-1 rounded-md bg-amber-50 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
                :title="entry.bestOffer.peakSchedule.summaryText || undefined"
              >
                <span class="h-1.5 w-1.5 rounded-full bg-amber-500" />
                {{ t('modelPlaza.peak.activeNow') }}
              </span>
              <span
                v-else-if="entry.hasPeakOffPeak"
                data-testid="plaza-catalog-peak-badge"
                class="inline-flex items-center gap-1 rounded-md bg-sky-50 px-1.5 py-0.5 text-[11px] font-medium text-sky-700 dark:bg-sky-900/30 dark:text-sky-300"
                :title="entry.bestOffer.peakSchedule.summaryText || undefined"
              >
                <span class="h-1.5 w-1.5 rounded-full bg-sky-500" />
                {{ t('modelPlaza.peak.configuredBadge') }}
              </span>

              <!-- Aggregated Passive Health & Performance Summary -->
              <template v-if="entryHealth(entry)">
                <span class="text-gray-300 dark:text-dark-600">·</span>
                <PlazaHealthBadge
                  :status="entryHealth(entry)!.status"
                  size="sm"
                  :success-rate="entryHealth(entry)!.bestSuccessRate"
                />
                <span
                  v-if="entryHealth(entry)!.bestP50TtftMs != null"
                  class="font-mono text-[11px] text-gray-600 tabular-nums dark:text-dark-300"
                >
                  TTFT {{ formatTtft(entryHealth(entry)!.bestP50TtftMs) }}
                </span>
                <span
                  v-if="entryHealth(entry)!.avgTps != null"
                  class="font-mono text-[11px] text-gray-600 tabular-nums dark:text-dark-300"
                >
                  {{ formatTps(entryHealth(entry)!.avgTps) }}
                </span>
                <span
                  v-else-if="entryHealth(entry)!.avgDurationMs != null"
                  class="font-mono text-[11px] text-gray-600 tabular-nums dark:text-dark-300"
                >
                  {{ formatDuration(entryHealth(entry)!.avgDurationMs) }}
                </span>
                <span
                  v-if="entryHealth(entry)!.totalCount > 1"
                  class="hidden text-[11px] text-gray-400 sm:inline dark:text-dark-400"
                >
                  ({{ t('modelPlaza.health.healthyGroupsRatio', { healthy: entryHealth(entry)!.healthyCount, total: entryHealth(entry)!.totalCount }) }})
                </span>
              </template>
            </div>
          </div>

          <!-- Right: Lowest paid price + Expand toggle -->
          <div class="flex items-center justify-between gap-4 lg:justify-end">
            <div class="text-left lg:text-right">
              <div class="flex items-baseline gap-1.5 font-mono text-sm font-bold text-primary-700 tabular-nums dark:text-primary-300">
                <span>{{ offerPrice(entry.bestOffer) }}</span>
                <span
                  v-if="entry.bestOffer.displayPrice !== '-'"
                  class="font-sans text-[11px] font-medium text-primary-600/80 dark:text-primary-400/80"
                >
                  {{ t('modelPlaza.catalog.fromSuffix') }}
                </span>
              </div>
              <div
                v-if="entry.bestOffer.hasPeakOffPeak && entry.bestOffer.offPeakDisplayPrice && entry.bestOffer.peakDisplayPrice"
                data-testid="plaza-catalog-valley-peak-summary"
                class="mt-0.5 font-mono text-[11px] tabular-nums text-gray-500 dark:text-dark-300"
                :title="entry.bestOffer.peakSchedule.summaryText || undefined"
              >
                <span class="font-sans font-medium text-emerald-600 dark:text-emerald-400">{{ t('modelPlaza.peak.valleyLabel') }}</span>
                {{ entry.bestOffer.offPeakDisplayPrice }}
                <span class="mx-1 text-gray-300 dark:text-dark-600">·</span>
                <span class="font-sans font-medium text-amber-600 dark:text-amber-400">{{ t('modelPlaza.peak.peakLabel') }}</span>
                {{ entry.bestOffer.peakDisplayPrice }}
              </div>
              <div v-if="entry.bestOffer.comparablePrice != null || !entry.supportsVideo" class="text-[11px] text-gray-400 tabular-nums dark:text-dark-400">
                <template v-if="entry.billingMode === BILLING_MODE_TOKEN">
                  {{ t('modelPlaza.table.input') }} / {{ t('modelPlaza.table.output') }} {{ t('modelPlaza.table.unitPerMillion') }}
                  <template v-if="officialCompactText(entry)">
                    · {{ t('modelPlaza.catalog.officialShort') }} {{ officialCompactText(entry) }}
                  </template>
                </template>
                <template v-else>
                  {{ billingModeLabel(entry.billingMode) }}
                </template>
              </div>
            </div>

            <button
              type="button"
              :data-testid="`plaza-catalog-expand-${entry.key}`"
              class="inline-flex shrink-0 items-center gap-1 rounded-xl border px-3 py-1.5 text-xs font-semibold transition"
              :class="
                isExpanded(entry.key)
                  ? 'border-primary-500 bg-primary-600 text-white'
                  : 'border-gray-200 bg-white text-gray-700 hover:border-primary-300 hover:text-primary-600 dark:border-dark-600 dark:bg-dark-800 dark:text-dark-200 dark:hover:border-primary-500/50 dark:hover:text-primary-300'
              "
              @click.stop="toggleExpand(entry.key)"
            >
              <span>{{ isExpanded(entry.key) ? t('modelPlaza.catalog.collapseOffers') : t('modelPlaza.catalog.compareOffers') }}</span>
              <Icon
                name="chevronDown"
                size="xs"
                class="transition-transform"
                :class="isExpanded(entry.key) ? 'rotate-180' : ''"
              />
            </button>
          </div>
        </div>

        <!-- Expanded Cross-Group Price Comparison Sub-Panel -->
        <div
          v-if="isExpanded(entry.key)"
          data-testid="plaza-catalog-offers-panel"
          class="border-t border-primary-100 bg-white/90 px-4 py-3 sm:px-5 dark:border-dark-700/70 dark:bg-dark-900/50"
        >
          <div class="overflow-x-auto">
            <table class="w-full min-w-[640px] border-collapse text-xs tabular-nums">
              <thead>
                <tr class="border-b border-gray-200 text-left text-[11px] font-semibold uppercase tracking-wider text-gray-400 dark:border-dark-700 dark:text-dark-400">
                  <th class="pb-2 pr-3">{{ t('modelPlaza.filters.groupLabel') }}</th>
                  <th class="px-3 pb-2">{{ t('modelPlaza.table.rate') }}</th>
                  <th class="px-3 pb-2">
                    {{
                      entry.billingMode === BILLING_MODE_TOKEN
                        ? `${t('modelPlaza.table.paidPrice')} (${t('modelPlaza.table.input')} / ${t('modelPlaza.table.output')})`
                        : t('modelPlaza.table.paidPrice')
                    }}
                  </th>
                  <th v-if="entry.billingMode === BILLING_MODE_TOKEN" class="px-3 pb-2">
                    {{ t('modelPlaza.table.cache') }}
                  </th>
                  <th v-if="hasHealthData" class="px-3 pb-2">
                    {{ t('modelPlaza.table.health') }}
                  </th>
                  <th class="pl-3 pb-2 text-right">{{ t('modelPlaza.catalog.actions') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
                <tr
                  v-for="(offer, idx) in entry.offers"
                  :key="`${offer.group.id}:${offer.model.platform}`"
                  data-testid="plaza-catalog-offer-row"
                  class="transition-colors hover:bg-gray-50/80 dark:hover:bg-dark-800/50"
                >
                  <!-- Group Name + Badges + Peak status -->
                  <td class="py-2.5 pr-3">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span class="font-mono text-[11px] text-gray-400 dark:text-dark-500">{{ idx + 1 }}.</span>
                      <PlatformIcon :platform="offer.group.platform as GroupPlatform" size="xs" />
                      <span class="font-semibold text-gray-900 dark:text-white">{{ offer.group.name }}</span>
                      <span
                        v-if="offer.isLowest"
                        class="rounded bg-emerald-50 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-700 ring-1 ring-inset ring-emerald-500/20 dark:bg-emerald-900/30 dark:text-emerald-300"
                      >
                        {{ t('modelPlaza.catalog.lowestBadge') }}
                      </span>
                      <span
                        v-if="offer.group.is_exclusive"
                        class="rounded bg-purple-50 px-1.5 py-0.5 text-[10px] font-medium text-purple-600 dark:bg-purple-900/30 dark:text-purple-300"
                      >
                        {{ t('modelPlaza.badges.exclusive') }}
                      </span>
                      <span
                        v-if="offer.group.subscription_type === 'subscription'"
                        class="rounded bg-violet-50 px-1.5 py-0.5 text-[10px] font-medium text-violet-600 dark:bg-violet-900/30 dark:text-violet-300"
                      >
                        {{ t('modelPlaza.badges.subscription') }}
                      </span>
                      <span
                        v-if="offer.isPeakActive"
                        class="inline-flex items-center gap-1 rounded bg-amber-50 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
                      >
                        <span class="h-1.5 w-1.5 rounded-full bg-amber-500" />
                        {{ t('modelPlaza.peak.peakMultiplierBadge', { multiplier: offer.peakSchedule.liveFactor }) }}
                      </span>
                      <span
                        v-else-if="offer.peakSchedule.isOffPeakDiscountNow"
                        class="inline-flex items-center gap-1 rounded bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
                      >
                        <span class="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                        {{ t('modelPlaza.peak.offPeakDiscountNow', { multiplier: offer.peakSchedule.liveFactor }) }}
                      </span>
                      <span
                        v-else-if="offer.hasPeakOffPeak"
                        class="inline-flex items-center gap-1 text-[10px] text-emerald-600 dark:text-emerald-400"
                      >
                        <span class="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                        {{ t('modelPlaza.peak.offPeakNow') }}
                      </span>
                    </div>
                    <div
                      v-if="offer.peakSchedule.summaryText"
                      data-testid="plaza-offer-peak-schedule"
                      class="mt-1 pl-5 font-mono text-[10px] text-amber-700/90 dark:text-amber-300/90"
                    >
                      {{ offer.peakSchedule.summaryText }}
                    </div>
                  </td>

                  <!-- Effective Rate -->
                  <td class="px-3 py-2.5 font-mono">
                    <template v-if="offer.hasCustomRate && !offer.isIndependentRate">
                      <span class="mr-1 text-gray-400 line-through dark:text-dark-500">{{ offer.group.rate_multiplier }}x</span>
                      <span class="font-bold text-primary-600 dark:text-primary-400">{{ offer.effectiveRate }}x</span>
                    </template>
                    <span v-else class="font-bold text-gray-800 dark:text-gray-200">{{ offer.effectiveRate }}x</span>
                    <div
                      v-if="offer.hasPeakOffPeak"
                      data-testid="plaza-offer-valley-peak-rate"
                      class="mt-0.5 text-[10px] font-normal text-gray-400 dark:text-dark-400"
                    >
                      {{ t('modelPlaza.peak.valleyPeakRate', { valley: offer.offPeakRate, peak: offer.peakRate }) }}
                    </div>
                  </td>

                  <!-- Paid Price -->
                  <td class="px-3 py-2.5 font-mono font-semibold text-gray-900 dark:text-gray-100">
                    <div>{{ offerPrice(offer) }}</div>
                    <span v-if="offer.billingMode === BILLING_MODE_TOKEN && entry.billingMode !== BILLING_MODE_TOKEN && offer.comparablePrice != null" class="font-sans text-[11px] text-gray-500 dark:text-dark-300">
                      {{ t('modelPlaza.table.input') }} / {{ t('modelPlaza.table.output') }} {{ t('modelPlaza.table.unitPerMillion') }}
                    </span>
                    <div
                      v-if="offer.hasPeakOffPeak && offer.offPeakDisplayPrice && offer.peakDisplayPrice"
                      data-testid="plaza-offer-valley-peak-price"
                      class="mt-1 space-y-0.5 text-[11px] font-normal"
                    >
                      <div :class="!offer.isPeakActive ? 'font-medium text-emerald-700 dark:text-emerald-400' : 'text-gray-500 dark:text-dark-400'">
                        <span class="font-sans">{{ t('modelPlaza.peak.valleyLabel') }}</span> {{ offer.offPeakDisplayPrice }}
                      </div>
                      <div :class="offer.isPeakActive ? 'font-medium text-amber-700 dark:text-amber-400' : 'text-gray-500 dark:text-dark-400'">
                        <span class="font-sans">{{ t('modelPlaza.peak.peakLabel') }}</span> {{ offer.peakDisplayPrice }}
                      </div>
                    </div>
                  </td>

                  <!-- Cache Prices -->
                  <td v-if="entry.billingMode === BILLING_MODE_TOKEN" class="px-3 py-2.5 font-mono text-[11px] text-gray-600 dark:text-dark-300">
                    <template v-if="offer.paidCacheWritePerMillion != null || offer.paidCacheWrite1hPerMillion != null || offer.paidCacheReadPerMillion != null">
                      <span v-if="offer.paidCacheWritePerMillion != null">
                        {{ t('modelPlaza.table.cacheWrite') }} {{ formatMoney(offer.paidCacheWritePerMillion, offer.currency) }}
                      </span>
                      <span v-if="offer.paidCacheWrite1hPerMillion != null" class="ml-1 text-gray-400">
                        (1h {{ formatMoney(offer.paidCacheWrite1hPerMillion, offer.currency) }})
                      </span>
                      <span v-if="offer.paidCacheReadPerMillion != null" class="ml-2">
                        {{ t('modelPlaza.table.cacheRead') }} {{ formatMoney(offer.paidCacheReadPerMillion, offer.currency) }}
                      </span>
                    </template>
                    <span v-else class="text-gray-400 dark:text-dark-500">-</span>
                  </td>

                  <!-- Passive Health & 6h Trend -->
                  <td v-if="hasHealthData" class="px-3 py-2.5">
                    <div
                      v-if="offerHealth(offer.group.id, offer.model.name)"
                      class="flex flex-wrap items-center gap-2"
                    >
                      <PlazaHealthBadge
                        :status="offerHealth(offer.group.id, offer.model.name)!.status"
                        size="sm"
                        :success-rate="offerHealth(offer.group.id, offer.model.name)!.success_rate"
                        clickable
                        @click="$emit('inspectHealth', offer.group.id, offer.group.name, offer.model.name)"
                      />
                      <span
                        v-if="offerHealth(offer.group.id, offer.model.name)!.p50_ttft_ms != null"
                        class="font-mono text-[11px] text-gray-600 dark:text-dark-300"
                      >
                        {{ formatTtft(offerHealth(offer.group.id, offer.model.name)!.p50_ttft_ms) }}
                        <span
                          v-if="offerHealth(offer.group.id, offer.model.name)!.avg_tps != null"
                          class="ml-1 text-gray-400 dark:text-dark-400"
                        >
                          · {{ formatTps(offerHealth(offer.group.id, offer.model.name)!.avg_tps) }}
                        </span>
                      </span>
                      <span
                        v-else-if="offerHealth(offer.group.id, offer.model.name)!.avg_duration_ms != null"
                        class="font-mono text-[11px] text-gray-600 dark:text-dark-300"
                      >
                        {{ formatDuration(offerHealth(offer.group.id, offer.model.name)!.avg_duration_ms) }}
                      </span>
                      <button
                        type="button"
                        data-testid="plaza-offer-trend-bars"
                        class="inline-flex h-3.5 items-stretch gap-0.5 rounded px-0.5 hover:bg-gray-100 dark:hover:bg-dark-800"
                        :title="t('modelPlaza.health.detailTitle')"
                        @click="$emit('inspectHealth', offer.group.id, offer.group.name, offer.model.name)"
                      >
                        <span
                          v-for="(code, bIdx) in parseBuckets6h(offerHealth(offer.group.id, offer.model.name)!.buckets_6h)"
                          :key="bIdx"
                          class="w-1 rounded-[1px]"
                          :class="bucketBarClass(code)"
                        />
                      </button>
                    </div>
                    <PlazaHealthBadge v-else status="idle" size="sm" />
                  </td>

                  <!-- Actions -->
                  <td class="py-2.5 pl-3 text-right">
                    <div class="inline-flex items-center gap-1.5">
                      <button
                        type="button"
                        data-testid="plaza-offer-view-group"
                        class="rounded-lg border border-gray-200 bg-white px-2.5 py-1 text-[11px] font-medium text-gray-700 transition hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-800 dark:text-dark-200 dark:hover:bg-dark-700"
                        @click="$emit('openGroup', offer.group.id)"
                      >
                        {{ t('modelPlaza.catalog.viewGroup') }}
                      </button>
                      <button
                        type="button"
                        data-testid="plaza-offer-create-key"
                        class="inline-flex items-center gap-1 rounded-lg bg-primary-600 px-2.5 py-1 text-[11px] font-semibold text-white transition hover:bg-primary-700"
                        @click="$emit('quickConnect', offer.group, offer.model)"
                      >
                        <Icon name="key" size="xs" />
                        <span>{{ t('modelPlaza.catalog.createKey') }}</span>
                      </button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <!-- Progressive windowing footer for ultra-large catalogs (> 40 unique models) -->
      <div
        v-if="hasMoreRows"
        class="flex flex-wrap items-center justify-center gap-3 bg-gray-50/70 px-4 py-3 text-xs dark:bg-dark-900/40"
      >
        <span class="text-gray-500 dark:text-dark-400">
          {{ t('modelPlaza.catalog.showingCount', { shown: visibleEntries.length, total: filteredEntries.length }) }}
        </span>
        <button
          type="button"
          data-testid="plaza-catalog-load-more"
          class="rounded-lg border border-gray-200 bg-white px-3 py-1.5 font-semibold text-gray-700 transition hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-800 dark:text-dark-200 dark:hover:bg-dark-700"
          @click="visibleLimit += 40"
        >
          {{ t('modelPlaza.catalog.loadMore', { count: Math.min(40, filteredEntries.length - visibleLimit) }) }}
        </button>
        <button
          type="button"
          class="text-xs font-medium text-primary-600 hover:underline dark:text-primary-400"
          @click="visibleLimit = filteredEntries.length"
        >
          {{ t('modelPlaza.catalog.showAll') }}
        </button>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlatformIcon from '@/common/widgets/icons/PlatformIcon.vue'
import PlazaHealthBadge from './PlazaHealthBadge.vue'
import { useClipboard } from '@/common/composables/useClipboard'
import { formatScaled } from '@/core/utils/pricing'
import { platformBadgeLightClass, platformLabel } from '@/core/utils/platformColors'
import {
  BILLING_MODE_IMAGE,
  BILLING_MODE_TOKEN,
  BILLING_MODE_VIDEO,
  type BillingMode
} from '@/core/constants/channel'
import type { GroupPlatform } from '@/types'
import type {
  ModelPlazaGroup,
  PlazaHealthSnapshot,
  PlazaModel,
  PlazaModelCapabilities,
  PlazaModelHealth
} from '../../data/datasources/modelPlazaDatasource'
import {
  buildModelCatalog,
  formatContextThreshold,
  MIN_PRICE_DECIMALS,
  PER_MILLION,
  sortModelCatalog,
  supportsVideo,
  type CatalogGroupOffer,
  type CatalogSortMode,
  type CatalogVendor,
  type ModelCatalogEntry
} from '../utils/plazaPricing'
import {
  aggregateModelHealth,
  formatDuration,
  formatTps,
  formatTtft,
  lookupModelHealth,
  parseBuckets6h,
  type AggregatedModelHealth,
  type BucketCode
} from '../utils/plazaHealth'

export type VendorFilter = 'all' | CatalogVendor
export type CatalogViewSortMode = CatalogSortMode | 'ttft_asc' | 'tps_desc'

const props = defineProps<{
  groups: ModelPlazaGroup[]
  health?: PlazaHealthSnapshot | null
  capabilities?: Record<string, PlazaModelCapabilities | null> | null
  vendor: VendorFilter
  realtimePeak: boolean
  serverUtcOffset?: string | null
  totalGroupCount: number
}>()

defineEmits<{
  'update:vendor': [value: VendorFilter]
  openGroup: [groupId: number]
  quickConnect: [group: ModelPlazaGroup, model: PlazaModel]
  inspectHealth: [groupId: number, groupName: string, modelName: string]
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const sortMode = ref<CatalogViewSortMode>('recommended')
const expandedKeys = ref<Set<string>>(new Set())
const visibleLimit = ref(40)

const hasHealthData = computed(() =>
  Boolean(props.health && Object.keys(props.health.groups ?? {}).length > 0)
)

const allEntries = computed(() =>
  buildModelCatalog(props.groups, props.capabilities, {
    realtimePeak: props.realtimePeak,
    serverUtcOffset: props.serverUtcOffset,
    weekdaysOnlyLabel: t('modelPlaza.table.timePricingWeekdaysOnly'),
    unitSuffixes: {
      image: t('modelPlaza.table.perUnitImage'),
      video: t('modelPlaza.table.perUnitSecond'),
      request: t('modelPlaza.table.perUnitRequest')
    }
  })
)

const vendorCounts = computed(() => {
  const counts: Record<VendorFilter, number> = {
    all: allEntries.value.length,
    claude: 0,
    openai: 0,
    gemini: 0,
    deepseek: 0,
    media: 0,
    other: 0
  }
  for (const entry of allEntries.value) {
    counts[entry.vendor]++
  }
  return counts
})

const visibleVendorTabs = computed<Array<{ id: VendorFilter; label: string; count: number }>>(() => {
  const defs: Array<{ id: VendorFilter; label: string }> = [
    { id: 'all', label: t('modelPlaza.filters.all') },
    { id: 'claude', label: 'Claude' },
    { id: 'openai', label: 'OpenAI' },
    { id: 'gemini', label: 'Gemini' },
    { id: 'deepseek', label: 'DeepSeek' },
    { id: 'media', label: t('modelPlaza.vendors.media') },
    { id: 'other', label: t('modelPlaza.vendors.other') }
  ]
  return defs
    .map((d) => ({ ...d, count: vendorCounts.value[d.id] }))
    .filter((d) => d.id === 'all' || d.count > 0 || props.vendor === d.id)
})

const selectedVendor = computed(() => props.vendor)

const entryHealthMap = computed(() => {
  const map = new Map<string, AggregatedModelHealth>()
  if (!hasHealthData.value) return map
  for (const entry of allEntries.value) {
    const agg = aggregateModelHealth(
      props.health,
      entry.offers.map((o) => ({ groupId: o.group.id, modelName: o.model.name }))
    )
    if (agg) map.set(entry.key, agg)
  }
  return map
})

function entryHealth(entry: ModelCatalogEntry): AggregatedModelHealth | null {
  return entryHealthMap.value.get(entry.key) ?? null
}

function offerHealth(groupId: number, modelName: string): PlazaModelHealth | null {
  return lookupModelHealth(props.health, groupId, modelName)
}

function bucketBarClass(code: BucketCode): string {
  switch (code) {
    case 'g':
      return 'bg-emerald-500'
    case 'w':
      return 'bg-amber-400'
    case 'r':
      return 'bg-red-500'
    default:
      return 'bg-gray-200 dark:bg-dark-700'
  }
}

const filteredEntries = computed(() => {
  const list =
    props.vendor === 'all'
      ? allEntries.value
      : allEntries.value.filter((e) => e.vendor === props.vendor)
  if (sortMode.value === 'ttft_asc') {
    return [...list].sort((a, b) => {
      const ta = entryHealthMap.value.get(a.key)?.bestP50TtftMs ?? Number.POSITIVE_INFINITY
      const tb = entryHealthMap.value.get(b.key)?.bestP50TtftMs ?? Number.POSITIVE_INFINITY
      if (ta !== tb) return ta - tb
      return a.name.localeCompare(b.name)
    })
  }
  if (sortMode.value === 'tps_desc') {
    return [...list].sort((a, b) => {
      const sa = entryHealthMap.value.get(a.key)?.avgTps ?? -1
      const sb = entryHealthMap.value.get(b.key)?.avgTps ?? -1
      if (sa !== sb) return sb - sa
      return a.name.localeCompare(b.name)
    })
  }
  return sortModelCatalog(list, sortMode.value)
})

const visibleEntries = computed(() => filteredEntries.value.slice(0, visibleLimit.value))
const hasMoreRows = computed(() => filteredEntries.value.length > visibleLimit.value)

watch([() => props.vendor, sortMode, () => props.groups.length], () => {
  visibleLimit.value = 40
})

function isExpanded(key: string): boolean {
  return expandedKeys.value.has(key)
}

function toggleExpand(key: string) {
  const next = new Set(expandedKeys.value)
  if (next.has(key)) {
    next.delete(key)
  } else {
    next.add(key)
  }
  expandedKeys.value = next
}

function offerPrice(offer: CatalogGroupOffer): string {
  return supportsVideo(offer.model) && offer.comparablePrice == null
    ? t('modelPlaza.detail.noQuote')
    : offer.displayPrice
}

function billingModeLabel(mode: BillingMode): string {
  if (mode === BILLING_MODE_VIDEO) return t('modelPlaza.table.perVideo')
  if (mode === BILLING_MODE_IMAGE) return t('modelPlaza.table.perImage')
  return t('modelPlaza.table.perRequest')
}

function formatMoney(perMillion: number, currency: string): string {
  return formatScaled(perMillion, 1, MIN_PRICE_DECIMALS, currency)
}

function officialCompactText(entry: ModelCatalogEntry): string {
  const o = entry.officialPricing
  if (!o || (o.input_price == null && o.output_price == null)) return ''
  const inStr = o.input_price != null ? formatScaled(o.input_price, PER_MILLION, MIN_PRICE_DECIMALS, o.currency) : '-'
  const outStr = o.output_price != null ? formatScaled(o.output_price, PER_MILLION, MIN_PRICE_DECIMALS, o.currency) : '-'
  return `${inStr}/${outStr}`
}
</script>
