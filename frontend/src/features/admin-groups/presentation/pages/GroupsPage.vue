<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="flex flex-wrap items-center justify-between gap-2.5">
          <div class="flex flex-wrap items-center gap-2">
            <div class="relative w-full sm:w-44">
              <Icon
                name="search"
                size="md"
                class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 dark:text-gray-500"
              />
              <input
                v-model="searchQuery"
                type="text"
                :placeholder="t('admin.groups.searchGroups')"
                class="input pl-10"
                @input="handleSearch"
              />
            </div>
            <Select
              v-model="filters.platform"
              :options="platformFilterOptions"
              :placeholder="t('admin.groups.allPlatforms')"
              class="w-32"
              @change="loadGroups"
            />
            <Select
              v-model="filters.status"
              :options="statusOptions"
              :placeholder="t('admin.groups.allStatus')"
              class="w-[126px]"
              @change="loadGroups"
            />
            <Select
              v-model="filters.is_exclusive"
              :options="exclusiveOptions"
              :placeholder="t('admin.groups.allGroups')"
              class="w-[126px]"
              @change="loadGroups"
            />
          </div>

          <div class="ml-auto flex flex-shrink-0 flex-wrap items-center justify-end gap-2">
            <button
              @click="loadGroups"
              :disabled="loading"
              class="btn btn-secondary px-2.5"
              :title="t('common.refresh')"
            >
              <Icon
                name="refresh"
                size="md"
                :class="loading ? 'animate-spin' : ''"
              />
            </button>
            <div class="relative" ref="columnDropdownRef">
              <button
                @click="showColumnDropdown = !showColumnDropdown; showMoreTools = false"
                class="btn btn-secondary px-2.5 2xl:px-3"
                :title="t('admin.groups.columnSettings')"
              >
                <Icon name="grid" size="md" class="2xl:mr-1.5" />
                <span class="hidden 2xl:inline">{{
                  t("admin.groups.columnSettings")
                }}</span>
              </button>
              <div
                v-if="showColumnDropdown"
                class="absolute right-0 top-full z-50 mt-1 max-h-80 w-48 overflow-y-auto rounded-lg border border-gray-200 bg-white py-1 shadow-lg dark:border-dark-600 dark:bg-dark-800"
              >
                <button
                  v-for="col in toggleableColumns"
                  :key="col.key"
                  @click="toggleColumn(col.key)"
                  class="flex w-full items-center justify-between px-4 py-2 text-left text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
                >
                  <span>{{ col.label }}</span>
                  <Icon
                    v-if="isColumnVisible(col.key)"
                    name="check"
                    size="sm"
                    class="text-primary-500"
                    :stroke-width="2"
                  />
                </button>
              </div>
            </div>
            <div class="relative" ref="moreToolsDropdownRef">
              <button
                type="button"
                @click="showMoreTools = !showMoreTools; showColumnDropdown = false"
                class="btn btn-secondary inline-flex items-center gap-1.5"
                :title="t('admin.groups.moreTools')"
                :aria-expanded="showMoreTools"
              >
                <Icon name="sliders" size="sm" />
                <span>{{ t("admin.groups.moreTools") }}</span>
                <Icon name="chevronDown" size="xs" />
              </button>
              <div
                v-if="showMoreTools"
                class="absolute right-0 top-full z-50 mt-1 w-48 rounded-lg border border-gray-200 bg-white py-1 shadow-lg dark:border-dark-600 dark:bg-dark-800"
              >
                <button
                  type="button"
                  @click="openSortModal(); showMoreTools = false"
                  class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
                >
                  <Icon name="arrowsUpDown" size="sm" class="text-gray-400" />
                  <span>{{ t("admin.groups.sortOrder") }}</span>
                </button>
                <button
                  type="button"
                  @click="showMediaStudioRouting = true; showMoreTools = false"
                  class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
                >
                  <Icon name="sparkles" size="sm" class="text-primary-500" />
                  <span>{{ t("admin.groups.mediaStudioRouting.action") }}</span>
                </button>
              </div>
            </div>
            <button
              @click="openCreateModal"
              class="btn btn-primary"
              data-tour="groups-create-btn"
            >
              <Icon name="plus" size="md" class="mr-1.5" />
              {{ t("admin.groups.createGroup") }}
            </button>
          </div>
        </div>
      </template>

      <template #table>
        <DataTable
          :columns="columns"
          :data="groups"
          :loading="loading"
          :server-side-sort="true"
          default-sort-key="sort_order"
          default-sort-order="asc"
          @sort="handleSort"
        >
          <template #cell-name="{ value, row }">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="font-medium text-gray-900 dark:text-white">{{
                value
              }}</span>
              <span
                v-if="isMediaStudioGroup(row.id)"
                class="inline-flex items-center rounded-md bg-primary-100 px-1.5 py-0.5 text-[11px] font-medium text-primary-700 dark:bg-primary-500/15 dark:text-primary-300"
              >
                {{ t("admin.groups.mediaStudioRouting.tag") }}
              </span>
            </div>
          </template>

          <template #cell-id="{ value }">
            <span class="font-mono text-xs text-gray-500 dark:text-gray-400"
              >#{{ value }}</span
            >
          </template>

          <template #cell-platform="{ value }">
            <span
              :class="[
                'inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium',
                value === 'anthropic'
                  ? 'bg-orange-100 text-orange-700 dark:bg-orange-900/30 dark:text-orange-400'
                  : value === 'openai'
                    ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-400'
                    : value === 'antigravity'
                      ? 'bg-purple-100 text-purple-700 dark:bg-purple-900/30 dark:text-purple-400'
                      : value === 'grok'
                        ? 'bg-zinc-200 text-zinc-800 dark:bg-zinc-700 dark:text-zinc-100'
                        : 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400',
              ]"
            >
              <PlatformIcon :platform="value" size="xs" />
              {{ groupPlatformLabel(t, value) }}
            </span>
          </template>

          <template #cell-billing_type="{ row }">
            <div class="space-y-1">
              <span
                :class="[
                  'inline-block rounded-full px-2 py-0.5 text-xs font-medium',
                  row.subscription_type === 'subscription'
                    ? 'bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400'
                    : 'bg-gray-100 text-gray-600 dark:bg-gray-700 dark:text-gray-300',
                ]"
              >
                {{
                  row.subscription_type === "subscription"
                    ? t("admin.groups.subscription.subscription")
                    : t("admin.groups.subscription.standard")
                }}
              </span>
              <div
                v-if="row.subscription_type === 'subscription'"
                class="space-y-0.5 text-xs text-gray-500 dark:text-gray-400"
              >
                <div
                  v-if="
                    row.daily_limit_usd ||
                    row.weekly_limit_usd ||
                    row.monthly_limit_usd
                  "
                  class="flex flex-wrap items-center gap-x-1 gap-y-0.5"
                >
                  <span v-if="row.daily_limit_usd" class="whitespace-nowrap">
                    <span
                      v-if="usageLoading"
                      class="font-medium text-gray-400 dark:text-gray-500"
                      >—</span
                    >
                    <span
                      v-else
                      :class="
                        getQuotaUsageClass(
                          usageMap.get(row.id)?.today_cost ?? 0,
                          row.daily_limit_usd
                        )
                      "
                      >{{
                        formatUsd(usageMap.get(row.id)?.today_cost ?? 0)
                      }}</span
                    >
                    <span class="text-gray-400 dark:text-gray-500">
                      / {{ formatUsd(row.daily_limit_usd) }}/{{
                        t("admin.groups.limitDay")
                      }}</span
                    >
                  </span>
                  <span
                    v-if="
                      row.daily_limit_usd &&
                      (row.weekly_limit_usd || row.monthly_limit_usd)
                    "
                    class="mx-1 text-gray-300 dark:text-gray-600"
                    >·</span
                  >
                  <span v-if="row.weekly_limit_usd" class="whitespace-nowrap"
                    >{{ formatUsd(row.weekly_limit_usd) }}/{{
                      t("admin.groups.limitWeek")
                    }}</span
                  >
                  <span
                    v-if="row.weekly_limit_usd && row.monthly_limit_usd"
                    class="mx-1 text-gray-300 dark:text-gray-600"
                    >·</span
                  >
                  <span v-if="row.monthly_limit_usd" class="whitespace-nowrap"
                    >{{ formatUsd(row.monthly_limit_usd) }}/{{
                      t("admin.groups.limitMonth")
                    }}</span
                  >
                </div>
                <span v-else class="text-gray-400 dark:text-gray-500">{{
                  t("admin.groups.subscription.noLimit")
                }}</span>
                <div class="text-gray-400 dark:text-gray-500">
                  {{ t("admin.groups.usageTotal") }}
                  <span class="ml-1 font-medium text-gray-600 dark:text-gray-300"
                    >{{
                      usageLoading
                        ? "—"
                        : formatUsd(usageMap.get(row.id)?.total_cost ?? 0)
                    }}</span
                  >
                </div>
              </div>
            </div>
          </template>

          <template #cell-rate_multiplier="{ value }">
            <span class="text-sm text-gray-700 dark:text-gray-300"
              >{{ value }}x</span
            >
          </template>

          <template #cell-is_exclusive="{ value }">
            <span :class="['badge', value ? 'badge-primary' : 'badge-gray']">
              {{
                value ? t("admin.groups.exclusive") : t("admin.groups.public")
              }}
            </span>
          </template>

          <template #cell-account_count="{ row }">
            <div
              class="space-y-1 text-xs"
              :title="`${t('admin.groups.accountsAvailable')} ${row.active_account_count || 0} / ${t('admin.groups.accountsTotal')} ${row.account_count || 0}`"
            >
              <div class="flex items-center gap-1 whitespace-nowrap tabular-nums">
                <span class="font-semibold text-emerald-600 dark:text-emerald-400">
                  {{ row.active_account_count || 0 }}
                </span>
                <span class="text-gray-400">/</span>
                <span class="font-medium text-gray-600 dark:text-gray-300">
                  {{ row.account_count || 0 }}
                </span>
              </div>
              <div v-if="row.rate_limited_account_count" class="whitespace-nowrap">
                <span class="inline-flex items-center rounded bg-amber-50 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300">
                  {{ t("admin.groups.accountsRateLimited") }} {{ row.rate_limited_account_count }}
                </span>
              </div>
            </div>
          </template>

          <template #cell-capacity="{ row }">
            <GroupCapacityBadge
              v-if="capacityMap.get(row.id)"
              :concurrency-used="capacityMap.get(row.id)!.concurrencyUsed"
              :concurrency-max="capacityMap.get(row.id)!.concurrencyMax"
              :sessions-used="capacityMap.get(row.id)!.sessionsUsed"
              :sessions-max="capacityMap.get(row.id)!.sessionsMax"
              :rpm-used="capacityMap.get(row.id)!.rpmUsed"
              :rpm-max="capacityMap.get(row.id)!.rpmMax"
            />
            <span v-else class="text-xs text-gray-400">—</span>
          </template>

          <template #cell-usage="{ row }">
            <div v-if="usageLoading" class="text-xs text-gray-400">—</div>
            <div v-else class="space-y-0.5 text-xs">
              <div class="text-gray-500 dark:text-gray-400">
                <span class="text-gray-400 dark:text-gray-500">{{
                  t("admin.groups.usageToday")
                }}</span>
                <span class="ml-1 font-medium text-gray-700 dark:text-gray-300"
                  >${{
                    formatCost(usageMap.get(row.id)?.today_cost ?? 0)
                  }}</span
                >
              </div>
              <div class="text-gray-500 dark:text-gray-400">
                <span class="text-gray-400 dark:text-gray-500">{{
                  t("admin.groups.usageYesterday")
                }}</span>
                <span class="ml-1 font-medium text-gray-700 dark:text-gray-300"
                  >${{
                    formatCost(usageMap.get(row.id)?.yesterday_cost ?? 0)
                  }}</span
                >
              </div>
              <div class="text-gray-500 dark:text-gray-400">
                <span class="text-gray-400 dark:text-gray-500">{{
                  t("admin.groups.usageTotal")
                }}</span>
                <span class="ml-1 font-medium text-gray-700 dark:text-gray-300"
                  >${{
                    formatCost(usageMap.get(row.id)?.total_cost ?? 0)
                  }}</span
                >
              </div>
            </div>
          </template>

          <template #cell-status="{ value }">
            <span
              :class="[
                'badge',
                value === 'active' ? 'badge-success' : 'badge-danger',
              ]"
            >
              {{ groupStatusLabel(t, value) }}
            </span>
          </template>

          <template #cell-actions="{ row }">
            <div class="flex items-center gap-1 whitespace-nowrap">
              <button
                type="button"
                @click="handleEdit(row)"
                :title="t('common.edit')"
                class="rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
              >
                <Icon name="edit" size="sm" />
              </button>
              <button
                type="button"
                data-testid="group-duplicate"
                :title="
                  duplicatingGroupIds.has(row.id)
                    ? t('admin.groups.duplicating')
                    : t('admin.groups.duplicate')
                "
                :disabled="duplicatingGroupIds.has(row.id)"
                @click="handleDuplicate(row)"
                class="rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 disabled:cursor-not-allowed disabled:opacity-50 dark:hover:bg-dark-700 dark:hover:text-primary-400"
              >
                <Icon name="copy" size="sm" />
              </button>
              <button
                type="button"
                :title="t('admin.groups.moreActions')"
                :aria-expanded="rowActionMenu.row?.id === row.id"
                @click.stop="toggleRowActionMenu(row, $event)"
                class="rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:hover:bg-dark-700 dark:hover:text-white"
              >
                <Icon name="more" size="sm" />
              </button>
            </div>
          </template>

          <template #empty>
            <EmptyState
              :title="t('admin.groups.noGroupsYet')"
              :description="t('admin.groups.createFirstGroup')"
              :action-text="t('admin.groups.createGroup')"
              @action="openCreateModal"
            />
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          v-if="pagination.total > 0"
          :page="pagination.page"
          :total="pagination.total"
          :page-size="pagination.page_size"
          @update:page="handlePageChange"
          @update:pageSize="handlePageSizeChange"
        />
      </template>
    </TablePageLayout>

    <CreateGroupDialog :context="createDialogContext" />
    <EditGroupDialog :context="editDialogContext" />
    <GroupPageDialogs
      :show-delete="showDeleteDialog"
      :delete-confirm-message="deleteConfirmMessage"
      :show-unsupported-live="showUnsupportedLiveConfirm"
      :show-sort="showSortModal"
      :sortable-groups="sortableGroups"
      :sort-submitting="sortSubmitting"
      :show-composite-routes="showCompositeRoutesModal"
      :composite-routes-group="compositeRoutesGroup"
      :show-rate-multipliers="showRateMultipliersModal"
      :rate-multipliers-group="rateMultipliersGroup"
      :show-rpm-overrides="showRPMOverridesModal"
      :rpm-overrides-group="rpmOverridesGroup"
      @confirm-delete="confirmDelete"
      @close-delete="showDeleteDialog = false"
      @confirm-unsupported-live="confirmUnsupportedLive"
      @cancel-unsupported-live="cancelUnsupportedLive"
      @update:sortable-groups="sortableGroups = $event"
      @close-sort="closeSortModal"
      @save-sort="saveSortOrder"
      @close-composite-routes="closeCompositeRoutesModal"
      @close-rate-multipliers="showRateMultipliersModal = false"
      @close-rpm-overrides="showRPMOverridesModal = false"
      @reload="loadGroups"
    />
    <MediaStudioGroupRoutingDialog
      :visible="showMediaStudioRouting"
      @close="showMediaStudioRouting = false"
      @saved="handleMediaStudioRoutesSaved"
    />

    <Teleport to="body">
      <div
        v-if="rowActionMenu.row"
        class="fixed z-[9999] overflow-hidden rounded-lg border border-gray-200 bg-white py-1 shadow-xl dark:border-dark-600 dark:bg-dark-800"
        :style="rowActionMenuStyle"
        @click.stop
      >
        <button
          v-if="rowActionMenu.row.platform === 'composite'"
          type="button"
          class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
          @click="runRowAction(handleCompositeRoutes)"
        >
          <Icon name="swap" size="sm" class="text-cyan-500" />
          <span>{{ t("admin.groups.compositeRoutes.action") }}</span>
        </button>
        <button
          type="button"
          class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
          @click="runRowAction(handleRateMultipliers)"
        >
          <Icon name="dollar" size="sm" class="text-purple-500" />
          <span>{{ t("admin.groups.rateMultipliers") }}</span>
        </button>
        <button
          type="button"
          class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
          @click="runRowAction(handleRPMOverrides)"
        >
          <Icon name="bolt" size="sm" class="text-orange-500" />
          <span>{{ t("admin.groups.rpmOverrides") }}</span>
        </button>
        <div class="my-1 border-t border-gray-100 dark:border-dark-700" />
        <button
          type="button"
          class="flex w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20"
          @click="runRowAction(handleDelete)"
        >
          <Icon name="trash" size="sm" />
          <span>{{ t("common.delete") }}</span>
        </button>
      </div>
    </Teleport>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { getFloatingPanelPosition } from "@/core/utils/floatingPanel";
