<template>
  <div class="grid min-w-0 gap-5 lg:grid-cols-[12rem_minmax(0,1fr)] lg:gap-9">
    <nav class="grid grid-cols-2 gap-1 sm:grid-cols-3 lg:sticky lg:top-6 lg:grid-cols-1 lg:self-start"
      :aria-label="t('videoDocs.agents')">
      <RouterLink v-for="item in agents" :key="item.id"
        :to="link(item.id, item.families.find(f => f === family))"
        class="flex min-h-11 flex-col justify-center rounded-md px-3 py-2"
        :class="agent.id === item.id ? 'bg-primary-100 text-primary-900 dark:bg-primary-900/50 dark:text-primary-200' : 'hover:bg-slate-100 dark:hover:bg-dark-800'"
        :aria-current="agent.id === item.id ? 'page' : undefined">
        <span class="font-semibold">{{ item.name }}</span>
        <span class="text-xs text-slate-600 dark:text-slate-300">{{ item.families.map(f => families[f].name).join(' / ') }}</span>
      </RouterLink>
    </nav>

    <article class="min-w-0 max-w-4xl">
      <div class="flex flex-wrap items-baseline justify-between gap-x-3">
        <h2>{{ agent.name }}</h2>
        <div class="flex gap-4">
          <a v-for="page in ['install', 'docs'] as const" :key="page" :href="agent[page]" target="_blank"
            rel="noopener noreferrer" class="inline-flex min-h-9 items-center gap-1">
            {{ t('videoDocs.guide.' + page) }}<Icon name="externalLink" size="xs" />
          </a>
        </div>
      </div>
      <div class="mb-3 flex flex-wrap gap-3">
        <div v-if="agent.families.length > 1" class="flex flex-wrap gap-1" role="group" :aria-label="t('videoDocs.model')">
          <RouterLink v-for="f in agent.families" :key="f" :to="link(agent.id, f)"
            class="option" :class="family === f ? 'tab-active' : 'tab-inactive'" :aria-current="family === f ? 'page' : undefined">
            {{ families[f].name }}
          </RouterLink>
        </div>
        <div v-if="agent.id !== 'cline'" class="flex flex-wrap gap-1" role="group" :aria-label="t('videoDocs.guide.shell')">
          <button v-for="s in shells" :key="s" class="option" :class="shell === s ? 'tab-active' : 'tab-inactive'"
            :aria-pressed="shell === s" @click="shell = s">{{ t('videoDocs.guide.' + s) }}</button>
        </div>
      </div>
      <section>
        <h3>{{ t('videoDocs.guide.prepare') }}</h3>
        <p>{{ t('videoDocs.guide.group', { group: families[family].group, family: families[family].name }) }}
          <RouterLink v-if="isFeatureFlagEnabled(FeatureFlags.modelPlaza)" to="/model-plaza" target="_blank">{{ t('videoDocs.guide.plaza') }}</RouterLink>
        </p>
        <p v-if="agent.families.length > 1">{{ t('videoDocs.guide.chat') }}</p>
        <label class="mt-3 flex flex-wrap items-center gap-2 font-medium">
          {{ t('videoDocs.guide.model') }}
          <input v-model.trim="model" class="input min-w-0 max-w-full font-mono sm:w-72" maxlength="100"
            :aria-invalid="!valid" autocomplete="off" spellcheck="false" />
        </label>
        <p v-if="!valid" role="alert" class="mt-2 text-red-700 dark:text-red-300">{{ t('videoDocs.guide.invalid') }}</p>
        <template v-if="agent.id !== 'cline'">
          <p class="mt-3">{{ t('videoDocs.guide.key') }}</p>
          <ApiCodeBlock :code="keyCommands[shell]" />
          <details>
            <summary>{{ t('videoDocs.guide.catalog') }}</summary>
            <ApiCodeBlock :code="catalog" />
          </details>
        </template>
      </section>
      <section v-if="example">
        <h3>{{ t('videoDocs.guide.configure', { name: agent.name }) }}</h3>
        <div v-if="agent.id === 'opencode'" class="mb-3 flex items-center gap-1">
          <button v-for="version in ['2.x', '1.x']" :key="version" class="option"
            :class="version === openCodeVersion ? 'tab-active' : 'tab-inactive'"
            :aria-pressed="version === openCodeVersion" @click="openCodeVersion = version">{{ version }}</button>
        </div>
        <p>{{ t('videoDocs.guide.instructions.' + agent.id) }}</p>
        <template v-if="agent.id === 'cline'">
          <h4>{{ t('videoDocs.guide.baseUrl') }}</h4>
          <ApiCodeBlock :code="example.address" />
          <h4>{{ t('videoDocs.guide.model') }}</h4>
          <ApiCodeBlock :code="model" />
        </template>
        <template v-if="example.config">
          <p>{{ t('videoDocs.guide.merge') }}</p>
          <h4 class="break-all font-mono">{{ example.path }}</h4>
          <ApiCodeBlock :code="example.config" />
        </template>
        <template v-if="example.command">
          <h4>{{ t('videoDocs.guide.run') }}</h4>
          <ApiCodeBlock :code="example.command" />
        </template>
      </section>
      <section v-if="example">
        <h3>{{ t('videoDocs.guide.verify') }}</h3>
        <p>{{ t('videoDocs.guide.test') }}
          <RouterLink to="/usage" target="_blank">{{ t('videoDocs.guide.usage') }}</RouterLink>
        </p>
        <details class="mt-3">
          <summary>{{ t('videoDocs.errors') }}</summary>
          <p class="mt-2">{{ t('videoDocs.guide.credentials') }}</p>
          <p>{{ t('videoDocs.guide.route', { address: example.address }) }}</p>
          <p>{{ t('videoDocs.guide.billing') }}</p>
        </details>
      </section>
    </article>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import ApiCodeBlock from '@/components/common/ApiCodeBlock.vue'
