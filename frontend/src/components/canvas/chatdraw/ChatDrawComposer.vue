<template>
  <div
    class="night-image-composer relative mx-auto w-full max-w-[860px]"
    @dragenter.prevent="onOuterDragEnter"
    @dragover.prevent="onOuterDragOver"
    @dragleave="onDragLeave"
    @drop.prevent="onDrop"
  >
    <form
      class="pollo-omni-box"
      @submit.prevent="submit"
      @click="focus"
    >
      <slot />
      <StudioSlashMenu
        ref="slashMenu"
        :model-value="draftText"
        mode="image"
        :can-polish="polishEnabled && canPolish"
        :disabled="busy"
        @insert-prompt="onSlashPrompt"
        @action="onSlashAction"
      />
      <!-- 参考图缩略条(已上传参考图时展示，支持拖拽排序) -->
      <div v-if="draftRefs.length" class="image-ref-strip flex items-center gap-2 overflow-x-auto pb-1" :title="t('canvasChat.dragReorderHint')" @click.stop>
        <div
          v-for="(r, i) in draftRefs"
          :key="r.url"
          draggable="true"
          class="group relative h-[68px] w-[76px] shrink-0 cursor-grab overflow-hidden rounded-xl border bg-[var(--st-panel-soft)] shadow-sm active:cursor-grabbing"
          :class="dragOverRefIdx === i && dragRefIdx !== i ? 'border-[var(--st-accent)] ring-2 ring-[var(--st-accent-soft)]' : 'border-[var(--st-border)]'"
          @dragstart="onRefDragStart(i, $event)"
          @dragover.prevent.stop="onRefDragOver(i)"
          @dragleave="onRefDragLeave(i)"
          @drop.prevent.stop="onRefDropReorder(i)"
          @dragend="onRefDragEnd"
        >
          <span class="pointer-events-none absolute left-1 top-1 z-[1] rounded bg-slate-950/75 px-1 text-[9.5px] font-bold tabular-nums text-white">#{{ i + 1 }}</span>
          <button type="button" class="block h-full w-full cursor-zoom-in" :aria-label="t('canvasChat.refN', { n: i + 1 })" @click="emit('preview', r.url)">
            <img :src="r.url" class="h-full w-full object-cover" draggable="false" :alt="t('canvasChat.refN', { n: i + 1 })" />
          </button>
          <button
            type="button"
            class="absolute bottom-0.5 left-0.5 flex h-8 w-8 items-center justify-center rounded-full bg-slate-900/75 text-white shadow transition-opacity hover:bg-violet-600 focus-visible:opacity-100 sm:opacity-0 sm:group-hover:opacity-100"
            :aria-label="t('canvasChat.editRef')"
            :title="t('canvasChat.editRef')"
            @click.stop="openRefEditor(i, r.url)"
          ><Icon name="edit" size="xs" /></button>
          <button
            type="button"
            class="absolute right-0.5 top-0.5 flex h-8 w-8 items-center justify-center rounded-full bg-slate-900/75 text-white shadow transition-opacity hover:bg-red-600 focus-visible:opacity-100 sm:opacity-0 sm:group-hover:opacity-100"
            :aria-label="t('canvasChat.removeRef')"
            :title="t('canvasChat.removeRef')"
            @click="removeDraftRef(i)"
          ><Icon name="x" size="xs" /></button>
        </div>
        <button
          v-if="draftRefs.length < MAX_REFS"
          type="button"
          class="pollo-ref-slot !h-14 !w-14 flex-col !gap-0.5"
          :aria-label="t('canvasChat.addRef')"
          :title="t('canvasChat.addRef')"
          @click="pickFiles"
        ><Icon name="plus" size="xs" /><span class="text-[10px] tabular-nums">{{ draftRefs.length }}/{{ MAX_REFS }}</span></button>
      </div>

      <!-- 有参考图时的「锁定参考图 + 快捷改图」胶囊条 -->
      <div v-if="draftRefs.length" class="flex items-center gap-1.5 overflow-x-auto pb-0.5 scrollbar-hide" @click.stop>
        <button
          type="button"
          class="inline-flex h-6 shrink-0 items-center gap-1 rounded-full border px-2.5 text-[11px] font-semibold transition-colors"
          :class="lockDraftRefs
            ? 'border-[var(--st-accent-border)] bg-[var(--st-accent-soft)] text-[var(--st-accent-text)]'
            : 'border-[var(--st-border)] bg-[var(--st-surface)] text-[var(--st-text-soft)] hover:border-[var(--st-accent-border)] hover:text-[var(--st-text)]'"
          data-testid="image-lock-refs"
          :aria-pressed="lockDraftRefs"
          :title="t('canvasChat.lockRefsHint')"
          @click="toggleLockRefs"
        >
          <Icon name="lock" size="xs" aria-hidden="true" />
          <span>{{ t(lockDraftRefs ? 'canvasChat.refsLocked' : 'canvasChat.lockRefs') }}</span>
        </button>
        <span class="shrink-0 text-[11px] font-medium text-[var(--st-muted)]">{{ t('canvasChat.quickEditLabel') }}</span>
        <button
          v-for="chip in QUICK_EDIT_CHIPS"
          :key="chip.id"
          type="button"
          class="inline-flex h-6 shrink-0 items-center rounded-full border border-[var(--st-border)] bg-[var(--st-surface)] px-2.5 text-[11px] font-medium text-[var(--st-text-soft)] transition-colors hover:border-[var(--st-accent-border)] hover:bg-[var(--st-accent-soft)] hover:text-[var(--st-accent-text)]"
          @click="applyQuickEdit(t(chip.promptKey))"
        >{{ t(chip.labelKey) }}</button>
      </div>

      <!-- 已选画面配方标签 -->
      <div v-if="recipeIds.length" class="flex flex-wrap items-center gap-1.5" @click.stop>
        <button
          v-for="rid in recipeIds"
          :key="rid"
          type="button"
          class="inline-flex h-6 items-center gap-1 rounded-full border border-[var(--st-accent-border)] bg-[var(--st-accent-soft)] px-2.5 text-[11px] font-semibold text-[var(--st-accent-text)] transition-opacity hover:opacity-85"
          :title="t('common.delete')"
          @click="removeRecipe(rid)"
        >
          <span>{{ t(resolveRecipeLabelKey(rid)) }}</span>
          <Icon name="x" size="xs" aria-hidden="true" />
        </button>
      </div>

      <!-- Pollo 顶部:左侧虚线 + 参考图槽 + 右侧无框提示词输入 -->
      <div class="pollo-omni-top">
        <button
          v-if="!draftRefs.length && !imageCaps"
          type="button"
          class="pollo-ref-slot"
          :disabled="draftRefs.length >= MAX_REFS"
          :aria-label="t('canvasChat.addRef')"
          :title="t('canvasChat.addRef')"
          @click.stop="pickFiles"
        ><Icon name="plus" size="md" /></button>

        <textarea
          ref="inputEl"
          v-model="draftText"
          rows="2"
          :maxlength="Math.min(4000, imageCaps?.prompt_max || 4000)"
          :aria-label="t('imageStudio.prompt')"
          :placeholder="draftRefs.length ? t('canvasChat.placeholderWithRefs') : t('canvasChat.placeholder')"
          class="max-h-[9rem] min-h-[3.5rem] w-full flex-1 resize-none overflow-y-hidden bg-transparent px-0.5 py-1 text-[14.5px] leading-[1.55] text-[var(--st-text)] outline-none placeholder:text-[var(--st-muted)] max-sm:text-base"
          @keydown="onKeydown"
          @paste="onPaste"
          @input="autoGrow"
        ></textarea>
        <div class="image-inspiration" @click.stop>
          <StudioStyleRecipePicker v-model="recipeIds" :disabled="busy" />
          <StudioPromptPicker testid="image-prompt-picker" :disabled="busy" @pick="insertPromptFromPicker" />
        </div>
      </div>

      <!-- Pollo 底部单行内联工具栏 -->
      <div class="image-composer-actions pollo-omni-bar" @click.stop>
        <button
          type="button"
          class="pollo-mode-pill image-mode"
          :disabled="!!imageCaps"
          :class="{ 'is-active': draftRefs.length > 0 }"
          :title="t('canvasChat.addRef')"
          @click="pickFiles"
        >
          <Icon :name="draftRefs.length ? 'inbox' : 'edit'" size="xs" aria-hidden="true" />
          <span>{{ t(draftRefs.length ? 'imageStudio.modeImage2Image' : 'imageStudio.modeText2Image') }}</span>
        </button>

        <span class="pollo-sep" aria-hidden="true"></span>

        <ChatDrawToolbarSelect
          class="image-model"
          hide-label-on-mobile
          :model-value="selectedModel"
          :options="modelOptions"
          :label="t('imageStudio.model')"
          :empty-text="t('imageStudio.noImageModels')"
          @change="setModel"
        />
        <div v-if="!models.length" class="flex min-h-8 items-center gap-2 rounded-lg border border-amber-300/60 bg-amber-50 px-2 text-[11px] text-amber-800 dark:border-amber-800/60 dark:bg-amber-950/30 dark:text-amber-200" role="alert">
          <span class="max-w-52 truncate">{{ t('imageStudio.noModelsRecovery') }}</span>
          <button type="button" class="shrink-0 font-semibold underline" @click="retryInit">{{ t('imageStudio.retryInit') }}</button>
        </div>

        <span class="pollo-sep" aria-hidden="true"></span>

        <!-- 参数折叠摘要胶囊 (1:1 / 1K / 高清 / 1 ⇌) -->
        <div ref="settingsAnchor" class="image-output relative min-w-0" @keydown.esc="onSettingsEscape">
          <button
            ref="settingsButton"
            type="button"
            class="pollo-inline-btn"
            :class="{ 'is-active': settingsOpen }"
            :title="`${t('canvasChat.settings')}: ${settingsSummary}`"
            :aria-label="`${t('canvasChat.settings')}: ${settingsSummary}`"
            :aria-expanded="settingsOpen"
            @click="settingsOpen = !settingsOpen"
          >
            <span class="truncate">{{ polloCompactSummary }}</span>
            <Icon name="slidersHorizontal" size="xs" class="shrink-0" aria-hidden="true" />
          </button>

          <component
            :is="mobile ? 'dialog' : 'div'"
            v-if="settingsOpen"
            ref="panel"
            :role="mobile ? 'dialog' : 'group'"
            :aria-modal="mobile || undefined"
            :style="mobile ? undefined : { maxHeight: `${settingsMaxHeight}px` }"
            :aria-label="t('canvasChat.settings')"
            class="chat-draw-settings overflow-y-auto space-y-3"
            :class="mobile ? 'studio-sheet' : ['absolute left-0 z-50 w-[min(25rem,calc(100vw-2.5rem))] rounded-2xl border border-[var(--st-border)] bg-[var(--st-dock-bg)] p-3 shadow-[var(--st-dock-shadow)]', settingsOpenUp ? 'bottom-[calc(100%+0.6rem)]' : 'top-[calc(100%+0.6rem)]']"
            @cancel.prevent="settingsOpen = false"
            @click.self="mobile && (settingsOpen = false)"
          >
            <div v-if="mobile" class="studio-sheet-title sticky top-0 z-10 bg-[var(--st-panel-solid)]">
              <strong>{{ t('canvasChat.imageSettings') }}</strong>
              <button type="button" class="studio-btn studio-btn--ghost" @click="settingsOpen = false">{{ t('common.close') }}</button>
            </div>
            <section :class="{ 'px-4': mobile }">
              <h3 v-if="!mobile" class="mb-2 text-xs font-bold text-[var(--st-muted)]">{{ t('canvasChat.imageSettings') }}</h3>
              <div class="flex flex-wrap items-center gap-2">
                <ChatDrawToolbarSelect :model-value="ratio" :options="ratioOptions" :label="t('canvas.aspectRatio')" @change="setRatio" />
              </div>
              <div class="mt-3 space-y-3">
                <div v-if="format !== 'svg'">
                  <div class="mb-1.5 flex items-center justify-between text-xs font-semibold text-[var(--st-muted)]">
                    <span>{{ t('canvasChat.resolution') }}</span>
                    <span v-if="requestedSize !== 'auto'" class="tabular-nums">{{ requestedSize.replace('x', ' × ') }}</span>
                  </div>
                  <div class="grid grid-cols-4 gap-1.5" role="group" :aria-label="t('canvasChat.resolution')">
                    <button
                      v-for="option in resolutionOptions"
                      :key="option.value"
                      type="button"
                      class="min-h-9 rounded-lg border px-1 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--st-focus)] disabled:cursor-not-allowed disabled:opacity-50"
                      :class="displayResolution === option.value
                        ? 'border-[var(--st-accent-border)] [background:var(--st-cta-gradient)] text-[var(--st-accent-on)] shadow-sm'
                        : 'border-[var(--st-border)] bg-[var(--st-panel)] text-[var(--st-text-soft)] hover:border-[var(--st-border-strong)]'"
                      :disabled="isGrok && option.value === '4k'"
                      :aria-pressed="displayResolution === option.value"
                      @click="setResolution(option.value)"
                    >{{ option.label }}</button>
                  </div>
                  <p v-if="ratio === 'auto'" class="mt-1.5 text-xs text-[var(--st-muted)]">{{ t('canvasChat.fixedSizeRatio') }}</p>
                  <p v-if="isGrok" class="mt-1.5 text-xs text-[var(--st-muted)]">{{ t('canvasChat.grokResolutionLimit') }}</p>
                  <p v-else-if="selectedResolution === '2k' || selectedResolution === '4k'" class="mt-1.5 text-xs text-[var(--st-muted)]">{{ t('canvasChat.resolutionHint') }}</p>
                </div>
                <p v-if="imageCaps" class="text-xs text-[var(--st-muted)]">{{ t('imageStudio.textOnlyHint') }}</p>
                <div v-else>
                  <div class="mb-1.5 text-[11px] font-semibold text-[var(--st-muted)]">{{ t('imageStudio.quality') }}</div>
                  <div class="grid grid-cols-4 gap-1.5">
                    <button
                      v-for="option in qualityOptions"
                      :key="option.value"
                      type="button"
                      class="h-8 rounded-lg border px-2 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--st-focus)]"
                      :class="quality === option.value
                        ?'border-[var(--st-accent-border)] [background:var(--st-cta-gradient)] text-[var(--st-accent-on)] shadow-sm'
                        :'border-[var(--st-border)] bg-[var(--st-panel)] text-[var(--st-text-soft)] hover:border-[var(--st-border-strong)]'"
                      :aria-pressed="quality === option.value"
                      @click="setQuality(option.value)"
                    >{{ option.label }}</button>
                  </div>
                </div>
                <div v-if="!singleOutput && !imageCaps">
                  <div class="mb-1.5 text-[11px] font-semibold text-[var(--st-muted)]">{{ t('canvasChat.count') }}</div>
                  <div class="grid grid-cols-4 gap-1.5">
                    <button
                      v-for="n in CHAT_COUNTS"
                      :key="n"
                      type="button"
                      class="h-8 rounded-lg border px-2 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--st-focus)]"
                      :class="count === n
                        ?'border-[var(--st-accent-border)] [background:var(--st-cta-gradient)] text-[var(--st-accent-on)] shadow-sm'
                        :'border-[var(--st-border)] bg-[var(--st-panel)] text-[var(--st-text-soft)] hover:border-[var(--st-border-strong)]'"
                      :aria-pressed="count === n"
                      @click="setCount(n)"
                    >{{ t('canvasChat.countN', { n }) }}</button>
                  </div>
                  <label class="mt-2 flex items-center gap-2 text-xs text-[var(--st-muted)]">
                    <span class="shrink-0">{{ t('canvasChat.customCount') }}</span>
                    <input
                      v-model="countDraft"
                      type="number"
                      min="1"
                      :max="MAX_CHAT_COUNT"
                      step="1"
                      inputmode="numeric"
                      class="h-8 min-w-0 flex-1 rounded-lg border border-[var(--st-border)] bg-[var(--st-panel)] px-2 text-xs text-[var(--st-text-soft)] outline-none focus:border-[var(--st-accent-border)] focus:ring-2 focus:ring-[var(--st-focus)]/30"
                      :aria-label="t('canvasChat.customCount')"
                      @blur="commitCount"
                      @keydown.enter.stop.prevent="commitCount"
                    />
                  </label>
                  <p class="mt-1 text-[10px] text-[var(--st-muted)]">{{ t('canvasChat.customCountHint', { max: MAX_CHAT_COUNT }) }}</p>
                </div>
                <div v-if="!imageCaps">
                  <div class="mb-1.5 text-[11px] font-semibold text-[var(--st-muted)]">{{ t('canvasChat.outputFormat') }}</div>
                  <div class="grid grid-cols-4 gap-1.5">
                    <button
                      v-for="option in formatOptions"
                      :key="option.value"
                      type="button"
                      class="h-8 rounded-lg border px-2 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--st-focus)]"
                      :class="format === option.value
                        ?'border-[var(--st-accent-border)] [background:var(--st-cta-gradient)] text-[var(--st-accent-on)] shadow-sm'
                        :'border-[var(--st-border)] bg-[var(--st-panel)] text-[var(--st-text-soft)] hover:border-[var(--st-border-strong)]'"
                      :aria-pressed="format === option.value"
                      @click="setFormat(option.value)"
                    >{{ option.label }}</button>
                  </div>
                </div>
                <div v-if="format ==='gif'">
                  <div class="mb-1.5 text-[11px] font-semibold text-[var(--st-muted)]">{{ t('canvasChat.gifParams') }}</div>
                  <div class="flex items-center gap-2">
                    <label class="flex flex-1 items-center gap-2 text-xs text-[var(--st-muted)]">
                      <span class="shrink-0">{{ t('canvasChat.gifFrames') }}</span>
                      <input
                        v-model="gifFramesDraft"
                        type="number"
                        :min="GIF_FRAMES_MIN"
                        :max="GIF_FRAMES_MAX"
                        step="1"
                        inputmode="numeric"
                        class="h-8 min-w-0 flex-1 rounded-lg border border-[var(--st-border)] bg-[var(--st-panel)] px-2 text-xs text-[var(--st-text-soft)] outline-none focus:border-[var(--st-accent-border)] focus:ring-2 focus:ring-[var(--st-focus)]/30"
                        :aria-label="t('canvasChat.gifFrames')"
                        @blur="commitGifFrames"
                        @keydown.enter.stop.prevent="commitGifFrames"
                      />
                    </label>
                    <label class="flex flex-1 items-center gap-2 text-xs text-[var(--st-muted)]">
                      <span class="shrink-0">{{ t('canvasChat.gifFrameMs') }}</span>
                      <input
                        v-model="gifFrameMsDraft"
                        type="number"
                        :min="GIF_FRAME_MS_MIN"
                        :max="GIF_FRAME_MS_MAX"
                        step="10"
                        inputmode="numeric"
                        class="h-8 min-w-0 flex-1 rounded-lg border border-[var(--st-border)] bg-[var(--st-panel)] px-2 text-xs text-[var(--st-text-soft)] outline-none focus:border-[var(--st-accent-border)] focus:ring-2 focus:ring-[var(--st-focus)]/30"
                        :aria-label="t('canvasChat.gifFrameMs')"
                        @blur="commitGifFrameMs"
                        @keydown.enter.stop.prevent="commitGifFrameMs"
                      />
                    </label>
                  </div>
                  <p class="mt-1 text-[10px] text-[var(--st-muted)]">{{ t('canvasChat.gifHint') }}</p>
                </div>
                <div v-if="format ==='svg'" class="flex flex-wrap items-center gap-2 text-[10px] text-[var(--st-muted)]">
                  <span>{{ aiKeyId ? t('canvasChat.svgHint') : t('canvasChat.svgNeedKey') }}</span>
                  <button
                    v-if="!aiKeys.length && !aiOptionsLoading"
                    type="button"
                    class="pollo-inline-btn is-active !h-7 !px-2.5 !text-[11px]"
                    :disabled="creatingStudioKey"
                    @click="createStudioDefaultKey"
                  >{{ t(creatingStudioKey ? 'studioChat.quickCreatingKey' : 'studioChat.quickCreateKeyShort') }}</button>
                </div>
              </div>
            </section>
            <section class="border-t border-[var(--st-border)] pt-3" :class="{ 'px-4': mobile }">
              <h3 class="mb-2 text-xs font-bold text-[var(--st-muted)]">{{ t('canvasChat.polishSettings') }}</h3>
              <div class="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  role="switch"
                  :aria-checked="polishEnabled"
                  class="inline-flex h-8 items-center gap-1 rounded-full border px-3 text-xs shadow-sm backdrop-blur transition-colors"
                  :class="polishEnabled
                    ?'border-[var(--st-accent-border)] [background:var(--st-pill-gradient)] text-[var(--st-accent-text)] font-semibold'
                    :'border-[var(--st-border)] bg-[var(--st-panel)]/95 text-[var(--st-text-soft)] hover:border-[var(--st-border-strong)]'"
                  @click="togglePolish"
                ><Icon name="sparkles" size="xs" />{{ t('canvasChat.polish') }}</button>
                <template v-if="polishEnabled">
                  <button
                    v-if="!aiKeys.length && !aiOptionsLoading"
                    type="button"
                    class="pollo-inline-btn is-active"
                    :disabled="creatingStudioKey"
                    @click="createStudioDefaultKey"
                  >
                    <Icon name="plus" size="xs" aria-hidden="true" />
                    <span>{{ t(creatingStudioKey ? 'studioChat.quickCreatingKey' : 'studioChat.quickCreateKey') }}</span>
                  </button>
                  <template v-else>
                    <ChatDrawToolbarSelect :model-value="aiKeyId" :options="keyOptions" :label="t('canvasChat.polishKey')" :empty-text="t('canvas.aiNoKeys')" @change="setAIKey" />
                    <ChatDrawToolbarSelect :model-value="aiModel" :options="aiModelOptions" :label="t('canvasChat.polishModel')" :disabled="!aiModels.length" :empty-text="t('canvas.aiNoModels')" @change="setAIModel" />
                  </template>
                </template>
              </div>
            </section>
          </component>
        </div>

        <div class="image-tools ml-auto flex items-center gap-1.5">
          <button
            v-if="polishEnabled && !running"
            type="button"
            class="image-polish-button pollo-inline-btn is-active"
            :disabled="!canPolish"
            :aria-label="t('canvasChat.polishDraft')"
            :title="t('canvasChat.polishDraft')"
            @click="polishDraft"
          >
            <span v-if="polishing" class="inline-block h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-t-transparent"></span>
            <Icon v-else name="sparkles" size="xs" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('canvasChat.polish') }}</span>
          </button>

          <span
            v-if="!running && estimatedImageCost"
            data-testid="image-cost-estimate"
            class="hidden text-xs font-semibold tabular-nums text-[var(--st-accent-text)] sm:inline"
            :title="imageCostBreakdown || estimatedImageLabel"
          >{{ estimatedImageLabel }}</span>

          <button
            v-if="running"
            type="button"
            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-[var(--st-danger-border)]/70 bg-[var(--st-danger-soft)] text-[var(--st-danger)]"
            :aria-label="t('imageStudio.stopBatch')"
            :title="t('imageStudio.stopBatch')"
            @click="stopAll"
          ><span class="block h-3 w-3 rounded-[2px] bg-current"></span></button>

          <button
            v-else
            type="submit"
            class="night-image-send pollo-send-pill tabular-nums"
            :disabled="!canSend"
            :aria-label="[t(imageCaps?.approval ? 'imageStudio.requestQuote' : 'canvasChat.send'), estimatedImageLabel].filter(Boolean).join(' · ')"
            :title="sendDisabledReason || imageCostBreakdown || estimatedImageLabel || t('canvasChat.send')"
          >
            <Icon name="arrowUp" size="sm" class="hidden sm:block" aria-hidden="true" />
            <span>{{ t(imageCaps?.approval ? 'imageStudio.requestQuote' : 'canvasChat.generateBtn') }}<template v-if="plannedCount > 1"> ×{{ plannedCount }}</template></span>
            <span v-if="estimatedImageLabel" class="sm:hidden">· {{ estimatedImageLabel }}</span>
          </button>
        </div>
      </div>

      <div
        v-if="dragOver"
        class="pointer-events-none absolute inset-0 z-10 flex items-center justify-center gap-2 rounded-[20px] border-2 border-dashed border-[var(--st-accent-border)] bg-[var(--st-omni-bg)]/90 text-sm font-semibold text-[var(--st-accent-text)] backdrop-blur-sm"
      ><Icon name="upload" size="sm" />{{ t('canvasChat.dropHere') }}</div>
    </form>
    <input ref="fileEl" type="file" accept="image/png,image/jpeg,image/webp" multiple class="hidden" @change="onFiles" />
    <StudioRefImageEditor
      :open="editingRef !== null"
      :src="editingRef?.url || ''"
      @close="editingRef = null"
      @apply="onApplyRefEdit"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import StudioPromptPicker from '../StudioPromptPicker.vue'
