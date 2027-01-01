<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { motionDraft as draft, preparingFirstFrame, addMotionFile, selectedVideoCapabilities, klingSettings } from '@/composables/useVideoStudioEngine'

const { t } = useI18n()
const caps = computed(selectedVideoCapabilities)
</script>

<template>
  <fieldset class="motion-fields" :disabled="preparingFirstFrame">
    <legend>{{ t('videoStudio.motionMode') }}</legend>
    <div class="source">
      <label for="motion-person">{{ t('videoStudio.motionPerson') }}</label>
      <div v-if="draft.image.startsWith('data:')" class="person-preview">
        <img :src="draft.image" :alt="t('videoStudio.motionPerson')" />
        <button type="button" @click="draft.image = ''">{{ t('videoStudio.motionRemove') }}</button>
      </div>
      <input v-else id="motion-person" v-model.trim="draft.image" type="url" placeholder="https://…" />
      <label class="file">{{ t('videoStudio.motionChooseImage') }}
        <input type="file" accept="image/png,image/jpeg,image/webp" @change="addMotionFile($event.target as HTMLInputElement, 'image')" />
      </label>
    </div>
    <div class="source">
      <select v-model="draft.source" :aria-label="t('videoStudio.motionSource')">
        <option value="clip">{{ t('videoStudio.motionClip') }}</option>
        <option v-if="caps.motion_library" value="library">{{ t('videoStudio.motionLibrary') }}</option>
      </select>
      <template v-if="draft.source === 'clip'">
        <input v-model.trim="draft.video" type="url" :aria-label="t('videoStudio.motionClip')" placeholder="https://…" />
        <label class="file">{{ t('videoStudio.motionChooseVideo') }}
          <input type="file" accept="video/mp4,video/quicktime" @change="addMotionFile($event.target as HTMLInputElement, 'video')" />
        </label>
      </template>
      <input v-else v-model.trim="draft.libraryId" maxlength="128" :aria-label="t('videoStudio.motionLibrary')" placeholder="motion_id" />
    </div>
    <div class="options">
      <select v-model="draft.orientation" :aria-label="t('videoStudio.motionDirection')">
        <option value="video">{{ t('videoStudio.motionVideoDirection') }}</option>
        <option value="image">{{ t('videoStudio.motionImageDirection') }}</option>
      </select>
      <select v-model="klingSettings.resolution" :aria-label="t('videoStudio.resolution')">
        <option v-for="res in caps.resolutions" :key="res" :value="res">{{ res }}</option>
      </select>
      <label><input v-model="draft.keepSound" type="checkbox" /> {{ t('videoStudio.motionSound') }}</label>
    </div>
    <p role="status">{{ t(preparingFirstFrame ? 'videoStudio.klingUploading' : 'videoStudio.motionPrice') }}</p>
  </fieldset>
</template>

<style scoped>
.motion-fields { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,210px),1fr)); gap:10px 16px; min-width:0; margin:0; padding:10px 12px; border:1px solid currentColor; border-color:color-mix(in srgb,currentColor 15%,transparent); border-radius:12px; font-size:13px }
legend { padding:0 6px; font-weight:600 }
.source { display:grid; min-width:0; gap:6px; align-content:start }
.source > label:first-child { line-height:32px }
select,input:not([type=checkbox]) { min-width:0; max-width:100%; color:inherit; background:transparent; border:1px solid color-mix(in srgb,currentColor 22%,transparent); border-radius:7px; padding:6px 8px }
option { color:CanvasText; background:Canvas }
.options,.person-preview { display:flex; flex-wrap:wrap; align-items:center; gap:8px }
.options,p { grid-column:1/-1 }
p { margin:0; font-size:12px; opacity:.82 }
.file,button { position:relative; cursor:pointer; text-decoration:underline; text-underline-offset:3px; justify-self:start }
.file:focus-within { outline:2px solid currentColor }
.file input { position:absolute; inset:0; width:100%; opacity:0; cursor:pointer }
img { width:48px; height:48px; object-fit:contain; border-radius:6px }
</style>
