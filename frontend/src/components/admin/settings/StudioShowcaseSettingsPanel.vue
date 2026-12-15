<template>
  <div class="space-y-6" data-testid="studio-showcase-panel">
    <!-- Header Card -->
    <div class="card">
      <div class="flex flex-wrap items-start justify-between gap-4 border-b border-gray-100 px-6 py-4 dark:border-dark-700">
        <div>
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ t('admin.settings.studioShowcase.title') }}
          </h2>
          <p class="mt-1 text-sm text-gray-600 dark:text-gray-400">
            {{ t('admin.settings.studioShowcase.description') }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <span
            v-if="dirty"
            class="inline-flex items-center rounded-full bg-amber-100 px-2.5 py-1 text-xs font-medium text-amber-800 dark:bg-amber-900/40 dark:text-amber-200"
          >
            {{ t('admin.settings.studioShowcase.unsavedChanges') }}
          </span>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="loading || saving"
            @click="loadConfig(true)"
          >
            <Icon name="refresh" size="sm" class="mr-1.5" aria-hidden="true" />
            {{ t('common.refresh') }}
          </button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            data-testid="studio-showcase-save"
            :disabled="loading || saving || loadFailed || !loadedOnce"
            @click="saveConfig"
          >
            <span
              v-if="saving"
              class="mr-1.5 inline-block h-3.5 w-3.5 animate-spin rounded-full border-2 border-white border-t-transparent"
              aria-hidden="true"
            ></span>
            {{ saving ? t('common.saving') : t('admin.settings.studioShowcase.saveAll') }}
          </button>
        </div>
      </div>

      <!-- Loading -->
      <div v-if="loading" class="flex items-center justify-center py-12">
        <div class="h-7 w-7 animate-spin rounded-full border-2 border-primary-600 border-t-transparent"></div>
      </div>

      <!-- Load Error (prevent overwriting stored data with defaults) -->
      <div
        v-else-if="loadFailed"
        data-testid="studio-showcase-load-error"
        class="p-6"
      >
        <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-900/50 dark:bg-red-950/30 dark:text-red-300">
          <span>{{ t('admin.settings.studioShowcase.loadFailedBanner') }}</span>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            @click="loadConfig(true)"
          >
            {{ t('common.refresh') }}
          </button>
        </div>
      </div>

      <!-- Sub-tabs -->
      <div v-else class="p-6 space-y-6">
        <div class="flex flex-wrap gap-2" role="group" :aria-label="t('admin.settings.studioShowcase.moduleSwitch')">
          <button
            v-for="mod in modules"
            :key="mod.key"
            type="button"
            :data-testid="`showcase-subtab-${mod.key}`"
            :aria-pressed="activeModule === mod.key"
            :class="[
              'inline-flex min-h-[38px] items-center gap-2 rounded-lg border px-3.5 py-2 text-sm font-medium transition-colors',
              activeModule === mod.key
                ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-900/30 dark:text-primary-200'
                : 'border-gray-200 bg-white text-gray-700 hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300 dark:hover:bg-dark-700'
            ]"
            @click="activeModule = mod.key"
          >
            <Icon :name="mod.icon" size="sm" aria-hidden="true" />
            <span>{{ t(`admin.settings.studioShowcase.modules.${mod.key}`) }}</span>
            <span
              class="rounded-full px-2 py-0.5 text-xs font-medium tabular-nums"
              :class="moduleStatusClass(mod.key)"
            >
              {{ moduleStatusLabel(mod.key) }}
            </span>
          </button>
        </div>

        <!-- ==================== CHAT MODULE ==================== -->
        <div v-if="activeModule === 'chat'" class="space-y-5">
          <div class="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-gray-200 bg-gray-50/70 p-4 dark:border-dark-700 dark:bg-dark-800/60">
            <label class="flex cursor-pointer items-center gap-3">
              <input
                v-model="draft.chat.enabled"
                type="checkbox"
                data-testid="showcase-chat-enabled"
                class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500"
                @change="markDirty"
              />
              <div>
                <div class="text-sm font-medium text-gray-900 dark:text-white">
                  {{ t('admin.settings.studioShowcase.showModule') }}
                </div>
                <div class="text-xs text-gray-600 dark:text-gray-400">
                  {{ t('admin.settings.studioShowcase.chatDesc') }}
                </div>
              </div>
            </label>

            <div class="flex flex-wrap items-center gap-2">
              <template v-if="!draft.chat.use_custom">
                <button
                  type="button"
                  class="btn btn-primary btn-sm"
                  data-testid="showcase-chat-customize"
                  @click="enableChatCustom(true)"
                >
                  {{ t('admin.settings.studioShowcase.loadDefaultsToEdit') }}
                </button>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  @click="enableChatCustom(false)"
                >
                  {{ t('admin.settings.studioShowcase.startBlank') }}
                </button>
              </template>
              <template v-else>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  data-testid="showcase-chat-restore"
                  @click="requestRestore('chat')"
                >
                  {{ t('admin.settings.studioShowcase.restoreDefaults') }}
                </button>
              </template>
            </div>
          </div>

          <!-- Built-in preview for Chat -->
          <div v-if="!draft.chat.use_custom" class="space-y-3">
            <p class="text-xs font-medium text-gray-600 dark:text-gray-400">
              {{ t('admin.settings.studioShowcase.builtinPreviewHint') }}
            </p>
            <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              <div
                v-for="item in builtinChatPreview"
                :key="item.id"
                class="flex items-start gap-3 rounded-xl border border-gray-200 bg-white p-3 dark:border-dark-700 dark:bg-dark-800/70"
              >
                <img
                  :src="resolveChatThumb(item)"
                  alt=""
                  class="h-12 w-12 shrink-0 rounded-lg object-cover"
                />
                <div class="min-w-0 flex-1">
                  <div class="truncate text-sm font-semibold text-gray-900 dark:text-white">{{ item.title }}</div>
                  <p class="mt-0.5 line-clamp-2 text-xs text-gray-600 dark:text-gray-400">{{ item.prompt }}</p>
                </div>
              </div>
            </div>
          </div>

          <!-- Custom Chat Items Editor -->
          <div v-else class="space-y-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-sm font-medium text-gray-700 dark:text-gray-300 tabular-nums">
                {{ t('admin.settings.studioShowcase.itemCount', { count: draft.chat.items.length, max: 24 }) }}
              </span>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                data-testid="showcase-chat-add"
                :disabled="draft.chat.items.length >= 24"
                @click="addChatItem"
              >
                <Icon name="plus" size="sm" class="mr-1" aria-hidden="true" />
                {{ t('admin.settings.studioShowcase.addCard') }}
              </button>
            </div>

            <div
              v-if="!draft.chat.items.length"
              class="rounded-xl border border-dashed border-gray-300 p-8 text-center text-sm text-gray-600 dark:border-dark-600 dark:text-gray-400"
            >
              {{ t('admin.settings.studioShowcase.emptyCustomList') }}
            </div>

            <div
              v-for="(item, index) in draft.chat.items"
              :key="item.id"
              class="rounded-xl border border-gray-200 bg-white p-4 space-y-3 dark:border-dark-700 dark:bg-dark-800/70"
            >
              <div class="flex items-center justify-between gap-2 border-b border-gray-100 pb-2.5 dark:border-dark-700">
                <span class="text-xs font-semibold uppercase tracking-wide text-gray-600 dark:text-gray-400 tabular-nums">
                  #{{ index + 1 }}
                </span>
                <div class="flex items-center gap-1">
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm px-2"
                    :disabled="index === 0"
                    :aria-label="t('admin.settings.studioShowcase.moveUp')"
                    :title="t('admin.settings.studioShowcase.moveUp')"
                    @click="moveArrayItem(draft.chat.items, index, -1)"
                  >
                    <Icon name="arrowUp" size="xs" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm px-2"
                    :disabled="index === draft.chat.items.length - 1"
                    :aria-label="t('admin.settings.studioShowcase.moveDown')"
                    :title="t('admin.settings.studioShowcase.moveDown')"
                    @click="moveArrayItem(draft.chat.items, index, 1)"
                  >
                    <Icon name="arrowDown" size="xs" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm px-2 text-red-600 hover:text-red-700 dark:text-red-400"
                    :aria-label="t('common.delete')"
                    :title="t('common.delete')"
                    @click="removeArrayItem(draft.chat.items, index)"
                  >
                    <Icon name="trash" size="xs" aria-hidden="true" />
                  </button>
                </div>
              </div>

              <div class="grid gap-3 sm:grid-cols-2">
                <div>
                  <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                    {{ t('admin.settings.studioShowcase.cardTitle') }} *
                  </label>
                  <input
                    v-model="item.title"
                    type="text"
                    maxlength="80"
                    class="input text-sm"
                    :placeholder="t('admin.settings.studioShowcase.chatTitlePlaceholder')"
                    @input="markDirty"
                  />
                </div>
                <div>
                  <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                    {{ t('admin.settings.studioShowcase.roleBinding') }}
                  </label>
                  <select v-model="item.role_id" class="input text-sm" @change="markDirty">
                    <option value="">{{ t('admin.settings.studioShowcase.roleNone') }}</option>
                    <option value="storyboard">{{ t('studioChatRoles.catalog.storyboard.name') }}</option>
                    <option value="photographer">{{ t('studioChatRoles.catalog.photographer.name') }}</option>
                    <option value="scriptwriter">{{ t('studioChatRoles.catalog.scriptwriter.name') }}</option>
                  </select>
                </div>
              </div>

              <div>
                <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.studioShowcase.coverImage') }}
                </label>
                <div class="flex flex-wrap items-center gap-3">
                  <img
                    :src="resolveChatThumb(item)"
                    alt=""
                    class="h-14 w-14 shrink-0 rounded-lg border border-gray-200 object-cover dark:border-dark-600"
                  />
                  <div class="min-w-[200px] flex-1 space-y-1.5">
                    <div class="flex flex-wrap items-center gap-2">
                      <input
                        v-model="item.image_url"
                        type="text"
                        class="input min-w-[180px] flex-1 font-mono text-xs"
                        :placeholder="t('admin.settings.studioShowcase.imageUrlPlaceholder')"
                        @input="markDirty"
                      />
                      <label class="btn btn-secondary btn-sm cursor-pointer">
                        <input
                          type="file"
                          accept="image/png,image/jpeg,image/webp,image/gif"
                          class="hidden"
                          @change="onUploadCover($event, url => { item.image_url = url; markDirty() }, 480)"
                        />
                        <Icon name="upload" size="xs" class="mr-1" aria-hidden="true" />
                        {{ t('admin.settings.studioShowcase.uploadCover') }}
                      </label>
                      <button
                        v-if="item.image_url"
                        type="button"
                        class="btn btn-ghost btn-sm text-xs text-gray-600 dark:text-gray-400"
                        @click="item.image_url = ''; markDirty()"
                      >
                        {{ t('common.clear') }}
                      </button>
                    </div>
                  </div>
                </div>
              </div>

              <div>
                <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.studioShowcase.prompt') }} *
                </label>
                <textarea
                  v-model="item.prompt"
                  rows="3"
                  maxlength="4000"
                  class="input text-sm"
                  :placeholder="t('admin.settings.studioShowcase.promptPlaceholder')"
                  @input="markDirty"
                ></textarea>
              </div>
            </div>
          </div>
        </div>

        <!-- ==================== IMAGE / VIDEO MODULE ==================== -->
        <div v-else class="space-y-6">
          <!-- Module visibility toggle -->
          <div class="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-gray-200 bg-gray-50/70 p-4 dark:border-dark-700 dark:bg-dark-800/60">
            <label class="flex cursor-pointer items-center gap-3">
              <input
                v-model="currentMediaSection.enabled"
                type="checkbox"
                :data-testid="`showcase-${activeModule}-enabled`"
                class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500"
                @change="markDirty"
              />
              <div>
                <div class="text-sm font-medium text-gray-900 dark:text-white">
                  {{ t('admin.settings.studioShowcase.showModule') }}
                </div>
                <div class="text-xs text-gray-600 dark:text-gray-400">
                  {{ t(activeModule === 'video' ? 'admin.settings.studioShowcase.videoDesc' : 'admin.settings.studioShowcase.imageDesc') }}
                </div>
              </div>
            </label>
          </div>

          <!-- Section A: Quick Chips -->
          <div class="space-y-4 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
                  {{ t('admin.settings.studioShowcase.quickChipsTitle') }}
                </h3>
                <p class="text-xs text-gray-600 dark:text-gray-400">
                  {{ t('admin.settings.studioShowcase.quickChipsDesc') }}
                </p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <template v-if="!currentMediaSection.use_custom_chips">
                  <button
                    type="button"
                    class="btn btn-primary btn-sm"
                    :data-testid="`showcase-${activeModule}-chips-customize`"
                    @click="enableMediaChipsCustom(activeModule, true)"
                  >
                    {{ t('admin.settings.studioShowcase.loadDefaultsToEdit') }}
                  </button>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    @click="enableMediaChipsCustom(activeModule, false)"
                  >
                    {{ t('admin.settings.studioShowcase.startBlank') }}
                  </button>
                </template>
                <template v-else>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    :disabled="currentMediaSection.chips.length >= 12"
                    @click="addMediaChip(activeModule)"
                  >
                    <Icon name="plus" size="sm" class="mr-1" aria-hidden="true" />
                    {{ t('admin.settings.studioShowcase.addChip') }}
                  </button>
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm"
                    @click="requestRestore(activeModule === 'video' ? 'video_chips' : 'image_chips')"
                  >
                    {{ t('admin.settings.studioShowcase.restoreDefaults') }}
                  </button>
                </template>
              </div>
            </div>

            <div v-if="!currentMediaSection.use_custom_chips" class="flex flex-wrap gap-2">
              <span
                v-for="chip in currentBuiltinChips"
                :key="chip.id"
                class="inline-flex items-center gap-1.5 rounded-full border border-gray-200 bg-gray-50 px-3 py-1 text-xs font-medium text-gray-700 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300"
              >
                <Icon :name="safeIcon(chip.icon)" size="xs" aria-hidden="true" />
                {{ chip.label }}
              </span>
            </div>

            <div v-else class="space-y-3">
              <div
                v-if="!currentMediaSection.chips.length"
                class="rounded-lg border border-dashed border-gray-300 p-5 text-center text-xs text-gray-600 dark:border-dark-600 dark:text-gray-400"
              >
                {{ t('admin.settings.studioShowcase.emptyCustomList') }}
              </div>
              <div
                v-for="(chip, index) in currentMediaSection.chips"
                :key="chip.id"
                class="rounded-lg border border-gray-200 bg-gray-50/50 p-3 space-y-2.5 dark:border-dark-700 dark:bg-dark-800/50"
              >
                <div class="flex flex-wrap items-center gap-2">
                  <Select
                    :model-value="safeIcon(chip.icon)"
                    :options="chipIconOptions"
                    :searchable="false"
                    :aria-label="t('admin.settings.studioShowcase.chipIcon')"
                    class="w-40 shrink-0"
                    data-testid="showcase-chip-icon-select"
                    @update:model-value="(val) => updateChipIcon(chip, val)"
                  >
                    <template #selected="{ option }">
                      <span class="inline-flex min-w-0 items-center gap-2 text-xs font-medium">
                        <Icon
                          :name="safeIcon(String(option?.value ?? chip.icon))"
                          size="sm"
                          class="shrink-0 text-primary-600 dark:text-primary-400"
                          aria-hidden="true"
                        />
                        <span class="truncate">{{ option?.label ?? chipIconLabel(chip.icon) }}</span>
                      </span>
                    </template>
                    <template #option="{ option, selected }">
                      <span class="inline-flex min-w-0 flex-1 items-center gap-2 text-xs">
                        <Icon
                          :name="safeIcon(String(option.value))"
                          size="sm"
                          class="shrink-0 text-primary-600 dark:text-primary-400"
                          aria-hidden="true"
                        />
                        <span class="truncate">{{ option.label }}</span>
                      </span>
                      <Icon
                        v-if="selected"
                        name="check"
                        size="sm"
                        class="shrink-0 text-primary-500"
                        aria-hidden="true"
                      />
                    </template>
                  </Select>
                  <input
                    v-model="chip.label"
                    type="text"
                    maxlength="40"
                    class="input min-w-[140px] flex-1 text-sm"
                    :placeholder="t('admin.settings.studioShowcase.chipLabelPlaceholder')"
                    @input="markDirty"
                  />
                  <div class="flex items-center gap-1">
                    <button
                      type="button"
                      class="btn btn-ghost btn-sm px-2"
                      :disabled="index === 0"
                      :aria-label="t('admin.settings.studioShowcase.moveUp')"
                      @click="moveArrayItem(currentMediaSection.chips, index, -1)"
                    >
                      <Icon name="arrowUp" size="xs" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      class="btn btn-ghost btn-sm px-2"
                      :disabled="index === currentMediaSection.chips.length - 1"
                      :aria-label="t('admin.settings.studioShowcase.moveDown')"
                      @click="moveArrayItem(currentMediaSection.chips, index, 1)"
                    >
                      <Icon name="arrowDown" size="xs" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      class="btn btn-ghost btn-sm px-2 text-red-600 hover:text-red-700 dark:text-red-400"
                      :aria-label="t('common.delete')"
                      @click="removeArrayItem(currentMediaSection.chips, index)"
                    >
                      <Icon name="trash" size="xs" aria-hidden="true" />
                    </button>
                  </div>
                </div>
                <textarea
                  v-model="chip.prompt"
                  rows="2"
                  maxlength="4000"
                  class="input text-xs"
                  :placeholder="t('admin.settings.studioShowcase.promptPlaceholder')"
                  @input="markDirty"
                ></textarea>
              </div>
            </div>
          </div>

          <!-- Section B: Showcase Cards -->
          <div class="space-y-4 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
                  {{ t('admin.settings.studioShowcase.cardsTitle') }}
                </h3>
                <p class="text-xs text-gray-600 dark:text-gray-400">
                  {{ t(activeModule === 'video' ? 'admin.settings.studioShowcase.videoCardsDesc' : 'admin.settings.studioShowcase.imageCardsDesc') }}
                </p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <template v-if="!currentMediaSection.use_custom_cards">
                  <button
                    type="button"
                    class="btn btn-primary btn-sm"
                    :data-testid="`showcase-${activeModule}-cards-customize`"
                    @click="enableMediaCardsCustom(activeModule, true)"
                  >
                    {{ t('admin.settings.studioShowcase.loadDefaultsToEdit') }}
                  </button>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    @click="enableMediaCardsCustom(activeModule, false)"
                  >
                    {{ t('admin.settings.studioShowcase.startBlank') }}
                  </button>
                </template>
                <template v-else>
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    :data-testid="`showcase-${activeModule}-cards-add`"
                    :disabled="currentMediaSection.cards.length >= 12"
                    @click="addMediaCard(activeModule)"
                  >
                    <Icon name="plus" size="sm" class="mr-1" aria-hidden="true" />
                    {{ t('admin.settings.studioShowcase.addCard') }}
                  </button>
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm"
                    @click="requestRestore(activeModule === 'video' ? 'video_cards' : 'image_cards')"
                  >
                    {{ t('admin.settings.studioShowcase.restoreDefaults') }}
                  </button>
                </template>
              </div>
            </div>

            <!-- Built-in cards preview -->
            <div v-if="!currentMediaSection.use_custom_cards" class="grid gap-3 sm:grid-cols-3">
              <div
                v-for="(card, idx) in currentBuiltinCards"
                :key="card.id"
                class="overflow-hidden rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800/70"
              >
                <img
                  :src="resolveMediaCover(card, idx)"
                  alt=""
                  class="aspect-video w-full object-cover"
                />
                <div class="p-3">
                  <span class="inline-block rounded-full bg-gray-100 px-2 py-0.5 text-[11px] font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-300">
                    {{ card.tag }}
                  </span>
                  <div class="mt-1.5 text-sm font-semibold text-gray-900 dark:text-white">{{ card.title }}</div>
                  <p class="mt-0.5 line-clamp-2 text-xs text-gray-600 dark:text-gray-400">{{ card.subtitle }}</p>
                </div>
              </div>
            </div>

            <!-- Custom Media Cards Editor -->
            <div v-else class="space-y-4">
              <div
                v-if="!currentMediaSection.cards.length"
                class="rounded-lg border border-dashed border-gray-300 p-6 text-center text-xs text-gray-600 dark:border-dark-600 dark:text-gray-400"
              >
                {{ t('admin.settings.studioShowcase.emptyCustomList') }}
              </div>
              <div
                v-for="(card, index) in currentMediaSection.cards"
                :key="card.id"
                class="rounded-xl border border-gray-200 bg-white p-4 space-y-3 dark:border-dark-700 dark:bg-dark-800/70"
              >
                <div class="flex items-center justify-between gap-2 border-b border-gray-100 pb-2.5 dark:border-dark-700">
                  <span class="text-xs font-semibold uppercase tracking-wide text-gray-600 dark:text-gray-400 tabular-nums">
                    #{{ index + 1 }}
                  </span>
                  <div class="flex items-center gap-1">
                    <button
                      type="button"
                      class="btn btn-ghost btn-sm px-2"
                      :disabled="index === 0"
                      :aria-label="t('admin.settings.studioShowcase.moveUp')"
                      @click="moveArrayItem(currentMediaSection.cards, index, -1)"
                    >
                      <Icon name="arrowUp" size="xs" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      class="btn btn-ghost btn-sm px-2"
                      :disabled="index === currentMediaSection.cards.length - 1"
                      :aria-label="t('admin.settings.studioShowcase.moveDown')"
                      @click="moveArrayItem(currentMediaSection.cards, index, 1)"
                    >
                      <Icon name="arrowDown" size="xs" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      class="btn btn-ghost btn-sm px-2 text-red-600 hover:text-red-700 dark:text-red-400"
                      :aria-label="t('common.delete')"
                      @click="removeArrayItem(currentMediaSection.cards, index)"
                    >
                      <Icon name="trash" size="xs" aria-hidden="true" />
                    </button>
                  </div>
                </div>

                <div class="grid gap-3 sm:grid-cols-3">
                  <div>
                    <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                      {{ t('admin.settings.studioShowcase.cardTag') }}
                    </label>
                    <input
                      v-model="card.tag"
                      type="text"
                      maxlength="32"
                      class="input text-sm"
                      :placeholder="t('admin.settings.studioShowcase.tagPlaceholder')"
                      @input="markDirty"
                    />
                  </div>
                  <div class="sm:col-span-2">
                    <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                      {{ t('admin.settings.studioShowcase.cardTitle') }} *
                    </label>
                    <input
                      v-model="card.title"
                      type="text"
                      maxlength="80"
                      class="input text-sm"
                      :placeholder="t('admin.settings.studioShowcase.mediaTitlePlaceholder')"
                      @input="markDirty"
                    />
                  </div>
                </div>

                <div>
                  <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                    {{ t('admin.settings.studioShowcase.cardSubtitle') }}
                  </label>
                  <input
                    v-model="card.subtitle"
                    type="text"
                    maxlength="200"
                    class="input text-sm"
                    :placeholder="t('admin.settings.studioShowcase.subtitlePlaceholder')"
                    @input="markDirty"
                  />
                </div>

                <!-- Cover Image -->
                <div>
                  <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                    {{ t('admin.settings.studioShowcase.coverImage') }}
                  </label>
                  <div class="flex flex-wrap items-start gap-3">
                    <div class="h-16 w-28 shrink-0 overflow-hidden rounded-lg border border-gray-200 bg-gray-100 dark:border-dark-600 dark:bg-dark-900">
                      <video
                        v-if="activeModule === 'video' && card.video_url?.trim()"
                        :src="card.video_url.trim()"
                        :poster="resolveMediaCover(card, index)"
                        muted
                        loop
                        playsinline
                        preload="metadata"
                        class="h-full w-full object-cover"
                      />
                      <img
                        v-else
                        :src="resolveMediaCover(card, index)"
                        alt=""
                        class="h-full w-full object-cover"
                      />
                    </div>
                    <div class="min-w-[200px] flex-1 space-y-2">
                      <div class="flex flex-wrap items-center gap-2">
                        <input
                          v-model="card.image_url"
                          type="text"
                          class="input min-w-[180px] flex-1 font-mono text-xs"
                          :placeholder="t('admin.settings.studioShowcase.imageUrlPlaceholder')"
                          @input="markDirty"
                        />
                        <label class="btn btn-secondary btn-sm cursor-pointer">
                          <input
                            type="file"
                            accept="image/png,image/jpeg,image/webp,image/gif"
                            class="hidden"
                            @change="onUploadCover($event, url => { card.image_url = url; markDirty() }, 960)"
                          />
                          <Icon name="upload" size="xs" class="mr-1" aria-hidden="true" />
                          {{ t('admin.settings.studioShowcase.uploadCover') }}
                        </label>
                        <button
                          v-if="card.image_url"
                          type="button"
                          class="btn btn-ghost btn-sm text-xs text-gray-600 dark:text-gray-400"
                          @click="card.image_url = ''; markDirty()"
                        >
                          {{ t('common.clear') }}
                        </button>
                      </div>
                      <p class="text-[11px] text-gray-500 dark:text-gray-400">
                        {{ t('admin.settings.studioShowcase.coverUploadHint') }}
                      </p>
                    </div>
                  </div>
                </div>

                <!-- Optional Video URL (video module only) -->
                <div v-if="activeModule === 'video'">
                  <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                    {{ t('admin.settings.studioShowcase.videoUrl') }}
                  </label>
                  <input
                    v-model="card.video_url"
                    type="text"
                    class="input font-mono text-xs"
                    :placeholder="t('admin.settings.studioShowcase.videoUrlPlaceholder')"
                    @input="markDirty"
                  />
                  <p class="mt-1 text-[11px] text-gray-500 dark:text-gray-400">
                    {{ t('admin.settings.studioShowcase.videoUrlHint') }}
                  </p>
                </div>

                <div>
                  <label class="mb-1 block text-xs font-medium text-gray-700 dark:text-gray-300">
                    {{ t('admin.settings.studioShowcase.prompt') }} *
                  </label>
                  <textarea
                    v-model="card.prompt"
                    rows="3"
                    maxlength="4000"
                    class="input text-sm"
                    :placeholder="t('admin.settings.studioShowcase.promptPlaceholder')"
                    @input="markDirty"
                  ></textarea>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <ConfirmDialog
      :show="restoreTarget !== null"
      :title="t('admin.settings.studioShowcase.restoreDefaults')"
      :message="t('admin.settings.studioShowcase.restoreConfirm')"
      :confirm-text="t('admin.settings.studioShowcase.restoreDefaults')"
      :cancel-text="t('common.cancel')"
      @confirm="confirmRestore"
      @cancel="restoreTarget = null"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon, { type IconName } from '@/components/icons/Icon.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Select from '@/components/common/Select.vue'