import type { AdminGroup } from "../../data/dtos/adminGroupDtos";
import AppLayout from "@/common/widgets/layout/AppLayout.vue";
import TablePageLayout from "@/common/widgets/layout/TablePageLayout.vue";
import DataTable from "@/common/widgets/data/DataTable.vue";
import Pagination from "@/common/widgets/data/Pagination.vue";
import EmptyState from "@/common/widgets/feedback/EmptyState.vue";
import Select from "@/common/widgets/forms/Select.vue";
import PlatformIcon from "@/common/widgets/icons/PlatformIcon.vue";
import Icon from "@/common/widgets/icons/Icon.vue";
import GroupCapacityBadge from "@/common/widgets/data/GroupCapacityBadge.vue";
import { useCreateGroupController } from "../composables/useCreateGroupController";
import { useEditGroupController } from "../composables/useEditGroupController";
import { useGroupEditorRuntime } from "../composables/useGroupEditorRuntime";
import { useGroupsListController } from "../composables/useGroupsListController";
import CreateGroupDialog from "../widgets/CreateGroupDialog.vue";
import EditGroupDialog from "../widgets/EditGroupDialog.vue";
import GroupPageDialogs from "../widgets/GroupPageDialogs.vue";
import MediaStudioGroupRoutingDialog from "../widgets/MediaStudioGroupRoutingDialog.vue";
import {
  getMediaStudioGroupRoutes,
} from "../../data/datasources/mediaStudioGroupRouteDatasource";
import { groupPlatformLabel, groupStatusLabel } from "../groupsLocale";

