<template>
  <!-- 图片悬浮操作:左侧「继续改」,右侧收藏/转视频/复制/下载。手机或窄卡片只保留常用项,其余在大图里 -->
  <div
    class="image-actions absolute inset-x-0 bottom-0 flex items-end justify-between gap-1.5 bg-gradient-to-t from-slate-950/80 via-slate-950/30 to-transparent p-2 transition-opacity sm:pointer-events-none sm:p-2.5 sm:opacity-0 sm:group-hover/img:pointer-events-auto sm:group-hover/img:opacity-100 sm:group-focus-within/img:pointer-events-auto sm:group-focus-within/img:opacity-100"
  >
    <button
      type="button"
      :class="[btn, 'image-actions-continue w-8 sm:w-auto sm:gap-1 sm:px-2.5']"
      :disabled="refsFull"
      data-testid="image-continue-edit"
      :aria-label="t('canvasChat.continueEditHint')"
      :title="t('canvasChat.continueEditHint')"
      @click="emit('continue')"
    >
      <Icon name="edit" size="xs" aria-hidden="true" />
      <span class="image-actions-label hidden whitespace-nowrap text-[11px] font-semibold sm:inline">{{ t('canvasChat.continueEdit') }}</span>
    </button>
    <div class="flex items-center gap-1.5">
      <button
        type="button"
        :class="[btn, 'w-8', starred ? '!border-amber-200 !bg-amber-400/90 !text-slate-950' : '']"
        :aria-pressed="starred"
        :aria-label="t(starred ? 'canvasChat.unstarImage' : 'canvasChat.starImage')"
        :title="t(starred ? 'canvasChat.unstarImage' : 'canvasChat.starImage')"
        @click="emit('star')"
      >
        <Icon name="star" size="xs" aria-hidden="true" />
      </button>
      <button
        type="button"
        :class="[btn, 'image-actions-optional hidden w-8 sm:flex']"
        :aria-label="t('canvas.sendToVideoFrame')"
        :title="t('canvas.sendToVideoFrame')"
        @click="emit('video')"
      >
        <Icon name="play" size="xs" aria-hidden="true" />
      </button>
      <button
        type="button"
        :class="[btn, 'image-actions-optional hidden w-8 sm:flex']"
        data-testid="image-copy-btn"
        :aria-label="t('canvasChat.copyImage')"
        :title="t('canvasChat.copyImage')"
        @click="emit('copy')"
      >
        <Icon name="copy" size="xs" aria-hidden="true" />
      </button>
      <button
        type="button"
        :class="[btn, 'w-8']"
        :aria-label="t('imageStudio.download')"
        :title="t('imageStudio.download')"
        @click="emit('download')"
      >
        <Icon name="download" size="xs" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ starred: boolean; refsFull: boolean }>()
const emit = defineEmits<{
  (e: 'continue'): void
  (e: 'star'): void
  (e: 'video'): void
  (e: 'copy'): void
  (e: 'download'): void
}>()

const { t } = useI18n()
const btn = 'flex h-8 items-center justify-center rounded-full border border-white/20 bg-slate-950/65 text-white shadow backdrop-blur-md transition-colors hover:bg-slate-900/90 disabled:cursor-not-allowed disabled:opacity-50'
</script>

<style scoped>
/* 按卡片实际宽度收起次要按钮,避免窄卡片(多图一行、画廊、竖图)里按钮溢出 */
.image-actions {
  container-type: inline-size;
}
@container (max-width: 16.5rem) {
  .image-actions-label {
    display: none;
  }
  .image-actions-continue {
    width: 2rem;
    padding-left: 0;
    padding-right: 0;
  }
}
@container (max-width: 13.5rem) {
  .image-actions-optional {
    display: none;
  }
}
</style>
