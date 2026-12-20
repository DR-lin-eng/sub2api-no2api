<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatDateTime } from '@/core/utils/format'
import type { OpsRaspSnapshot } from '@/features/admin-ops/data/dtos/opsSettingsDtos'

const props = defineProps<{ snapshot: OpsRaspSnapshot }>()
const { t } = useI18n()

const mode = computed(() => {
  switch (props.snapshot.mode) {
    case 'audit':
      return { label: t('admin.ops.rasp.audit'), hint: t('admin.ops.rasp.auditHint'), color: 'bg-blue-100 text-blue-800 dark:bg-blue-900/50 dark:text-blue-200' }
    case 'block':
      return { label: t('admin.ops.rasp.block'), hint: t('admin.ops.rasp.blockHint'), color: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900/50 dark:text-emerald-200' }
    case 'off':
      return { label: t('admin.ops.rasp.off'), hint: t('admin.ops.rasp.offHint'), color: 'bg-gray-200 text-gray-700 dark:bg-dark-600 dark:text-gray-200' }
    default:
      return { label: t('admin.ops.rasp.unknown'), hint: '', color: 'bg-amber-100 text-amber-800 dark:bg-amber-900/50 dark:text-amber-200' }
  }
})

function ruleLabel(rule: string) {
  switch (rule) {
    case 'sql.multiple_statements': return t('admin.ops.rasp.multiple')
    case 'sql.privileged_operation': return t('admin.ops.rasp.privileged')
    case 'sql.sensitive_function': return t('admin.ops.rasp.sensitiveFunction')
    case 'network.metadata': return t('admin.ops.rasp.metadata')
    case 'network.non_public': return t('admin.ops.rasp.nonPublic')
    case 'network.invalid_url': return t('admin.ops.rasp.invalidUrl')
    case 'file.outside_root': return t('admin.ops.rasp.outsideRoot')
    case 'file.non_regular': return t('admin.ops.rasp.nonRegular')
    case 'file.archive_entry': return t('admin.ops.rasp.archive')
    case 'process.unexpected_command': return t('admin.ops.rasp.command')
    default: return t('admin.ops.rasp.unknownRule')
  }
}

const rules = computed(() => [...(props.snapshot.rules ?? [])].sort((a, b) => b.hits - a.hits))
const total = computed(() => rules.value.reduce((sum, item) => sum + item.hits, 0))
</script>

<template>
  <section class="rounded-2xl bg-gray-50 p-4 dark:bg-dark-700/50">
    <div class="flex flex-wrap items-center gap-2">
      <h4 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.ops.rasp.title') }}</h4>
      <span class="rounded-full px-2 py-0.5 text-xs font-medium" :class="mode.color">{{ mode.label }}</span>
    </div>
    <p class="mt-2 break-words text-xs leading-5 text-gray-600 dark:text-gray-300">
      {{ mode.hint }} {{ t('admin.ops.rasp.config') }}
    </p>
    <details v-if="rules.length" class="mt-2 text-xs">
      <summary class="cursor-pointer py-1 font-medium text-primary-700 dark:text-primary-300">
        {{ t('admin.ops.rasp.total', { count: total }) }}
      </summary>
      <table class="mt-2 w-full table-fixed text-left text-gray-700 dark:text-gray-200">
        <thead class="text-gray-500 dark:text-gray-400">
          <tr>
            <th class="w-1/2 py-2 font-medium" scope="col">{{ t('admin.ops.rasp.rule') }}</th>
            <th class="w-1/5 py-2 text-right font-medium" scope="col">{{ t('admin.ops.rasp.hits') }}</th>
            <th class="py-2 text-right font-medium" scope="col">{{ t('admin.ops.rasp.last') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-200 dark:divide-dark-600">
          <tr v-for="row in rules" :key="row.rule">
            <th class="py-2 pr-2 font-medium" scope="row" :title="row.rule">
              {{ ruleLabel(row.rule) }}
              <code class="mt-0.5 hidden break-all text-[11px] font-normal text-gray-500 dark:text-gray-400 sm:block">{{ row.rule }}</code>
            </th>
            <td class="break-all text-right tabular-nums" :class="{ 'font-semibold': row.hits > 0 }">{{ row.hits }}</td>
            <td class="break-words pl-2 text-right tabular-nums">
              {{ row.last_unix ? formatDateTime(new Date(row.last_unix * 1000)) : '—' }}
            </td>
          </tr>
        </tbody>
      </table>
    </details>
  </section>
</template>