const { t } = useI18n();
const showMediaStudioRouting = ref(false);
const mediaStudioGroupIds = ref<Set<number>>(new Set());
const showMoreTools = ref(false);
const moreToolsDropdownRef = ref<HTMLElement | null>(null);
const rowActionMenu = reactive<{
  row: AdminGroup | null;
  top: number | null;
  bottom: number | null;
  left: number;
  width: number;
}>({
  row: null,
  top: null,
  bottom: null,
  left: 0,
  width: 184,
});
const rowActionMenuStyle = computed(() => ({
  top: rowActionMenu.top !== null ? `${rowActionMenu.top}px` : undefined,
  bottom: rowActionMenu.bottom !== null ? `${rowActionMenu.bottom}px` : undefined,
  left: `${rowActionMenu.left}px`,
  width: `${rowActionMenu.width}px`,
}));
const closeRowActionMenu = () => {
  rowActionMenu.row = null;
};
const toggleRowActionMenu = (row: AdminGroup, event: MouseEvent) => {
  if (rowActionMenu.row?.id === row.id) {
    closeRowActionMenu();
    return;
  }
  const trigger = event.currentTarget as HTMLElement | null;
  const rect = trigger?.getBoundingClientRect();
  if (!rect) return;
  const pos = getFloatingPanelPosition(rect, window.innerWidth, window.innerHeight, {
    maxWidth: 184,
    minComfortableHeight: 160,
  });
  rowActionMenu.row = row;
  rowActionMenu.top = pos.top;
  rowActionMenu.bottom = pos.bottom;
  rowActionMenu.left = pos.left;
  rowActionMenu.width = pos.width;
  showMoreTools.value = false;
  showColumnDropdown.value = false;
};
const runRowAction = (action: (group: AdminGroup) => void) => {
  const target = rowActionMenu.row;
  closeRowActionMenu();
  if (target) action(target);
};
const listController = useGroupsListController();
const editorRuntime = useGroupEditorRuntime();
const createController = useCreateGroupController({
  groups: listController.groups,
  loadGroups: listController.loadGroups,
  runtime: editorRuntime,
});
const editController = useEditGroupController({
  groups: listController.groups,
  loadGroups: listController.loadGroups,
  runtime: editorRuntime,
});