import { useStudioSheet } from '../useStudioSheet'
import StudioSlashMenu, { type SlashActionName } from '../StudioSlashMenu.vue'
import ChatDrawToolbarSelect from './ChatDrawToolbarSelect.vue'
import StudioRefImageEditor from './StudioRefImageEditor.vue'
import StudioStyleRecipePicker, { buildRecipePromptSuffix, resolveRecipeLabelKey } from './StudioStyleRecipePicker.vue'
import { qualityLabelOf, type ToolbarOption, type ToolbarValue } from './format'
import { useAppStore } from '@/stores/app'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { activeTab } from '@/composables/useInfiniteCanvas'
import { shouldSendOnKeydown } from '@/composables/useStudioPreferences'
import { models, retryInit } from '@/composables/useImageStudioEngine'
import {
  CHAT_RATIOS, CHAT_RESOLUTIONS, CHAT_COUNTS, QUALITIES, MAX_REFS, MAX_CHAT_COUNT,
  GIF_FRAMES_MIN, GIF_FRAMES_MAX, GIF_FRAME_MS_MIN, GIF_FRAME_MS_MAX,
  draftText, draftRefs, lockDraftRefs, ratio, resolution, quality, count, format, gifFrames, gifFrameMs, model, modelGroupId, polishEnabled, polishing, busy, turns, polishDraft,
  saveSettings, addDraftRefs, removeDraftRef, replaceDraftRef, reorderDraftRefs, sendDraft, stopAll,
  resolveImageUnitPrice, formatUsdAmount, sizeForRatio, effectiveResolution, usesGrokGeometry,
  clampCount, clampGifFrames, clampGifFrameMs, type ChatQuality, type ChatFormat, type ChatResolution
} from '@/composables/useChatDrawEngine'
import { aiKeys, aiKeyId, aiModels, aiModel, aiOptionsLoading, createStudioDefaultKey, creatingStudioKey, initAIOptions, onAIKeyChange, rememberAIModel } from '@/composables/useAIPrompt'

