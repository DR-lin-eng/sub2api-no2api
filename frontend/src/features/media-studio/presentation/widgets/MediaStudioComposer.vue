<template>
  <div class="relative mx-auto w-full max-w-5xl">
    <div class="rounded-[1.6rem] border border-gray-200/90 bg-white/95 p-3 shadow-[0_14px_40px_rgba(15,23,42,0.07)] backdrop-blur transition-colors focus-within:border-primary-300 dark:border-dark-700 dark:bg-dark-900/95 dark:shadow-black/25 dark:focus-within:border-primary-500/50">
      <div
        v-if="(selectedModeId === 'image' || selectedModeId === 'chat') && (imageAttachments.length || chatDocuments.length)"
        class="mb-2 flex items-center gap-2 pb-1"
        :class="chatDocuments.length ? 'max-h-48 flex-wrap overflow-y-auto' : 'overflow-x-auto'"
        data-testid="image-attachment-strip"
      >
        <MediaStudioDocumentCard
          v-for="doc in chatDocuments"
          :key="doc.id"
          :document="doc"
          removable
          @remove="emit('removeChatDocument', $event)"
        />
        <div
          v-for="attachment in imageAttachments"
          :key="attachment.id"
          class="group relative h-14 w-14 shrink-0 overflow-hidden rounded-xl border border-gray-200 bg-gray-50 dark:border-dark-700 dark:bg-dark-800"
        >
          <img :src="attachment.previewUrl" :alt="attachment.name" class="h-full w-full object-cover" />
          <button
            type="button"
            class="absolute right-0.5 top-0.5 inline-flex h-5 w-5 items-center justify-center rounded-full bg-black/65 text-white transition hover:bg-black/85"
            :title="t('mediaStudio.composer.imageEdit.remove')"
            @click="emit('removeImageAttachment', attachment.id)"
          >
            <Icon name="x" size="xs" />
          </button>
        </div>
      </div>

      <template v-if="selectedModeId === 'video'">
        <p v-if="modelLimits.note" class="mb-2 max-h-24 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-primary-50 px-3 py-2 text-xs leading-5 text-primary-900 dark:bg-primary-950/50 dark:text-primary-100" data-testid="video-model-note">{{ modelLimits.note }}</p>
        <MediaStudioReferenceLink
          v-if="linkMode && referenceLimits.enabled.length"
          :key="model"
          :limits="referenceLimits"
          :attachments="referenceAttachments"
          @add="emit('addReferenceLink', $event)"
        />
        <div class="mb-1 flex flex-wrap items-center gap-x-3 gap-y-1 px-2 text-xs text-gray-500 dark:text-gray-400" data-testid="video-reference-rules">
          <span v-if="!referenceLimits.enabled.length">{{ t('mediaStudio.composer.upload.disabled') }}</span>
          <template v-else>
            <span v-for="rule in referenceRules" :key="rule.kind" :title="rule.formats" class="tabular-nums">
              {{ attachmentTypeLabel(rule.kind) }} {{ rule.used }}/{{ rule.max }}
              <span v-if="rule.min">({{ t('mediaStudio.composer.link.minimum', { count: rule.min }) }})</span>
            </span>
            <span v-if="modelLimits.maxTotalFiles < referenceCapacity">{{ t('mediaStudio.composer.link.total', { count: modelLimits.maxTotalFiles }) }}</span>
            <span v-if="!linkMode">{{ t('mediaStudio.composer.link.inlineTotal', { size: modelLimits.maxTotalFileSizeMB }) }}</span>
          </template>
          <span class="ml-auto tabular-nums" :class="{ 'text-red-600 dark:text-red-300': promptLength > modelLimits.maxPromptChars }">
            {{ t('mediaStudio.composer.link.promptCounter', { used: promptLength, limit: modelLimits.maxPromptChars }) }}
          </span>
        </div>
        <p v-if="limitWarning" role="alert" class="mb-2 px-2 text-xs text-amber-700 dark:text-amber-400">
          {{ limitWarning }}
        </p>
      </template>
      <div
        v-if="selectedModeId === 'video' && referenceAttachments.length > 0"
        class="mb-2 flex items-center gap-2 overflow-x-auto pb-1"
        :class="{ 'max-h-24 flex-wrap overflow-y-auto': linkMode }"
        data-testid="reference-attachment-strip"
      >
        <div
          v-for="attachment in referenceAttachments"
          :key="attachment.id"
          class="group relative shrink-0 overflow-hidden rounded-xl border border-gray-200 bg-gray-50 dark:border-dark-700 dark:bg-dark-800"
          :class="attachment.mimeType === 'text/uri-list' ? 'flex h-9 max-w-[13rem] items-center gap-1.5 pl-2.5 pr-8 text-xs' : 'h-14 w-14'"
        >
          <template v-if="attachment.mimeType === 'text/uri-list'">
            <Icon name="link" size="xs" class="shrink-0 text-primary-500" />
            <span class="shrink-0 text-gray-500">{{ attachmentTypeLabel(attachment.kind) }}</span>
            <span class="truncate" :title="attachment.name">{{ attachment.name }}</span>
          </template>
          <img
            v-else-if="attachment.kind === 'image'"
            :src="attachment.previewUrl"
            :alt="attachment.name"
            class="h-full w-full object-cover"
          />
          <video
            v-else-if="attachment.kind === 'video'"
            :src="attachment.previewUrl"
            class="h-full w-full object-cover"
            muted
            playsinline
          ></video>
          <div v-else class="flex h-full w-full flex-col items-center justify-center gap-0.5 px-1 text-center">
            <Icon name="play" size="xs" class="text-gray-400" />
            <span class="line-clamp-1 text-[9px] text-gray-500 dark:text-gray-400">{{ attachment.name }}</span>
          </div>

          <div v-if="attachment.status === 'uploading'" class="absolute inset-0 flex items-center justify-center bg-black/50 text-white">
            <Icon name="refresh" size="xs" class="animate-spin" />
          </div>
          <div
            v-else-if="attachment.status === 'failed'"
            class="absolute inset-0 flex flex-col items-center justify-center bg-black/65 px-0.5 text-center"
            :title="attachment.error"
          >
            <button
              type="button"
              class="text-[9px] font-medium text-red-200 underline"
              @click="emit('retryReferenceUpload', attachment.id)"
            >
              {{ t('mediaStudio.composer.upload.retry') }}
            </button>
          </div>

          <button
            type="button"
            class="absolute inline-flex h-5 w-5 items-center justify-center rounded-full bg-black/65 text-white transition hover:bg-black/85"
            :class="attachment.mimeType === 'text/uri-list' ? 'right-1.5 top-1/2 -translate-y-1/2' : 'right-0.5 top-0.5'"
            :title="t('mediaStudio.composer.link.remove')"
            @click="emit('removeReferenceAttachment', attachment.id)"
          >
            <Icon name="x" size="xs" />
          </button>
          <span v-if="attachment.mimeType !== 'text/uri-list'" class="pointer-events-none absolute bottom-0.5 left-0.5 rounded bg-black/60 px-1 py-0.5 text-[9px] leading-none text-white">
            {{ attachmentTypeLabel(attachment.kind) }}
          </span>
        </div>
      </div>

      <!-- Auto-resizing prompt textarea (1~6 lines) -->
      <textarea
        ref="textareaRef"
        :value="prompt"
        rows="1"
        class="max-h-40 min-h-[2.75rem] w-full resize-none overflow-y-auto rounded-xl border-0 bg-transparent px-2 py-1.5 text-[15px] leading-6 text-gray-900 outline-none placeholder:text-gray-400 dark:text-white dark:placeholder:text-gray-500"
        :placeholder="promptPlaceholder"
        data-testid="media-studio-prompt-input"
        @input="handlePromptInput"
        @keydown="handleKeydown"
      />

      <p v-if="attachmentErrorText" role="alert" class="mb-1.5 break-words px-2 text-xs text-red-600 dark:text-red-300">
        {{ attachmentErrorText }}
      </p>
      <p v-else-if="chatDocuments.some(doc => doc.kind === 'pdf')" class="mb-1.5 px-2 text-xs text-gray-500 dark:text-gray-400">
        {{ t('mediaStudio.chat.pdfHint') }}
      </p>

      <div
        v-if="groupLoadError || modelLoadError || submitError"
        class="mb-2 rounded-xl border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-200"
      >
        {{ submitError || groupLoadError || modelLoadError }}
      </div>

      <p
        v-if="selectedModeId !== 'chat' && missingPrice"
        role="alert"
        data-testid="composer-missing-price"
        class="mb-2 rounded-xl border border-amber-200 bg-amber-50 px-3 py-2 text-xs leading-5 text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200"
      >
        {{ t(selectedModeId === 'video' ? 'mediaStudio.composer.estimate.videoPriceMissing' : 'mediaStudio.composer.estimate.imagePriceMissing') }}
      </p>

      <!-- Layered compact toolbar -->
      <div class="relative mt-1.5 flex flex-wrap items-center gap-2 border-t border-gray-100 pt-2.5 dark:border-dark-800">
        <input
          ref="fileInputRef"
          type="file"
          :accept="uploadAccept"
          multiple
          class="hidden"
          @change="handleFileInput"
        />

        <!-- Upload trigger -->
        <div v-if="!linkMode" class="relative">
          <button
            type="button"
            class="ms-icon-btn disabled:cursor-not-allowed disabled:opacity-40"
            :aria-label="selectedModeId === 'chat' ? t('mediaStudio.chat.addFiles') : uploadHint"
            :title="uploadHint"
            :disabled="!canUpload"
            @click="fileInputRef?.click()"
          >
            <Icon name="upload" size="sm" />
          </button>
          <span
            v-if="uploadBadge"
            class="pointer-events-none absolute -right-1.5 -top-1.5 inline-flex min-w-4 items-center justify-center rounded-full border border-primary-200 bg-white px-1 py-0.5 text-[10px] font-semibold leading-none text-primary-700 shadow-sm dark:border-primary-500/40 dark:bg-dark-900 dark:text-primary-300"
          >
            {{ uploadBadge }}
          </span>
        </div>

        <!-- Image core popovers: Aspect Ratio (visual frames) + Resolution + Count -->
        <template v-if="selectedModeId === 'image'">
          <div v-if="!hiddenParameterControls.includes('image.size')" class="relative" data-popover="aspect">
            <button
              type="button"
              class="ms-chip"
              :aria-expanded="openPopover === 'aspect'"
              data-testid="aspect-ratio-trigger"
              @click="togglePopover('aspect')"
            >
              <span class="ratio-mini-frame" :style="miniFrameStyle(imageAspectRatio)"></span>
              <span class="ms-chip__value">{{ aspectRatioLabel(imageAspectRatio) }}</span>
              <Icon name="chevronDown" size="xs" class="text-gray-400" />
            </button>
            <div v-if="openPopover === 'aspect'" class="ms-popover w-64" data-testid="aspect-ratio-popover">
              <p class="mb-2 text-[11px] font-semibold uppercase tracking-wider text-gray-400 dark:text-gray-500">
                {{ t('mediaStudio.composer.aspectRatio') }}
              </p>
              <div class="grid grid-cols-4 gap-1.5">
                <button
                  v-for="option in imageAspectRatioOptions"
                  :key="option"
                  type="button"
                  class="ratio-option"
                  :class="imageAspectRatio === option ? 'ratio-option--active' : ''"
                  @click="selectImageAspectRatio(option)"
                >
                  <span class="ratio-option-frame" :style="miniFrameStyle(option)"></span>
                  <span>{{ option }}</span>
                </button>
                <button
                  v-for="option in customImageAspectRatios"
                  :key="`custom:${option}`"
                  type="button"
                  class="ratio-option"
                  :class="imageAspectRatio === `custom:${option}` ? 'ratio-option--active' : ''"
                  @click="selectImageAspectRatio(`custom:${option}` as MediaStudioImageAspectRatio)"
                >
                  <span class="ratio-option-frame" :style="miniFrameStyle(option)"></span>
                  <span>{{ option }}</span>
                </button>
              </div>
              <button
                type="button"
                class="mt-2 flex w-full items-center justify-center gap-1 rounded-xl border border-dashed border-gray-300 px-2.5 py-1.5 text-xs font-medium text-gray-600 transition hover:border-primary-400 hover:text-primary-600 dark:border-dark-600 dark:text-gray-300 dark:hover:border-primary-400 dark:hover:text-primary-300"
                @click="openCustomAspectDialog"
              >
                <Icon name="plus" size="xs" />
                <span>{{ t('mediaStudio.composer.customAspectRatio.option') }}</span>
              </button>
            </div>
          </div>

          <div v-if="!hiddenParameterControls.includes('image.size')" class="relative" data-popover="resolution">
            <button
              type="button"
              class="ms-chip"
              :aria-expanded="openPopover === 'resolution'"
              @click="togglePopover('resolution')"
            >
              <span class="ms-chip__key">{{ t('mediaStudio.composer.resolution') }}</span>
              <span class="ms-chip__value">{{ imageResolution }}</span>
              <Icon name="chevronDown" size="xs" class="text-gray-400" />
            </button>
            <div v-if="openPopover === 'resolution'" class="ms-popover w-40">
              <div class="grid grid-cols-3 gap-1">
                <button
                  v-for="option in imageResolutionOptions"
                  :key="option"
                  type="button"
                  class="seg-option"
                  :class="imageResolution === option ? 'seg-option--active' : ''"
                  @click="selectImageResolution(option)"
                >
                  {{ option }}
                </button>
              </div>
            </div>
          </div>

          <div v-if="!hiddenParameterControls.includes('image.count')" class="relative" data-popover="count">
            <button
              type="button"
              class="ms-chip disabled:cursor-not-allowed disabled:opacity-50"
              :disabled="imageOutput?.output_format === 'svg'"
              :aria-expanded="openPopover === 'count'"
              @click="togglePopover('count')"
            >
              <span class="ms-chip__key">{{ t('mediaStudio.composer.count') }}</span>
              <span class="ms-chip__value">{{ count }}</span>
              <Icon name="chevronDown" size="xs" class="text-gray-400" />
            </button>
            <div v-if="openPopover === 'count'" class="ms-popover w-40">
              <div class="grid grid-cols-4 gap-1">
                <button
                  v-for="option in countOptions"
                  :key="option"
                  type="button"
                  class="seg-option"
                  :class="count === option ? 'seg-option--active' : ''"
                  @click="selectCount(option)"
                >
                  {{ option }}
                </button>
              </div>
            </div>
          </div>

          <span v-if="chatgptAppImages" class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('mediaStudio.composer.appImagesHint') }}
          </span>
        </template>

        <!-- Video core popovers: Aspect Ratio + Resolution + Duration -->
        <template v-if="selectedModeId === 'video'">
          <div v-if="!hiddenParameterControls.includes('video.aspectRatio')" class="relative" data-popover="video-aspect">
            <button
              type="button"
              class="ms-chip"
              :aria-expanded="openPopover === 'video-aspect'"
              @click="togglePopover('video-aspect')"
            >
              <span class="ratio-mini-frame" :style="miniFrameStyle(videoAspectRatio)"></span>
              <span class="ms-chip__value">{{ videoAspectRatio }}</span>
              <Icon name="chevronDown" size="xs" class="text-gray-400" />
            </button>
            <div v-if="openPopover === 'video-aspect'" class="ms-popover w-56">
              <div class="grid grid-cols-3 gap-1.5">
                <button
                  v-for="option in videoAspectRatioOptions"
                  :key="option"
                  type="button"
                  class="ratio-option"
                  :class="videoAspectRatio === option ? 'ratio-option--active' : ''"
                  @click="selectVideoAspectRatio(option)"
                >
                  <span class="ratio-option-frame" :style="miniFrameStyle(option)"></span>
                  <span>{{ option }}</span>
                </button>
              </div>
            </div>
          </div>

          <div v-if="!hiddenParameterControls.includes('video.resolution')" class="relative" data-popover="video-res">
            <button
              type="button"
              class="ms-chip"
              :aria-expanded="openPopover === 'video-res'"
              :disabled="!!modelLimits.fixedResolution"
              @click="togglePopover('video-res')"
            >
              <span class="ms-chip__key">{{ t('mediaStudio.composer.resolution') }}</span>
              <span class="ms-chip__value">{{ resolution === '4k' ? '4K' : resolution }}</span>
              <Icon v-if="!modelLimits.fixedResolution" name="chevronDown" size="xs" class="text-gray-400" />
            </button>
            <div v-if="openPopover === 'video-res'" class="ms-popover w-44">
              <div class="grid grid-cols-3 gap-1">
                <button
                  v-for="option in resolutionOptions"
                  :key="option"
                  type="button"
                  class="seg-option"
                  :class="resolution === option ? 'seg-option--active' : ''"
                  @click="selectVideoResolution(option)"
                >
                  {{ option === '4k' ? '4K' : option }}
                </button>
              </div>
            </div>
          </div>

          <div v-if="!hiddenParameterControls.includes('video.duration')" class="relative" data-popover="duration">
            <button
              type="button"
              class="ms-chip"
              :aria-expanded="openPopover === 'duration'"
              :disabled="modelLimits.duration.min === modelLimits.duration.max"
              @click="togglePopover('duration')"
            >
              <span class="ms-chip__key">{{ t('mediaStudio.composer.duration') }}</span>
              <span class="ms-chip__value">{{ duration }}s</span>
              <Icon v-if="modelLimits.duration.min !== modelLimits.duration.max" name="chevronDown" size="xs" class="text-gray-400" />
            </button>
            <div v-if="openPopover === 'duration'" class="ms-popover w-56">
              <div class="grid grid-cols-5 gap-1">
                <button
                  v-for="option in durationOptions"
                  :key="option"
                  type="button"
                  class="seg-option"
                  :class="duration === option ? 'seg-option--active' : ''"
                  @click="selectDuration(option)"
                >
                  {{ option }}s
                </button>
              </div>
            </div>
          </div>
        </template>

        <!-- Chat mode context pill + reasoning effort selector -->
        <template v-if="selectedModeId === 'chat'">
          <button
            type="button"
            class="ms-chip"
            :class="chatIncludeHistory ? '!border-primary-300 !bg-primary-50/70 dark:!border-primary-500/40 dark:!bg-primary-500/15' : ''"
            :title="t('mediaStudio.chat.includeHistoryHint')"
            @click="emit('update:chatIncludeHistory', !chatIncludeHistory)"
          >
            <Icon name="chat" size="xs" :class="chatIncludeHistory ? 'text-primary-600 dark:text-primary-400' : 'text-gray-400'" />
            <span class="ms-chip__value">
              {{ chatIncludeHistory
                ? (activeChatTurnCount > 0 ? t('mediaStudio.chat.multiTurnCount', { count: activeChatTurnCount }) : t('mediaStudio.chat.multiTurn'))
                : t('mediaStudio.chat.singleTurn') }}
            </span>
          </button>

          <div class="relative" data-popover="reasoning">
            <button
              type="button"
              class="ms-chip"
              :class="chatReasoningEffort ? '!border-primary-300 !bg-primary-50/70 dark:!border-primary-500/40 dark:!bg-primary-500/15' : ''"
              :aria-expanded="openPopover === 'reasoning'"
              :title="t('mediaStudio.chat.reasoningEffort')"
              data-testid="chat-reasoning-trigger"
              @click="togglePopover('reasoning')"
            >
              <Icon name="brain" size="xs" :class="chatReasoningEffort ? 'text-primary-600 dark:text-primary-400' : 'text-gray-400'" />
              <span class="ms-chip__key max-sm:sr-only">{{ t('mediaStudio.chat.reasoningEffort') }}</span>
              <span class="ms-chip__value">{{ reasoningEffortLabel(chatReasoningEffort) }}</span>
              <Icon name="chevronDown" size="xs" class="text-gray-400" />
            </button>
            <div v-if="openPopover === 'reasoning'" class="ms-popover w-52 max-sm:!left-auto max-sm:right-0" data-testid="chat-reasoning-popover">
              <p class="mb-2 text-[11px] font-semibold uppercase tracking-wider text-gray-400 dark:text-gray-500">
                {{ t('mediaStudio.chat.reasoningEffort') }}
              </p>
              <div class="grid grid-cols-2 gap-1">
                <button
                  v-for="option in reasoningEffortOptions"
                  :key="option || 'default'"
                  type="button"
                  class="seg-option px-2"
                  :class="chatReasoningEffort === option ? 'seg-option--active' : ''"
                  :data-testid="`chat-reasoning-option-${option || 'default'}`"
                  @click="selectReasoningEffort(option)"
                >
                  {{ reasoningEffortLabel(option) }}
                </button>
              </div>
            </div>
          </div>
        </template>

        <!-- Advanced parameters popover (low-frequency + GPTImageOutput + attributeFields + chat settings) -->
        <MediaStudioAdvancedParamsPopover
          :selected-mode-id="selectedModeId"
          :quality="quality"
          :complexity="complexity"
          :image-output="imageOutput"
          :image-output-supported="imageOutputSupported"
          :image-attachments-count="imageAttachments.length"
          :image-quality-options="imageQualityOptions"
          :image-complexity-options="imageComplexityOptions"
          :attribute-fields="attributeFields"
          :attribute-values="attributeValues"
          :hidden-parameter-controls="hiddenParameterControls"
          :chat-system-prompt="chatSystemPrompt"
          :chat-temperature="chatTemperature"
          :chat-max-tokens="chatMaxTokens"
          :chat-include-history="chatIncludeHistory"
          @update:quality="emit('update:quality', $event)"
          @update:complexity="emit('update:complexity', $event)"
          @update:image-output="emit('update:imageOutput', $event)"
          @update:attribute="emit('update:attribute', $event)"
          @update:chat-system-prompt="emit('update:chatSystemPrompt', $event)"
          @update:chat-temperature="emit('update:chatTemperature', $event)"
          @update:chat-max-tokens="emit('update:chatMaxTokens', $event)"
          @update:chat-include-history="emit('update:chatIncludeHistory', $event)"
        />

        <!-- Right side: estimate + primary Teal send / stop button -->
        <div class="ml-auto flex items-center gap-2.5">
          <template v-if="selectedModeId !== 'chat'">
            <span v-if="estimateLoading" class="text-xs text-gray-400 dark:text-gray-500">
              {{ t('mediaStudio.composer.estimate.loading') }}
            </span>
            <span
              v-else-if="estimateError && !missingPrice"
              class="max-w-52 truncate text-xs text-red-600 dark:text-red-300"
              :title="estimateError"
            >
              {{ t('mediaStudio.composer.estimate.failed', { message: estimateError }) }}
            </span>
            <span
              v-else-if="estimatedCost !== null"
              class="rounded-full bg-primary-50 px-2.5 py-1 text-xs font-medium text-primary-700 dark:bg-primary-500/15 dark:text-primary-300"
            >
              {{ modelLimits.videoResolutions?.length && selectedModeId === 'video'
                ? t('mediaStudio.composer.estimate.reservation', { amount: formatMediaStudioCost(estimatedCost, estimatedCurrency) })
                : t('mediaStudio.composer.estimate.value', { amount: formatMediaStudioCost(estimatedCost, estimatedCurrency) }) }}
            </span>
          </template>

          <button
            v-if="selectedModeId === 'chat' && isChatStreaming"
            type="button"
            class="flex h-9 w-9 items-center justify-center rounded-full bg-red-500 text-white shadow-sm transition hover:bg-red-600"
            :aria-label="t('mediaStudio.chat.stop')"
            :title="t('mediaStudio.chat.stop')"
            data-testid="chat-stop-button"
            @click="emit('stopChat')"
          >
            <span class="h-3 w-3 rounded-[2px] bg-white"></span>
          </button>

          <button
            v-else
            type="button"
            class="flex h-9 w-9 items-center justify-center rounded-full transition"
            :class="canSubmit
              ? 'bg-primary-500 text-white shadow-glow hover:bg-primary-600'
              : 'bg-gray-200 text-gray-400 dark:bg-dark-700 dark:text-gray-500'"
            :aria-label="selectedModeId === 'chat' ? t('mediaStudio.chat.send') : t('mediaStudio.composer.send')"
            :disabled="!canSubmit"
            data-testid="composer-submit-button"
            @click="emit('submit')"
          >
            <Icon :name="submitting ? 'refresh' : 'arrowUp'" size="sm" :class="submitting ? 'animate-spin' : ''" />
          </button>
        </div>
      </div>

      <!-- Empty groups / reload models helper -->
      <div v-if="!loadingGroups && groupOptions.length === 0" class="mt-2 flex items-center gap-2 px-1 text-xs text-gray-500 dark:text-gray-400">
        <span>{{ t('mediaStudio.composer.noGroups') }}</span>
        <button type="button" class="font-medium text-primary-600 underline underline-offset-4 dark:text-primary-400" @click="emit('reloadGroups')">
          {{ t('mediaStudio.composer.reload') }}
        </button>
      </div>
      <div v-else-if="!loadingModels && modelLoadError" class="mt-2 flex items-center gap-2 px-1 text-xs text-gray-500 dark:text-gray-400">
        <span>{{ t('mediaStudio.composer.manualModelHint') }}</span>
        <button type="button" class="font-medium text-primary-600 underline underline-offset-4 dark:text-primary-400" @click="emit('reloadModels')">
          {{ t('mediaStudio.composer.reload') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import MediaStudioDocumentCard from './MediaStudioDocumentCard.vue'
import MediaStudioReferenceLink from './MediaStudioReferenceLink.vue'
import { videoDraftIssue } from '../composables/useMediaStudioAttachments'
import { MEDIA_STUDIO_MEDIA_KINDS } from '../../data/datasources/mediaStudioDatasource'
import type { MediaStudioChatDocument } from '../../data/datasources/mediaStudioChatDocuments'
import MediaStudioAdvancedParamsPopover from '@/features/media-studio/presentation/widgets/MediaStudioAdvancedParamsPopover.vue'
import type { GPTImageOutputOptions } from '@/core/utils/gptImageOutput'
import type {
  MediaStudioGroupOption,
  MediaStudioMediaType,
  MediaStudioParameterControl,
  MediaStudioReasoningEffort,
  MediaStudioResolvedLimits,
  MediaStudioVideoAspectRatio,
  MediaStudioVideoResolution,
  ModelAttributeField,
  ModelAttributeValues,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import type {
  MediaStudioAttachmentRejection,
  MediaStudioImageAttachment,
  MediaStudioImageAttachmentLimits,
  MediaStudioReferenceAttachment,
  MediaStudioReferenceLimits,
} from '@/features/media-studio/presentation/composables/useMediaStudioAttachments'
import type {
  MediaStudioImageAspectRatio,
  MediaStudioImageResolution,
  MediaStudioModelOption,
  MediaStudioParameterOption,
} from '@/features/media-studio/presentation/composables/useMediaStudioController'
import type { MediaStudioMode, MediaStudioModeId } from '@/features/media-studio/presentation/composables/useMediaStudioPreview'
import { formatMediaStudioCost, ratioNumber } from '@/features/media-studio/presentation/utils/mediaStudioFormatters'

const props = defineProps<{
  modes: MediaStudioMode[]
  selectedModeId: MediaStudioModeId
  prompt: string
  selectedGroupId: number
  model: string
  modelSelectionLocked: boolean
  imageResolution: MediaStudioImageResolution
  imageAspectRatio: MediaStudioImageAspectRatio
  customImageAspectRatios: string[]
  quality: string
  complexity?: 'low' | 'medium' | 'high'
  imageOutput?: GPTImageOutputOptions
  imageOutputSupported?: boolean
  count: number
  resolution: MediaStudioVideoResolution
  videoAspectRatio: MediaStudioVideoAspectRatio
  duration: number
  chatgptAppImages?: boolean
  imageQualityOptions: MediaStudioParameterOption[]
  imageComplexityOptions?: readonly ('low' | 'medium' | 'high')[]
  groupOptions: MediaStudioGroupOption[]
  loadingGroups: boolean
  groupLoadError: string
  imageAttachments: MediaStudioImageAttachment[]
  chatDocuments: MediaStudioChatDocument[]
  imageAttachmentLimits: MediaStudioImageAttachmentLimits
  referenceAttachments: MediaStudioReferenceAttachment[]
  referenceLimits: MediaStudioReferenceLimits
  modelLimits: MediaStudioResolvedLimits
  attachmentRejection: MediaStudioAttachmentRejection | null
  modelOptions: MediaStudioModelOption[]
  attributeFields: ModelAttributeField[]
  attributeValues: ModelAttributeValues
  hiddenParameterControls: MediaStudioParameterControl[]
  loadingModels: boolean
  modelLoadError: string
  canSubmit: boolean
  submitting: boolean
  submitError: string
  estimatedCost: number | null
  estimatedCurrency: string
  estimateLoading: boolean
  estimateError: string
  canUpload: boolean
  uploadAccept: string
  uploadHint: string
  uploadBadge: string
  chatSystemPrompt: string
  chatTemperature: number | null
  chatMaxTokens: number | null
  chatReasoningEffort: MediaStudioReasoningEffort
  chatIncludeHistory: boolean
  activeChatTurnCount: number
  isChatStreaming: boolean
}>()

const missingPrice = computed(() => /(?:image|video) price is not configured/i.test(props.estimateError))

const emit = defineEmits<{
  'update:prompt': [value: string]
  'update:selectedGroupId': [value: number]
  'update:model': [value: string]
  'update:imageResolution': [value: MediaStudioImageResolution]
  'update:imageAspectRatio': [value: MediaStudioImageAspectRatio]
  'update:quality': [value: string]
  'update:complexity': [value: 'low' | 'medium' | 'high']
  'update:imageOutput': [value: GPTImageOutputOptions]
  'update:count': [value: number]
  'update:resolution': [value: MediaStudioVideoResolution]
  'update:videoAspectRatio': [value: MediaStudioVideoAspectRatio]
  'update:duration': [value: number]
  'update:attribute': [payload: { key: string; value: string | number | boolean | undefined }]
  'update:chatSystemPrompt': [value: string]
  'update:chatTemperature': [value: number | null]
  'update:chatMaxTokens': [value: number | null]
  'update:chatReasoningEffort': [value: MediaStudioReasoningEffort]
  'update:chatIncludeHistory': [value: boolean]
  selectMode: [id: MediaStudioModeId]
  openCustomAspectDialog: []
  addFiles: [files: File[]]
  addReferenceLink: [attachment: MediaStudioReferenceAttachment]
  removeImageAttachment: [id: string]
  removeChatDocument: [id: string]
  removeReferenceAttachment: [id: string]
  retryReferenceUpload: [id: string]
  reloadGroups: []
  reloadModels: []
  submit: []
  stopChat: []
}>()

const { t } = useI18n()
const linkMode = computed(() => props.selectedModeId === 'video' && props.modelLimits.referenceURLsOnly)
const referenceRules = computed(() => MEDIA_STUDIO_MEDIA_KINDS
  .filter(kind => props.referenceLimits.enabled.includes(kind))
  .map(kind => ({
    kind,
    used: props.referenceAttachments.filter(item => item.kind === kind).length,
    max: props.modelLimits.maxFiles[kind],
    min: props.modelLimits.minFiles[kind],
    formats: props.modelLimits.mimeTypes[kind].join(', '),
  })))
const referenceCapacity = computed(() => referenceRules.value.reduce((count, rule) => count + rule.max, 0))
const promptLength = computed(() => Array.from(props.prompt.trim()).length)
const limitWarning = computed(() => {
  const limits = props.modelLimits
  if (promptLength.value > limits.maxPromptChars) return t('mediaStudio.composer.link.promptTooLong', { limit: limits.maxPromptChars })
  switch (videoDraftIssue(limits, props.referenceAttachments)) {
    case 'duration': return t('mediaStudio.composer.link.invalidDuration')
    case 'resolution': return t('mediaStudio.composer.link.invalidResolution')
    case 'visual': return t('mediaStudio.composer.link.visualRequired')
    case 'conflict': return t('mediaStudio.composer.link.conflict')
    case 'minimum': {
      const rule = referenceRules.value.find(item => item.used < item.min)
      if (!rule) return t('mediaStudio.composer.link.conflict')
      return t('mediaStudio.composer.link.required', { kind: attachmentTypeLabel(rule.kind), count: rule.min })
    }
    case 'incompatible': return t('mediaStudio.composer.link.incompatible')
    default: return ''
  }
})
const textareaRef = ref<HTMLTextAreaElement | null>(null)
const fileInputRef = ref<HTMLInputElement | null>(null)
const openPopover = ref<'' | 'aspect' | 'resolution' | 'count' | 'video-aspect' | 'video-res' | 'duration' | 'reasoning'>('')

const countOptions = [1, 2, 3, 4]
const reasoningEffortOptions: MediaStudioReasoningEffort[] = ['', 'low', 'medium', 'high', 'xhigh', 'max']
const imageResolutionOptions: MediaStudioImageResolution[] = ['1K', '2K', '4K']
const imageAspectRatioOptions: MediaStudioImageAspectRatio[] = ['1:1', '3:2', '2:3', '4:3', '3:4', '16:9', '9:16']
const resolutionOptions = computed<MediaStudioVideoResolution[]>(() =>
  props.modelLimits.providerResolutions ?? props.modelLimits.videoResolutions ?? ['480p', '720p', '1080p']
)
const videoAspectRatioOptions = computed<MediaStudioVideoAspectRatio[]>(() => props.modelLimits.aspectRatios ?? ['16:9', '9:16', '1:1', '4:3', '3:4'])

const durationOptions = computed(() => {
  const { min, max } = props.modelLimits.duration
  const options: number[] = []
  for (let value = min; value <= max; value += 1) options.push(value)
  return options
})

const promptPlaceholder = computed(() => {
  if (props.selectedModeId === 'video') return t('mediaStudio.composer.videoPlaceholder')
  if (props.selectedModeId === 'chat') return t('mediaStudio.chat.placeholder')
  return t('mediaStudio.composer.placeholder')
})

const attachmentErrorText = computed(() => {
  const rejection = props.attachmentRejection
  if (!rejection) return ''
  return t(`mediaStudio.composer.upload.rejections.${rejection.reason}`, {
    name: rejection.name,
    limit: rejection.limit,
  })
})

function attachmentTypeLabel(kind: MediaStudioMediaType) {
  return t(`mediaStudio.composer.attachmentType.${kind}`)
}

function aspectRatioLabel(value: string): string {
  return value.startsWith('custom:') ? value.slice('custom:'.length) : value
}

function miniFrameStyle(value: string) {
  const ratio = ratioNumber(value, '1:1')
  const maxDim = 14
  if (ratio >= 1) {
    return { width: `${maxDim}px`, height: `${Math.max(6, Math.round(maxDim / ratio))}px` }
  }
  return { height: `${maxDim}px`, width: `${Math.max(6, Math.round(maxDim * ratio))}px` }
}

function togglePopover(name: typeof openPopover.value) {
  openPopover.value = openPopover.value === name ? '' : name
}

function selectImageAspectRatio(value: MediaStudioImageAspectRatio) {
  emit('update:imageAspectRatio', value)
  openPopover.value = ''
}

function selectImageResolution(value: MediaStudioImageResolution) {
  emit('update:imageResolution', value)
  openPopover.value = ''
}

function selectCount(value: number) {
  emit('update:count', value)
  openPopover.value = ''
}

function selectVideoAspectRatio(value: MediaStudioVideoAspectRatio) {
  emit('update:videoAspectRatio', value)
  openPopover.value = ''
}

function selectVideoResolution(value: MediaStudioVideoResolution) {
  emit('update:resolution', value)
  openPopover.value = ''
}

function selectDuration(value: number) {
  emit('update:duration', value)
  openPopover.value = ''
}

function selectReasoningEffort(value: MediaStudioReasoningEffort) {
  emit('update:chatReasoningEffort', value)
  openPopover.value = ''
}

function reasoningEffortLabel(value: MediaStudioReasoningEffort): string {
  return t(`mediaStudio.chat.reasoningLevels.${value || 'default'}`)
}

function openCustomAspectDialog() {
  openPopover.value = ''
  emit('openCustomAspectDialog')
}

function autoResizeTextarea() {
  const el = textareaRef.value
  if (!el) return
  if (!el.value && props.selectedModeId === 'chat') {
    el.style.height = el.clientWidth < 480 ? '60px' : '44px'
    return
  }
  el.style.height = 'auto'
  el.style.height = `${Math.min(160, Math.max(44, el.scrollHeight))}px`
}

function handlePromptInput(event: Event) {
  emit('update:prompt', (event.target as HTMLTextAreaElement).value)
  autoResizeTextarea()
}

function handleKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key !== 'Enter') return
  if (props.selectedModeId === 'chat') {
    if (!event.shiftKey) {
      event.preventDefault()
      if (props.canSubmit) emit('submit')
    }
    return
  }
  if (event.metaKey || event.ctrlKey) {
    event.preventDefault()
    if (props.canSubmit) emit('submit')
  }
}

function handleFileInput(event: Event) {
  const input = event.target as HTMLInputElement
  emit('addFiles', Array.from(input.files || []))
  input.value = ''
}

function focusInput() {
  void nextTick(() => {
    textareaRef.value?.focus()
    autoResizeTextarea()
  })
}

defineExpose({ focusInput })

watch([() => props.prompt, () => props.selectedModeId], () => {
  void nextTick(autoResizeTextarea)
})

function closeOnOutsidePointer(event: PointerEvent) {
  if (!openPopover.value) return
  const target = event.target as HTMLElement | null
  if (target?.closest('[data-popover]')) return
  openPopover.value = ''
}

function closeOnEscape(event: KeyboardEvent) {
  if (event.key === 'Escape') openPopover.value = ''
}

onMounted(() => {
  autoResizeTextarea()
  window.addEventListener('resize', autoResizeTextarea)
  document.addEventListener('pointerdown', closeOnOutsidePointer)
  document.addEventListener('keydown', closeOnEscape)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', autoResizeTextarea)
  document.removeEventListener('pointerdown', closeOnOutsidePointer)
  document.removeEventListener('keydown', closeOnEscape)
})
</script>

<style scoped>
.ms-icon-btn {
  @apply inline-flex h-9 w-9 items-center justify-center rounded-xl border border-gray-200 bg-white text-gray-700 shadow-sm transition hover:border-primary-300 hover:bg-gray-50 hover:text-primary-600 dark:border-dark-700 dark:bg-dark-900 dark:text-gray-200 dark:hover:border-primary-500/40 dark:hover:bg-dark-800 dark:hover:text-primary-300;
}

.ms-chip {
  @apply inline-flex h-9 items-center gap-1.5 rounded-xl border border-gray-200 bg-white px-2.5 text-xs font-medium text-gray-700 shadow-sm transition-colors hover:border-primary-300 hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-900 dark:text-gray-200 dark:hover:border-primary-500/40 dark:hover:bg-dark-800;
}

.ms-chip__key {
  @apply text-xs font-normal text-gray-500 dark:text-gray-400;
}

.ms-chip__value {
  @apply text-xs font-medium text-gray-900 dark:text-white;
}

.ms-popover {
  @apply absolute bottom-12 left-0 z-30 rounded-2xl border border-gray-200 bg-white p-2.5 shadow-xl shadow-gray-900/15 dark:border-dark-700 dark:bg-dark-900 dark:shadow-black/40;
}

.ratio-mini-frame {
  @apply inline-block shrink-0 rounded-[2px] border-[1.5px] border-primary-500 bg-primary-500/15;
}

.ratio-option {
  @apply flex flex-col items-center justify-center gap-1 rounded-xl border border-gray-200 px-1.5 py-2 text-[11px] font-medium text-gray-600 transition hover:border-primary-300 hover:bg-gray-50 dark:border-dark-700 dark:text-gray-300 dark:hover:border-primary-500/40 dark:hover:bg-dark-800;
}

.ratio-option--active {
  @apply border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-500/15 dark:text-primary-300;
}

.ratio-option-frame {
  @apply inline-block rounded-[2px] border-[1.5px] border-current opacity-80;
}

.seg-option {
  @apply rounded-lg border border-gray-200 py-1.5 text-center text-xs font-medium text-gray-700 transition hover:border-primary-300 hover:bg-gray-50 dark:border-dark-700 dark:text-gray-200 dark:hover:border-primary-500/40 dark:hover:bg-dark-800;
}

.seg-option--active {
  @apply border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-500/15 dark:text-primary-300;
}
</style>