import { useAppStore } from '@/stores'
import {
  getStudioShowcaseConfig,
  updateStudioShowcaseConfig,
  type StudioChatShowcaseItem,
  type StudioMediaShowcaseCard,
  type StudioQuickChipItem,
  type StudioShowcaseConfig
} from '@/api/admin/settings'
import { createDefaultStudioShowcaseConfig } from '@/api/studioShowcase'
import {
  STUDIO_CHAT_ROLE_ARTS,
  STUDIO_CHIP_ICONS,
  studioMediaCover,
  applyStudioShowcaseConfig,
  buildBuiltinChatShowcaseItems,
  buildBuiltinImageCards,
  buildBuiltinImageChips,
  buildBuiltinVideoCards,
  buildBuiltinVideoChips,
  isAllowedChipIcon
} from '@/composables/useStudioShowcase'

const props = withDefaults(defineProps<{ active?: boolean }>(), { active: true })

const { t } = useI18n()
const appStore = useAppStore()

type ModuleKey = 'chat' | 'image' | 'video'
type RestoreTarget = 'chat' | 'image_chips' | 'image_cards' | 'video_chips' | 'video_cards'

const modules: Array<{ key: ModuleKey; icon: IconName }> = [
  { key: 'chat', icon: 'chat' },
  { key: 'image', icon: 'sparkles' },
  { key: 'video', icon: 'play' }
]