const emit = defineEmits<{ preview: [url: string] }>()
const { t } = useI18n()
const appStore = useAppStore()

const inputEl = ref<HTMLTextAreaElement | null>(null)
const slashMenu = ref<InstanceType<typeof StudioSlashMenu> | null>(null)
const fileEl = ref<HTMLInputElement | null>(null)
const dragOver = ref(false)
const dragRefIdx = ref(-1)
const dragOverRefIdx = ref(-1)
const settingsOpen = ref(false)
const { mobile, panel } = useStudioSheet(settingsOpen, () => { settingsOpen.value = false })
const settingsAnchor = ref<HTMLElement | null>(null)
const settingsButton = ref<HTMLButtonElement | null>(null)
const recipeIds = ref<string[]>([])
const editingRef = ref<{ index: number; url: string } | null>(null)

const QUICK_EDIT_CHIPS = [
  { id: 'night', labelKey: 'canvasChat.quickEditNight', promptKey: 'canvasChat.quickEditNightPrompt' },
  { id: 'white', labelKey: 'canvasChat.quickEditWhite', promptKey: 'canvasChat.quickEditWhitePrompt' },
  { id: 'macro', labelKey: 'canvasChat.quickEditMacro', promptKey: 'canvasChat.quickEditMacroPrompt' },
  { id: 'film', labelKey: 'canvasChat.quickEditFilm', promptKey: 'canvasChat.quickEditFilmPrompt' },
  { id: 'clean', labelKey: 'canvasChat.quickEditClean', promptKey: 'canvasChat.quickEditCleanPrompt' }
] as const