import Icon from '@/components/icons/Icon.vue'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { agents, agentExample, families, keyCommands, type Agent, type Family, type Shell } from '@/utils/agentDocs'

const props = defineProps<{ agent: typeof agents[number]; root: string }>()
const { t } = useI18n()
const route = useRoute()
const link = (agent: Agent, family?: Family) => ({ path: '/docs', query: { agent, family } })
const family = computed(() => props.agent.families.find(f => f === route.query.family) || props.agent.families[0])
const shells: Shell[] = ['bash', 'powershell']
const shell = ref<Shell>(/Windows/i.test(navigator.userAgent) ? 'powershell' : 'bash')
const openCodeVersion = ref('2.x')
const model = ref('')
watch(family, f => { model.value = families[f].model }, { immediate: true })
const valid = computed(() => /^[a-zA-Z0-9][\w.-]{0,99}$/.test(model.value) && !model.value.startsWith('sk-'))
const example = computed(() => valid.value
  ? agentExample(props.agent.id, props.root, model.value, shell.value, openCodeVersion.value === '1.x')
  : null)
const catalog = computed(() => shell.value === 'powershell'
  ? `(Invoke-RestMethod -Uri "${props.root}/v1/models" -Headers @{Authorization="Bearer $env:SUB2API_KEY"}).data.id`
  : `curl -fsS "${props.root}/v1/models" -H "Authorization: Bearer $SUB2API_KEY"`)
</script>

<style scoped>
.option { @apply inline-flex min-h-9 items-center px-3 text-sm font-medium; }
article a:not(.option) { @apply font-medium text-primary-800 underline underline-offset-4 dark:text-primary-300; }
h3 { @apply mb-2 text-base font-bold; }
h4 { @apply mt-3 font-semibold; }
summary { @apply cursor-pointer py-2 font-semibold; }
p { overflow-wrap: anywhere; }
</style>
