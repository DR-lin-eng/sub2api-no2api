<template>
  <!-- 后台内嵌形态:?embedded=1 且已登录,套完整后台布局 -->
  <AppLayout v-if="isEmbedded">
    <ModelPlazaContent :response="data" :health="health" :loading="loading" :error="loadFailed" embedded />
  </AppLayout>

  <!-- 独立形态:自带导航条(logo/站名 + 登录/回后台) -->
  <div v-else class="min-h-screen bg-gray-50 dark:bg-dark-950">
    <PlazaNavBar />
    <main class="mx-auto max-w-7xl px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
      <ModelPlazaContent :response="data" :health="health" :loading="loading" :error="loadFailed" />
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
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

const data = ref<ModelPlazaResponse | null>(null)
const health = ref<PlazaHealthSnapshot | null>(null)
const loading = ref(true)
const loadFailed = ref(false)

onMounted(async () => {
  // 独立形态导航条需要站点名/Logo;有 __APP_CONFIG__ 注入时同步命中缓存。
  void appStore.fetchPublicSettings()
  // 健康度接口独立并行拉取，失败或超时静默降级，绝不阻塞价目表渲染。
  void getModelPlazaHealth()
    .then((snap) => {
      health.value = snap
    })
    .catch(() => {
      health.value = null
    })

  try {
    data.value = await getModelPlaza()
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
})
</script>