function removeRecipe(id: string) {
  recipeIds.value = recipeIds.value.filter(x => x !== id)
}
function toggleLockRefs() {
  lockDraftRefs.value = !lockDraftRefs.value
  saveSettings()
}
function applyQuickEdit(text: string) {
  const cur = draftText.value.trim()
  draftText.value = cur ? `${cur}；${text}`.slice(0, 4000) : text
  focus()
}
function openRefEditor(index: number, url: string) {
  editingRef.value = { index, url }
}
function onApplyRefEdit(blob: Blob) {
  if (!editingRef.value) return
  if (replaceDraftRef(editingRef.value.index, blob)) {
    appStore.showSuccess(t('canvasChat.refEditorSaved'))
  }
  editingRef.value = null
}

const running = computed(() => turns.value.some(x => x.status === 'running'))
const canSend = computed(() => !busy.value && Boolean(draftText.value.trim()) && Boolean(model.value))
const canPolish = computed(() => !polishing.value && Boolean(draftText.value.trim()))
const sendDisabledReason = computed(() => {
  if (canSend.value) return ''
  if (busy.value) return t('canvas.sendBlockedBusy')
  if (!model.value) return t('canvas.sendBlockedNoModel')
  if (!draftText.value.trim()) return t('canvas.sendBlockedNoPrompt')
  return ''
})

