<template>
  <!-- 后台内嵌形态:?embedded=1 且已登录,套完整后台布局 -->
  <AppLayout v-if="isEmbedded">
    <ModelPlazaContent :key="viewerID" :response="data" :health="health" :loading="loading" :error="loadFailed" embedded />
  </AppLayout>

  <!-- 独立形态:自带导航条(logo/站名 + 登录/回后台) -->
  <div v-else class="min-h-screen bg-gray-50 dark:bg-dark-950">
    <PlazaNavBar />
    <main class="mx-auto max-w-7xl px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
      <ModelPlazaContent :key="viewerID" :response="data" :health="health" :loading="loading" :error="loadFailed" />
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, shallowRef, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import PlazaNavBar from '../widgets/PlazaNavBar.vue'
import ModelPlazaContent from '../widgets/ModelPlazaContent.vue'
import {
  getModelPlaza,
  getModelPlazaHealth,
  type ModelPlazaResponse,
  type PlazaHealthSnapshot,
} from '../../data/datasources/modelPlazaDatasource'
import { useAppStore } from '@/core/stores/appStore'
import { useAuthStore } from '@/features/auth'

const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()

// embedded=1 但未登录(如转发的链接)自动降级为独立形态。
const isEmbedded = computed(() => route.query.embedded === '1' && authStore.isAuthenticated)
const viewerID = computed(() => authStore.isAuthenticated ? authStore.user?.id ?? 0 : 0)

const data = shallowRef<ModelPlazaResponse | null>(null)
const health = shallowRef<PlazaHealthSnapshot | null>(null)
const loading = ref(true)
const loadFailed = ref(false)

onMounted(() => {
  // 独立形态导航条需要站点名/Logo;有 __APP_CONFIG__ 注入时同步命中缓存。
  void appStore.fetchPublicSettings()
})

watch(viewerID, async (_current, _previous, onCleanup) => {
  const controller = new AbortController()
  const { signal } = controller
  let healthTimer: ReturnType<typeof setTimeout> | undefined
  onCleanup(() => {
    controller.abort()
    clearTimeout(healthTimer)
  })
  data.value = null
  health.value = null
  loading.value = true
  loadFailed.value = false

  async function loadHealth() {
    if (signal.aborted || document.visibilityState === 'hidden') return
    try {
      const snapshot = await getModelPlazaHealth({ signal })
      if (!signal.aborted) health.value = snapshot
    } catch {
      if (!signal.aborted) health.value = null
    }
  }

  function scheduleHealthRefresh() {
    if (!signal.aborted) {
      healthTimer = setTimeout(() => void loadHealth().then(scheduleHealthRefresh), 60_000)
    }
  }

  // 首次健康请求与价目独立，旧节点返回 404 时仍能展示价目。
  const initialHealth = loadHealth()
  try {
    const response = await getModelPlaza({ signal })
    if (signal.aborted) return
    data.value = response
    if (response.health_enabled) void initialHealth.then(scheduleHealthRefresh)
  } catch {
    if (!signal.aborted) loadFailed.value = true
  } finally {
    if (!signal.aborted) loading.value = false
  }
}, { immediate: true })
</script>
