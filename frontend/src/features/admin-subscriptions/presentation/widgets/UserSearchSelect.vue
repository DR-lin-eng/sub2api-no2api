<template>
  <div ref="containerRef" class="relative">
    <Icon
      v-if="showSearchIcon"
      name="search"
      size="md"
      class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400"
    />
    <input
      ref="inputRef"
      v-model="keyword"
      type="text"
      role="combobox"
      aria-autocomplete="list"
      :aria-expanded="isDropdownVisible"
      :placeholder="placeholder"
      :class="['input pr-8', showSearchIcon ? 'pl-10' : '']"
      @input="handleInput"
      @focus="handleFocus"
      @keydown="handleKeydown"
    />
    <button
      v-if="modelValue || keyword"
      type="button"
      data-test="user-search-clear"
      class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
      :title="t('common.clear')"
      @click="handleClear"
    >
      <Icon name="x" size="sm" :stroke-width="2" />
    </button>

    <div
      v-if="isDropdownVisible"
      role="listbox"
      data-test="user-search-dropdown"
      class="absolute z-50 mt-1 max-h-60 w-full overflow-auto rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-700 dark:bg-dark-800"
    >
      <div
        v-if="loading"
        class="px-4 py-3 text-sm text-gray-500 dark:text-gray-400"
      >
        {{ t('common.loading') }}
      </div>
      <div
        v-else-if="results.length === 0 && keyword.trim()"
        class="px-4 py-3 text-sm text-gray-500 dark:text-gray-400"
      >
        {{ t('common.noOptionsFound') }}
      </div>
      <button
        v-for="(user, index) in results"
        :key="user.id"
        type="button"
        role="option"
        :aria-selected="index === activeIndex"
        :data-active="index === activeIndex ? 'true' : 'false'"
        :class="[
          'w-full px-4 py-2 text-left text-sm transition-colors',
          index === activeIndex
            ? 'bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-200'
            : 'hover:bg-gray-100 dark:hover:bg-dark-700'
        ]"
        @mouseenter="activeIndex = index"
        @click="selectUser(user)"
      >
        <span class="font-medium text-gray-900 dark:text-white">{{ user.email }}</span>
        <span class="ml-2 text-gray-500 dark:text-gray-400">#{{ user.id }}</span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import { useKeyedDebouncedSearch } from '@/common/composables/useKeyedDebouncedSearch'
import {
  searchUsers,
  type SimpleUser
} from '@/features/admin-usage/data/datasources/adminUsageDatasource'

interface Props {
  modelValue: SimpleUser | null
  placeholder?: string
  showSearchIcon?: boolean
  searchKey?: string
}

interface Emits {
  (e: 'update:modelValue', value: SimpleUser | null): void
  (e: 'select', user: SimpleUser): void
  (e: 'clear'): void
}

const props = withDefaults(defineProps<Props>(), {
  placeholder: '',
  showSearchIcon: false,
  searchKey: 'user-search'
})

const emit = defineEmits<Emits>()
const { t } = useI18n()

const containerRef = ref<HTMLElement | null>(null)
const inputRef = ref<HTMLInputElement | null>(null)
const keyword = ref(props.modelValue?.email ?? '')
const results = ref<SimpleUser[]>([])
const loading = ref(false)
const dropdownOpen = ref(false)
const activeIndex = ref(-1)

const isDropdownVisible = computed(
  () => dropdownOpen.value && (loading.value || results.value.length > 0 || keyword.value.trim().length > 0)
)

const debouncedSearch = useKeyedDebouncedSearch<SimpleUser[]>({
  delay: 300,
  search: async (q, { signal }) => {
    loading.value = true
    return searchUsers(q, { signal })
  },
  onSuccess: (_key, users) => {
    results.value = users || []
    activeIndex.value = results.value.length > 0 ? 0 : -1
    loading.value = false
  },
  onError: (_key, error) => {
    console.error('Failed to search users:', error)
    results.value = []
    activeIndex.value = -1
    loading.value = false
  }
})

watch(
  () => props.modelValue,
  (next) => {
    if (next) {
      keyword.value = next.email
    } else if (keyword.value && !dropdownOpen.value) {
      keyword.value = ''
      results.value = []
      activeIndex.value = -1
    }
  }
)

function handleInput() {
  const trimmed = keyword.value.trim()
  dropdownOpen.value = true

  if (props.modelValue && trimmed !== props.modelValue.email) {
    emit('update:modelValue', null)
    emit('clear')
  }

  if (!trimmed) {
    debouncedSearch.clearKey(props.searchKey)
    results.value = []
    activeIndex.value = -1
    loading.value = false
    return
  }

  results.value = []
  activeIndex.value = -1
  loading.value = true
  debouncedSearch.trigger(props.searchKey, trimmed)
}

function handleFocus() {
  dropdownOpen.value = true
}

function selectUser(user: SimpleUser) {
  debouncedSearch.clearKey(props.searchKey)
  keyword.value = user.email
  dropdownOpen.value = false
  activeIndex.value = -1
  loading.value = false
  emit('update:modelValue', user)
  emit('select', user)
}

function handleClear() {
  debouncedSearch.clearKey(props.searchKey)
  keyword.value = ''
  results.value = []
  activeIndex.value = -1
  dropdownOpen.value = false
  loading.value = false
  emit('update:modelValue', null)
  emit('clear')
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    if (isDropdownVisible.value) {
      event.preventDefault()
      event.stopPropagation()
    }
    dropdownOpen.value = false
    activeIndex.value = -1
    return
  }

  if (loading.value || !isDropdownVisible.value || results.value.length === 0) return

  if (event.key === 'ArrowDown') {
    event.preventDefault()
    activeIndex.value = (activeIndex.value + 1) % results.value.length
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    activeIndex.value =
      activeIndex.value <= 0 ? results.value.length - 1 : activeIndex.value - 1
  } else if (event.key === 'Enter' && activeIndex.value >= 0 && results.value[activeIndex.value]) {
    event.preventDefault()
    selectUser(results.value[activeIndex.value])
  }
}

function handleClickOutside(event: MouseEvent) {
  if (containerRef.value && !containerRef.value.contains(event.target as Node)) {
    dropdownOpen.value = false
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
})
</script>