const selectedModel = computed(() => `${modelGroupId.value ?? 0}:${model.value}`)
const modelOptions = computed<ToolbarOption[]>(() => models.value.map(option => ({
  value: `${option.group_id}:${option.id}`, label: option.id,
})))
const activeModelOption = computed(() =>
  models.value.find(o => o.id === model.value && o.group_id === modelGroupId.value) ||
  models.value.find(o => o.id === model.value)
)
const imageCaps = computed(() => activeModelOption.value?.image_capabilities)
watch(imageCaps, caps => {
  if (!caps) {
    if (!CHAT_RESOLUTIONS.some(value => value === resolution.value)) resolution.value = 'auto'
    return
  }
  if (!caps.ratios.includes(ratio.value)) ratio.value = 'auto'
  if (!caps.resolutions.includes(resolution.value)) resolution.value = 'auto'
  count.value = 1
  format.value = 'auto'
  quality.value = 'auto'
}, { immediate: true })
const ratioOptions = computed<ToolbarOption[]>(() => [
  { value: 'auto', label: t('canvasChat.ratioAuto') },
  ...CHAT_RATIOS.filter(r => !imageCaps.value || imageCaps.value.ratios.includes(r.value)).map(r => ({ value: r.value, label: r.value }))
])
const RESOLUTION_LABELS: Record<ChatResolution, string> = {
  auto: 'resolutionAuto',
  '1k': 'resolution1K',
  '1.5k': 'resolution15K',
  '8k': 'resolution8K',
  '2k': 'resolution2K',
  '4k': 'resolution4K'
}
const isGrok = computed(() => usesGrokGeometry(model.value, activeModelOption.value?.platform))
const selectedResolution = computed(() => imageCaps.value ? resolution.value : effectiveResolution(resolution.value, ratio.value, format.value, isGrok.value, activeModelOption.value?.id))
// Keep “Auto” selected while showing and pricing the actual 1K dimensions.
const displayResolution = computed(() => resolution.value === 'auto' ? 'auto' : selectedResolution.value)
const requestedSize = computed(() => sizeForRatio(ratio.value, selectedResolution.value))
const resolutionOptions = computed(() => {
  const caps = imageCaps.value
  const tiers: readonly ChatResolution[] = caps ? ['auto', '1k', '1.5k', '2k', '4k', '8k'] : CHAT_RESOLUTIONS
  return tiers
    .filter(value => value === 'auto' || !caps || caps.resolutions.includes(value))
    .map(value => ({ value, label: t('canvasChat.' + RESOLUTION_LABELS[value]) }))
})
const qualityOptions = computed<{ value: string; label: string }[]>(() => QUALITIES.map(q => ({ value: q, label: qualityLabelOf(t, q) })))
const formatOptions = computed(() => [
  { value: 'auto' as const, label: t('canvasChat.formatAuto') },
  { value: 'png' as const, label: 'PNG' },
  { value: 'jpeg' as const, label: 'JPG' },
  { value: 'webp' as const, label: 'WebP' },
  { value: 'gif' as const, label: 'GIF' },
  ...(draftRefs.value.length === 0 ? [{ value: 'svg' as const, label: 'SVG' }] : [])
])
watch(() => draftRefs.value.length, n => {
  if (n > 0 && format.value === 'svg') {
    format.value = 'auto'
    saveSettings()
  }
})
const singleOutput = computed(() => format.value === 'gif' || format.value === 'svg')
const plannedCount = computed(() => (singleOutput.value ? 1 : count.value))
const unitImagePrice = computed(() => resolveImageUnitPrice(activeModelOption.value, selectedResolution.value, format.value))
const estimatedImageCost = computed(() => {
  if (unitImagePrice.value === null) return ''
  return formatUsdAmount(unitImagePrice.value * plannedCount.value)
})
const estimatedImageLabel = computed(() =>
  estimatedImageCost.value ? t('canvasChat.estimatedCostInline', { cost: estimatedImageCost.value }) : ''
)
const imageCostBreakdown = computed(() => {
  if (unitImagePrice.value === null || !estimatedImageCost.value || plannedCount.value <= 1) return ''
  return t('canvasChat.costBreakdown', {
    unit: formatUsdAmount(unitImagePrice.value),
    count: plannedCount.value,
    total: estimatedImageCost.value
  })
})
const gifFramesDraft = ref(String(gifFrames.value))
const gifFrameMsDraft = ref(String(gifFrameMs.value))
watch(gifFrames, n => { gifFramesDraft.value = String(n) })
watch(gifFrameMs, n => { gifFrameMsDraft.value = String(n) })
function commitGifFrames() {
  gifFrames.value = clampGifFrames(gifFramesDraft.value)
  gifFramesDraft.value = String(gifFrames.value)
  saveSettings()
}
function commitGifFrameMs() {
  gifFrameMs.value = clampGifFrameMs(gifFrameMsDraft.value)
  gifFrameMsDraft.value = String(gifFrameMs.value)
  saveSettings()
}
const countDraft = ref(String(count.value))
watch(count, n => { countDraft.value = String(n) })
const keyOptions = computed<ToolbarOption[]>(() => aiKeys.value.map(k => ({ value: k.id, label: k.name })))
const aiModelOptions = computed<ToolbarOption[]>(() => aiModels.value.map(m => ({ value: m, label: m })))
const settingsSummary = computed(() => {
  const summary = t('canvasChat.settingsSummary', {
    model: model.value || t('imageStudio.noImageModels'),
    ratio: ratio.value,
    resolution: resolutionOptions.value.find(option => option.value === selectedResolution.value)?.label,
    quality: qualityLabelOf(t, quality.value),
    count: t('canvasChat.countN', { n: plannedCount.value })
  })
  const selectedFormat = formatOptions.value.find(option => option.value === format.value)
  return format.value === 'auto' ? summary : `${summary} · ${selectedFormat?.label}`
})
const polloCompactSummary = computed(() => {
  const parts = [ratio.value === 'auto' ? t('canvasChat.ratioAuto') : ratio.value]
  if (selectedResolution.value !== 'auto') parts.push(selectedResolution.value.toUpperCase())
  if (quality.value !== 'auto') parts.push(qualityLabelOf(t, quality.value))
  if (format.value !== 'auto') parts.push(format.value.toUpperCase())
  parts.push(t('canvasChat.countN', { n: plannedCount.value }))
  return parts.join(' · ')
})

