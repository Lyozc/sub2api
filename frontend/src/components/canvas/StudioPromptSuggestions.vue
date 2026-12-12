<template>
  <ul class="studio-suggestions" :aria-label="label">
    <li v-for="option in options" :key="option.title">
      <button type="button" @click="emit('pick', option.prompt)">
        <img v-if="option.image" :src="option.image" width="480" height="270" alt="" />
        <span class="suggestion-content">
          <span class="suggestion-title">
            <Icon v-if="option.icon" :name="option.icon" size="sm" aria-hidden="true" />
            {{ option.title }}
            <Icon name="arrowRight" size="xs" class="suggestion-arrow" aria-hidden="true" />
          </span>
          <span class="suggestion-prompt">{{ option.prompt }}</span>
        </span>
      </button>
    </li>
  </ul>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'

defineProps<{
  label: string
  options: ReadonlyArray<{
    title: string
    prompt: string
    icon?: 'lightbulb' | 'edit' | 'book'
    image?: string
  }>
}>()
const emit = defineEmits<{ pick: [prompt: string] }>()
</script>

<style scoped>
.studio-suggestions {
  display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 185px), 1fr));
  gap: 12px; width: 100%; margin: 0; padding: 0; list-style: none; text-align: start;
}
.studio-suggestions button {
  display: flex; flex-direction: column; width: 100%; height: 100%; overflow: hidden;
  border: 1px solid var(--st-border); border-radius: 16px; background: var(--st-panel-soft);
  backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px);
  color: var(--st-text); text-align: inherit; box-shadow: var(--st-shadow-sm);
  transition: transform 0.2s ease, border-color 0.2s ease, box-shadow 0.2s ease;
}
.studio-suggestions button:hover, .studio-suggestions button:focus-visible {
  border-color: var(--st-accent-border);
  transform: translateY(-2px);
  box-shadow: var(--st-shadow);
}
.studio-suggestions button:focus-visible { outline: 2px solid var(--st-focus); outline-offset: 2px; }
.studio-suggestions img {
  width: 100%; height: 102px; object-fit: cover;
  transition: transform 0.35s ease;
}
.studio-suggestions button:hover img { transform: scale(1.04); }
.suggestion-content { display: grid; gap: 6px; padding: 14px; width: 100%; min-width: 0; }
.suggestion-title { display: flex; align-items: center; gap: 7px; font-size: 13.5px; font-weight: 650; }
.suggestion-title svg { color: var(--st-accent-text); flex-shrink: 0; }
.suggestion-arrow {
  margin-inline-start: auto; opacity: 0.65;
  transition: transform 0.18s ease, opacity 0.18s ease;
}
.studio-suggestions button:hover .suggestion-arrow { transform: translateX(2px); opacity: 1; }
.suggestion-prompt { color: var(--st-text-soft); font-size: 12px; line-height: 1.6; overflow-wrap: anywhere; }
@media (max-width: 768px) {
  .studio-suggestions { grid-template-columns: minmax(0,1fr); gap: 8px; }
  .studio-suggestions button { flex-direction: row; align-items: center; }
  .studio-suggestions img { margin-inline-start: 8px; width: 64px; height: 50px; border-radius: 10px; flex-shrink: 0; }
  .suggestion-content { padding: 9px 11px; gap: 2px; }
  .suggestion-title { font-size: 13px; }
  .suggestion-prompt { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; }
}
</style>