const {
  columns,
  toggleableColumns,
  showColumnDropdown,
  columnDropdownRef,
  isColumnVisible,
  toggleColumn,
  statusOptions,
  exclusiveOptions,
  platformFilterOptions,
  groups,
  loading,
  usageMap,
  usageLoading,
  capacityMap,
  searchQuery,
  filters,
  pagination,
  loadGroups,
  formatCost,
  formatUsd,
  getQuotaUsageClass,
  handleSearch,
  handlePageChange,
  handlePageSizeChange,
  handleSort,
  showDeleteDialog,
  deleteConfirmMessage,
  duplicatingGroupIds,
  showSortModal,
  sortSubmitting,
  sortableGroups,
  showRateMultipliersModal,
  rateMultipliersGroup,
  showRPMOverridesModal,
  rpmOverridesGroup,
  showCompositeRoutesModal,
  compositeRoutesGroup,
  handleRateMultipliers,
  handleRPMOverrides,
  handleDuplicate,
  handleCompositeRoutes,
  closeCompositeRoutesModal,
  handleDelete,
  confirmDelete,
  openSortModal,
  closeSortModal,
  saveSortOrder,
} = listController;
const {
  form: createForm,
  openCreateModal,
  dialogContext: createDialogContext,
  loadModelsListCandidates: loadCreateModelsListCandidates,
} = createController;
const {
  form: editForm,
  handleEdit,
  dialogContext: editDialogContext,
} = editController;
const {
  showUnsupportedLiveConfirm,
  cancelUnsupportedLive,
} = editorRuntime;