const settingsOpenUp = ref(true)
const settingsMaxHeight = ref(520)
function fitSettings() {
  const anchor = settingsAnchor.value
  if (!anchor || mobile.value) return
  const rect = anchor.getBoundingClientRect()
  const shellRect = anchor.closest('.studio-shell')?.getBoundingClientRect()
  const shellTop = shellRect?.top ?? 12
  const shellBottom = shellRect?.bottom ?? window.innerHeight
  const topBound = Math.max(12, shellTop > 52 ? Math.min(shellTop, 68) : 12)
  const bottomBound = Math.min(window.innerHeight - 12, shellBottom - 12)
  const spaceAbove = rect.top - topBound - 12
  const spaceBelow = bottomBound - rect.bottom - 10
  const preferBelow = rect.top < window.innerHeight * 0.58 && spaceBelow >= 230 && spaceBelow >= spaceAbove - 40
  settingsOpenUp.value = !preferBelow && (spaceAbove >= 260 || spaceAbove > spaceBelow)
  settingsMaxHeight.value = Math.max(190, Math.min(520, settingsOpenUp.value ? spaceAbove : spaceBelow))
}
function onSettingsPointer(e: PointerEvent) {
  if (settingsAnchor.value && !settingsAnchor.value.contains(e.target as Node)) settingsOpen.value = false
}
function onSettingsEscape(e: KeyboardEvent) {
  if (e.defaultPrevented || !settingsOpen.value) return
  e.preventDefault()
  settingsOpen.value = false
  settingsButton.value?.focus()
}
watch(settingsOpen, open => {
  if (open) {
    fitSettings()
    window.addEventListener('resize', fitSettings)
    document.addEventListener('pointerdown', onSettingsPointer)
  } else {
    window.removeEventListener('resize', fitSettings)
    document.removeEventListener('pointerdown', onSettingsPointer)
  }
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', fitSettings)
  document.removeEventListener('pointerdown', onSettingsPointer)
})