const activeModule = ref<ModuleKey>('chat')
const loading = ref(false)
const loadedOnce = ref(false)
const loadFailed = ref(false)
const saving = ref(false)
const dirty = ref(false)
const restoreTarget = ref<RestoreTarget | null>(null)
const draft = ref<StudioShowcaseConfig>(createDefaultStudioShowcaseConfig())

const builtinChatPreview = computed(() => buildBuiltinChatShowcaseItems(t))
const currentBuiltinChips = computed(() =>
  activeModule.value === 'video' ? buildBuiltinVideoChips(t) : buildBuiltinImageChips(t)
)
const currentBuiltinCards = computed(() =>
  activeModule.value === 'video' ? buildBuiltinVideoCards(t) : buildBuiltinImageCards(t)
)
const currentMediaSection = computed(() =>
  activeModule.value === 'video' ? draft.value.video : draft.value.image
)

function markDirty() {
  dirty.value = true
}

function safeIcon(icon?: string): IconName {
  return isAllowedChipIcon(icon) ? icon : 'sparkles'
}

function chipIconLabel(icon?: string): string {
  return t(`admin.settings.studioShowcase.chipIcons.${safeIcon(icon)}`)
}

const chipIconOptions = computed(() =>
  STUDIO_CHIP_ICONS.map((iconName) => ({
    value: iconName,
    label: chipIconLabel(iconName)
  }))
)

