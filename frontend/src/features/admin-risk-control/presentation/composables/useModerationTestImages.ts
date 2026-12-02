import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'

const maxModerationTestImages = 1
const maxModerationTestImageSize = 8 * 1024 * 1024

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
  const moderationTestImages = ref<string[]>([])

  function removeModerationTestImage(index: number) {
    moderationTestImages.value.splice(index, 1)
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
        moderationTestImages.value.push(await fileToDataURL(file))
      } catch {
        appStore.showError(t('admin.riskControl.auditTestImageReadFailed'))
      }
    }
  }

  return {
    moderationTestImages,
    removeModerationTestImage,
    handleModerationImageUpload,
    handleModerationImageDrop,
    handleModerationImagePaste
  }
}