function setModel(v: ToolbarValue) {
  const option = models.value.find(option => `${option.group_id}:${option.id}` === String(v))
  if (!option) return
  model.value = option.id
  modelGroupId.value = option.group_id
  saveSettings()
}
function setRatio(v: ToolbarValue) { ratio.value = String(v); saveSettings() }
function setResolution(v: ChatResolution) {
  if (ratio.value === 'auto' && v !== 'auto') ratio.value = '1:1'
  resolution.value = v
  saveSettings()
}
function setQuality(v: ToolbarValue) { quality.value = v as ChatQuality; saveSettings() }
function setCount(v: ToolbarValue) {
  count.value = clampCount(v)
  countDraft.value = String(count.value)
  saveSettings()
}
function commitCount() { setCount(countDraft.value) }
function setFormat(v: ChatFormat) { format.value = v; saveSettings() }
function setAIKey(v: ToolbarValue) { aiKeyId.value = v === null ? null : Number(v); void onAIKeyChange() }
function setAIModel(v: ToolbarValue) { aiModel.value = String(v); rememberAIModel() }

function togglePolish() {
  polishEnabled.value = !polishEnabled.value
  saveSettings()
  if (polishEnabled.value) void initAIOptions()
}

function autoGrow() {
  requestAnimationFrame(() => {
    const el = inputEl.value
    if (!el) return
    el.style.height = 'auto'
    const max = parseFloat(getComputedStyle(el).maxHeight) || 144
    el.style.height = `${Math.min(el.scrollHeight, max)}px`
    el.style.overflowY = el.scrollHeight > max + 1 ? 'auto' : 'hidden'
  })
}
watch([draftText, () => draftRefs.value.length], () => void nextTick(autoGrow))