function updateChipIcon(chip: StudioQuickChipItem, value: unknown) {
  chip.icon = safeIcon(typeof value === 'string' ? value : undefined)
  markDirty()
}

function resolveChatThumb(item: StudioChatShowcaseItem): string {
  if (item.image_url?.trim()) return item.image_url.trim()
  if (item.role_id === 'storyboard' || item.role_id === 'photographer' || item.role_id === 'scriptwriter') {
    return STUDIO_CHAT_ROLE_ARTS[item.role_id]
  }
  return STUDIO_CHAT_ROLE_ARTS.scriptwriter
}

function resolveMediaCover(card: StudioMediaShowcaseCard, idx: number): string {
  if (card.image_url?.trim()) return card.image_url.trim()
  return studioMediaCover(activeModule.value === 'video' ? 'video' : 'image', idx)
}

function moduleStatusLabel(key: ModuleKey): string {
  if (key === 'chat') {
    if (!draft.value.chat.enabled) return t('admin.settings.studioShowcase.statusHidden')
    return draft.value.chat.use_custom
      ? t('admin.settings.studioShowcase.statusCustomCount', { count: draft.value.chat.items.length })
      : t('admin.settings.studioShowcase.statusDefault')
  }
  const sec = key === 'video' ? draft.value.video : draft.value.image
  if (!sec.enabled) return t('admin.settings.studioShowcase.statusHidden')
  return sec.use_custom_chips || sec.use_custom_cards
    ? t('admin.settings.studioShowcase.statusCustom')
    : t('admin.settings.studioShowcase.statusDefault')
}

