import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'

const maxModerationTestImages = 1
const maxModerationTestImageSize = 8 * 1024 * 1024

let nextModerationTestImageID = 1

export interface ModerationTestImageItem {
  id: string
  dataUrl: string
}

function fileToDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result || ''))
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

export function useModerationTestImages() {
  const { t } = useI18n()
  const appStore = useAppStore()
  const moderationTestImages = ref<ModerationTestImageItem[]>([])
  const moderationTestImageDataUrls = computed<string[]>(() =>
    moderationTestImages.value.map((item) => item.dataUrl),
  )

  function removeModerationTestImage(index: number) {
    if (index < 0 || index >= moderationTestImages.value.length) return
    moderationTestImages.value.splice(index, 1)
  }

  function clearModerationTestImages() {
    moderationTestImages.value = []
  }

  async function handleModerationImageUpload(event: Event) {
    const input = event.target as HTMLInputElement
    await addModerationTestFiles(input.files)
    input.value = ''
  }

  async function handleModerationImageDrop(event: DragEvent) {
    await addModerationTestFiles(event.dataTransfer?.files ?? null)
  }

  async function handleModerationImagePaste(event: ClipboardEvent) {
    const files = Array.from(event.clipboardData?.files ?? []).filter((file) => file.type.startsWith('image/'))
    if (files.length === 0) return
    event.preventDefault()
    await addModerationTestFiles(files)
  }

  async function addModerationTestFiles(files: FileList | File[] | null) {
    if (!files) return
    const items = Array.from(files).filter((file) => file.type.startsWith('image/'))
    for (const file of items) {
      if (moderationTestImages.value.length >= maxModerationTestImages) {
        appStore.showError(t('admin.riskControl.auditTestImageLimit', { count: maxModerationTestImages }))
        return
      }
      if (file.size > maxModerationTestImageSize) {
        appStore.showError(t('admin.riskControl.auditTestImageTooLarge'))
        continue
      }
      try {
        const dataUrl = await fileToDataURL(file)
        moderationTestImages.value.push({
          id: `moderation-test-img-${nextModerationTestImageID++}`,
          dataUrl,
        })
      } catch {
        appStore.showError(t('admin.riskControl.auditTestImageReadFailed'))
      }
    }
  }

  return {
    moderationTestImages,
    moderationTestImageDataUrls,
    removeModerationTestImage,
    clearModerationTestImages,
    handleModerationImageUpload,
    handleModerationImageDrop,
    handleModerationImagePaste,
  }
}