function focus() {
  inputEl.value?.focus()
}
function setText(text: string) {
  draftText.value = text
  focus()
}
defineExpose({ focus, setText })

async function insertPromptFromPicker(content: string) {
  if (draftText.value.trim() && draftText.value !== content) {
    if (!(await confirmStudio({ message: t('canvas.replaceDraftConfirm', { destination: t('canvas.tabChat') }) }))) return
  }
  draftText.value = content.slice(0, 4000)
  appStore.showSuccess(t('canvas.promptInserted'))
  focus()
}
async function submit() {
  if (!canSend.value) return
  const suffix = recipeIds.value.length ? buildRecipePromptSuffix(recipeIds.value, t) : ''
  await sendDraft(suffix)
}
function onRefDragStart(idx: number, event: DragEvent) {
  dragRefIdx.value = idx
  dragOverRefIdx.value = idx
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', String(idx))
  }
}
function onRefDragOver(idx: number) {
  if (dragRefIdx.value >= 0) dragOverRefIdx.value = idx
}
function onRefDragLeave(idx: number) {
  if (dragOverRefIdx.value === idx) dragOverRefIdx.value = -1
}
function onRefDropReorder(targetIdx: number) {
  const from = dragRefIdx.value
  dragRefIdx.value = -1
  dragOverRefIdx.value = -1
  dragOver.value = false
  if (from >= 0 && from !== targetIdx) reorderDraftRefs(from, targetIdx)
}
function onRefDragEnd() {
  dragRefIdx.value = -1
  dragOverRefIdx.value = -1
}
function onOuterDragEnter(event: DragEvent) {
  if (dragRefIdx.value < 0 && event.dataTransfer?.types.includes('Files')) dragOver.value = true
}
function onOuterDragOver(event: DragEvent) {
  if (dragRefIdx.value < 0 && event.dataTransfer?.types.includes('Files')) dragOver.value = true
}
function onSlashPrompt(content: string) {
  draftText.value = content.slice(0, 4000)
  focus()
}
function onSlashAction(name: SlashActionName) {
  if (name === 'clear') {
    draftText.value = ''
    focus()
  } else if (name === 'library') {
    draftText.value = ''
    activeTab.value = 'prompts'
  } else if (name === 'polish') {
    draftText.value = ''
    void polishDraft()
  }
}
function onKeydown(e: KeyboardEvent) {
  if (slashMenu.value?.handleKeydown(e)) return
  if (e.key === 'ArrowUp' && !draftText.value.trim() && turns.value.length > 0 && !e.shiftKey && !e.altKey && !e.ctrlKey && !e.metaKey) {
    const prev = turns.value[turns.value.length - 1]?.prompt
    if (prev) {
      e.preventDefault()
      draftText.value = prev
      return
    }
  }
  if (shouldSendOnKeydown(e)) {
    e.preventDefault()
    void submit()
  }
}
function pickFiles() {
  fileEl.value?.click()
}
function onFiles(e: Event) {
  const input = e.target as HTMLInputElement
  if (input.files?.length) void addDraftRefs(Array.from(input.files))
  input.value = ''
}
function onPaste(e: ClipboardEvent) {
  const files = Array.from(e.clipboardData?.files || []).filter(f => f.type.startsWith('image/'))
  if (!files.length) return
  e.preventDefault()
  void addDraftRefs(files)
}
function onDragLeave(e: DragEvent) {
  const to = e.relatedTarget as Node | null
  if (!to || !(e.currentTarget as HTMLElement).contains(to)) dragOver.value = false
}
async function onDrop(e: DragEvent) {
  dragOver.value = false
  const dt = e.dataTransfer
  if (!dt) return
  if (dt.files?.length) {
    void addDraftRefs(Array.from(dt.files))
    return
  }
  const uri = dt.getData('text/uri-list') || dt.getData('text/plain') || ''
  const url = uri.split('\n').map(s => s.trim()).find(u => u.startsWith('blob:') || u.startsWith(window.location.origin))
  if (!url) return
  try {
    const blob = await (await fetch(url)).blob()
    if (blob.type.startsWith('image/')) void addDraftRefs([blob])
  } catch { /* 无效拖拽源,忽略 */ }
}
</script>