function moduleStatusClass(key: ModuleKey): string {
  const sec = key === 'chat' ? draft.value.chat : (key === 'video' ? draft.value.video : draft.value.image)
  if (!sec.enabled) return 'bg-gray-200 text-gray-700 dark:bg-dark-700 dark:text-gray-300'
  const isCustom = key === 'chat'
    ? draft.value.chat.use_custom
    : (key === 'video'
        ? (draft.value.video.use_custom_chips || draft.value.video.use_custom_cards)
        : (draft.value.image.use_custom_chips || draft.value.image.use_custom_cards))
  return isCustom
    ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/50 dark:text-primary-200'
    : 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-300'
}

function nextLocalId(prefix: string): string {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`
}

function enableChatCustom(copyDefaults: boolean) {
  draft.value.chat.use_custom = true
  draft.value.chat.items = copyDefaults
    ? buildBuiltinChatShowcaseItems(t).map(item => ({ ...item }))
    : []
  markDirty()
}

function addChatItem() {
  if (draft.value.chat.items.length >= 24) return
  draft.value.chat.use_custom = true
  draft.value.chat.items.push({
    id: nextLocalId('chat'),
    role_id: '',
    title: '',
    prompt: '',
    image_url: ''
  })
  markDirty()
}

function enableMediaChipsCustom(kind: 'image' | 'video', copyDefaults: boolean) {
  const sec = kind === 'video' ? draft.value.video : draft.value.image
  sec.use_custom_chips = true
  sec.chips = copyDefaults
    ? (kind === 'video' ? buildBuiltinVideoChips(t) : buildBuiltinImageChips(t)).map(c => ({ ...c }))
    : []
  markDirty()
}

function addMediaChip(kind: 'image' | 'video') {
  const sec = kind === 'video' ? draft.value.video : draft.value.image
  if (sec.chips.length >= 12) return
  sec.use_custom_chips = true
  sec.chips.push({
    id: nextLocalId(`${kind}-chip`),
    icon: kind === 'video' ? 'play' : 'sparkles',
    label: '',
    prompt: ''
  })
  markDirty()
}

function enableMediaCardsCustom(kind: 'image' | 'video', copyDefaults: boolean) {
  const sec = kind === 'video' ? draft.value.video : draft.value.image
  sec.use_custom_cards = true
  sec.cards = copyDefaults
    ? (kind === 'video' ? buildBuiltinVideoCards(t) : buildBuiltinImageCards(t)).map(c => ({ ...c }))
    : []
  markDirty()
}

function addMediaCard(kind: 'image' | 'video') {
  const sec = kind === 'video' ? draft.value.video : draft.value.image
  if (sec.cards.length >= 12) return
  sec.use_custom_cards = true
  sec.cards.push({
    id: nextLocalId(`${kind}-card`),
    tag: '',
    title: '',
    subtitle: '',
    prompt: '',
    image_url: '',
    video_url: ''
  })
  markDirty()
}

function moveArrayItem<T>(arr: T[], index: number, delta: -1 | 1) {
  const target = index + delta
  if (target < 0 || target >= arr.length) return
  const [item] = arr.splice(index, 1)
  arr.splice(target, 0, item)
  markDirty()
}

function removeArrayItem<T>(arr: T[], index: number) {
  arr.splice(index, 1)
  markDirty()
}

function requestRestore(target: RestoreTarget) {
  restoreTarget.value = target
}

function confirmRestore() {
  const target = restoreTarget.value
  restoreTarget.value = null
  if (!target) return
  if (target === 'chat') {
    draft.value.chat.use_custom = false
    draft.value.chat.items = []
  } else if (target === 'image_chips') {
    draft.value.image.use_custom_chips = false
    draft.value.image.chips = []
  } else if (target === 'image_cards') {
    draft.value.image.use_custom_cards = false
    draft.value.image.cards = []
  } else if (target === 'video_chips') {
    draft.value.video.use_custom_chips = false
    draft.value.video.chips = []
  } else if (target === 'video_cards') {
    draft.value.video.use_custom_cards = false
    draft.value.video.cards = []
  }
  markDirty()
}

async function compressImageToDataUrl(file: File, maxWidth: number): Promise<string> {
  if (!/^image\/(png|jpeg|jpg|webp|gif)$/i.test(file.type)) {
    throw new Error(t('admin.settings.studioShowcase.invalidImageType'))
  }
  if (file.size > 10 * 1024 * 1024) {
    throw new Error(t('admin.settings.studioShowcase.imageTooLarge'))
  }
  const objectUrl = URL.createObjectURL(file)
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image()
      el.onload = () => resolve(el)
      el.onerror = () => reject(new Error(t('admin.settings.studioShowcase.imageDecodeFailed')))
      el.src = objectUrl
    })
    const scale = Math.min(1, maxWidth / Math.max(1, img.naturalWidth || img.width))
    const width = Math.max(1, Math.round((img.naturalWidth || img.width) * scale))
    const height = Math.max(1, Math.round((img.naturalHeight || img.height) * scale))
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error(t('admin.settings.studioShowcase.imageDecodeFailed'))
    ctx.drawImage(img, 0, 0, width, height)

    for (const quality of [0.84, 0.72, 0.58]) {
      const webp = canvas.toDataURL('image/webp', quality)
      const dataUrl = webp.startsWith('data:image/webp;base64,')
        ? webp
        : canvas.toDataURL('image/jpeg', quality)
      if (dataUrl.length <= 360 * 1024) return dataUrl
    }
    throw new Error(t('admin.settings.studioShowcase.imageTooLarge'))
  } finally {
    URL.revokeObjectURL(objectUrl)
  }
}

async function onUploadCover(event: Event, assign: (url: string) => void, maxWidth: number) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    const dataUrl = await compressImageToDataUrl(file, maxWidth)
    assign(dataUrl)
  } catch (err) {
    appStore.showError(err instanceof Error ? err.message : t('admin.settings.studioShowcase.imageDecodeFailed'))
  }
}

function validateBeforeSave(): string | null {
  if (draft.value.chat.use_custom) {
    for (let i = 0; i < draft.value.chat.items.length; i++) {
      const item = draft.value.chat.items[i]
      if (!item.title.trim() || !item.prompt.trim()) {
        return t('admin.settings.studioShowcase.validationChatRequired', { n: i + 1 })
      }
    }
  }
  for (const kind of ['image', 'video'] as const) {
    const sec = kind === 'video' ? draft.value.video : draft.value.image
    const modName = t(`admin.settings.studioShowcase.modules.${kind}`)
    if (sec.use_custom_chips) {
      for (let i = 0; i < sec.chips.length; i++) {
        if (!sec.chips[i].label.trim() || !sec.chips[i].prompt.trim()) {
          return t('admin.settings.studioShowcase.validationChipRequired', { module: modName, n: i + 1 })
        }
      }
    }
    if (sec.use_custom_cards) {
      for (let i = 0; i < sec.cards.length; i++) {
        if (!sec.cards[i].title.trim() || !sec.cards[i].prompt.trim()) {
          return t('admin.settings.studioShowcase.validationCardRequired', { module: modName, n: i + 1 })
        }
      }
    }
  }
  return null
}

async function loadConfig(force = false) {
  if (loading.value || (loadedOnce.value && !force)) return
  loading.value = true
  loadFailed.value = false
  try {
    draft.value = await getStudioShowcaseConfig()
    loadedOnce.value = true
    dirty.value = false
  } catch (err) {
    loadFailed.value = true
    appStore.showError(err instanceof Error ? err.message : t('admin.settings.studioShowcase.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function saveConfig() {
  if (loadFailed.value || !loadedOnce.value) return
  const errMsg = validateBeforeSave()
  if (errMsg) {
    appStore.showError(errMsg)
    return
  }
  saving.value = true
  try {
    const updated = await updateStudioShowcaseConfig(draft.value)
    draft.value = updated
    dirty.value = false
    applyStudioShowcaseConfig(updated)
    appStore.showSuccess(t('admin.settings.studioShowcase.saveSuccess'))
  } catch (err) {
    const msg = (err as { response?: { data?: { message?: string } }; message?: string })?.response?.data?.message
      || (err instanceof Error ? err.message : '')
      || t('admin.settings.studioShowcase.saveFailed')
    appStore.showError(msg)
  } finally {
    saving.value = false
  }
}

watch(
  () => props.active,
  (isActive) => {
    if (isActive && !loadedOnce.value) {
      void loadConfig()
    }
  },
  { immediate: true }
)
</script>
