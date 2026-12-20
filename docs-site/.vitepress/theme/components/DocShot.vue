<script setup lang="ts">
import { withBase } from 'vitepress'
import { ref } from 'vue'

defineProps<{ name: string; caption: string; width: string; height: string; narrow?: boolean }>()
const viewer = ref<HTMLDialogElement>()
const expanded = ref(false)
</script>

<template>
  <figure class="shot" :class="{ narrow }">
    <button class="preview" type="button" :aria-label="'放大查看' + caption" @click="viewer?.showModal()">
      <img loading="lazy" decoding="async" :width="width" :height="height"
           :src="withBase('/manual/' + name + '.webp')" :alt="caption" />
      <span aria-hidden="true">放大</span>
    </button>
    <figcaption>{{ caption }}</figcaption>
    <dialog ref="viewer" :aria-label="caption" @click.self="viewer?.close()" @close="expanded = false">
      <header>
        <button type="button" @click="expanded = !expanded">{{ expanded ? '适合窗口' : '原始尺寸' }}</button>
        <button type="button" autofocus @click="viewer?.close()">关闭 ×</button>
      </header>
      <div class="canvas" :class="{ expanded }" tabindex="0" @click.self="viewer?.close()">
        <img loading="lazy" :src="withBase('/manual/' + name + '.webp')" :alt="caption" />
      </div>
    </dialog>
  </figure>
</template>

<style scoped>
.shot { margin: 24px auto; text-align: center }
.narrow { max-width: 460px }
.preview {
  display: block; position: relative; cursor: zoom-in; width: 100%;
  background: white; border: 1px solid var(--vp-c-divider); border-radius: 10px;
  box-shadow: var(--vp-shadow-1); overflow: hidden;
}
.preview img { width: 100%; height: auto }
.preview span {
  position: absolute; bottom: 7px; right: 7px; background: #152941d9; color: white;
  border-radius: 5px; padding: 2px 8px; font-size: 12px; line-height: 20px;
  opacity: 0; transition: opacity .16s;
}
.preview:hover span, .preview:focus-visible span { opacity: 1 }
figcaption { margin-top: 10px; font-size: 14px; line-height: 1.65; color: var(--vp-c-text-2) }
dialog {
  padding: 0; margin: auto; width: 96vw; max-width: none; height: 94dvh; max-height: none;
  color: white; background: transparent; border: none; overflow: hidden;
}
dialog::backdrop { background: #071622ea }
dialog header { display: flex; justify-content: center; align-items: center; gap: 16px; height: 52px }
dialog header button { padding: 3px 14px; border: 1px solid #ffffff85; border-radius: 6px; font-size: 14px }
.canvas { display: flex; height: calc(100% - 52px); overflow: auto; overscroll-behavior: contain }
.canvas img { margin: auto; max-height: 100%; flex: none; border-radius: 6px }
.expanded img { max-width: none; max-height: none }
</style>