const confirmUnsupportedLive = () => {
  editorRuntime.confirmUnsupportedLive(createForm, editForm);
};
const handleClickOutside = (event: MouseEvent) => {
  editorRuntime.handleDocumentClick(event);
  listController.handleDocumentClick(event);
  const target = event.target as Node | null;
  if (moreToolsDropdownRef.value && target && !moreToolsDropdownRef.value.contains(target)) {
    showMoreTools.value = false;
  }
  closeRowActionMenu();
};
const handleKeydown = (event: KeyboardEvent) => {
  if (event.key === "Escape") {
    showMoreTools.value = false;
    closeRowActionMenu();
  }
};

async function loadMediaStudioGroupIds(): Promise<void> {
  try {
    const routes = await getMediaStudioGroupRoutes();
    mediaStudioGroupIds.value = new Set(
      routes.filter(route => route.enabled).map(route => route.group_id),
    );
  } catch {
    mediaStudioGroupIds.value = new Set();
  }
}

function isMediaStudioGroup(groupId: number): boolean {
  return mediaStudioGroupIds.value.has(groupId);
}

function handleMediaStudioRoutesSaved(): void {
  void loadMediaStudioGroupIds();
}

onMounted(() => {
  loadGroups();
  void loadMediaStudioGroupIds();
  void editorRuntime.loadLiveCapability();
  void loadCreateModelsListCandidates();
  document.addEventListener("click", handleClickOutside);
  document.addEventListener("keydown", handleKeydown);
});

onUnmounted(() => {
  document.removeEventListener("click", handleClickOutside);
  document.removeEventListener("keydown", handleKeydown);
  editorRuntime.dispose();
});
</script>
