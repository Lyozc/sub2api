<template>
  <WorkbenchLayout
    v-model:fullscreen="fullscreen"
    class="video-studio"
    :class="{ 'is-hero-mode': isHeroEmpty, 'is-reversing': reverseOpen }"
    :label="t('videoStudio.title')"
    v-model:rail-collapsed="railCollapsed"
    :rail-close-label="L.collapseRail"
  >
    <template #rail>
      <div class="rail-head">
        <div class="results-title">
          <h2>{{ L.recent }}</h2>
          <span class="count-badge">{{ totalCount }}</span>
        </div>
        <div class="rail-head-actions">
          <button class="icon-button rail-close" type="button" :aria-label="L.collapseRail" :title="L.collapseRail" @click="railCollapsed = true">
            <Icon name="chevronLeft" size="sm" />
          </button>
        </div>
      </div>
      <div class="rail-tools">
        <div class="result-filters" role="group" :aria-label="t('videoStudio.filterResults')">
          <button
            v-for="value in resultFilters"
            :key="value"
            type="button"
            :class="{ selected: resultFilter === value }"
            :aria-pressed="resultFilter === value"
            @click="resultFilter = value"
          >
            {{ t(`videoStudio.filter${value}`) }}<span v-if="value === 'active' && activeCount">{{ activeCount }}</span>
          </button>
        </div>
        <label class="result-search"
          ><Icon name="search" size="sm" aria-hidden="true" /><input
            v-model="search"
            :placeholder="t('videoStudio.searchCreations')"
            :aria-label="t('videoStudio.searchCreations')"
        /></label>
      </div>
      <div class="legacy-notice">
        <StudioLegacyHistory kind="video" @imported="reloadImportedHistory" />
      </div>
      <ul
        v-if="conversationsReady && visibleTasks.length"
        class="rail-list"
        :aria-label="L.recent"
        @keydown="onRailKeydown"
      >
        <li v-for="task in visibleTasks" :key="task.taskId">
          <button
            type="button"
            class="rail-item"
            :data-rail-task="task.taskId"
            :class="{ selected: viewMode === 'preview' && previewTask?.taskId === task.taskId }"
            :aria-current="viewMode === 'preview' && previewTask?.taskId === task.taskId ? 'true' : undefined"
            :aria-label="`${L.previewTask}: ${task.prompt}`"
            @click="openRailPreview(task)"
          >
            <span class="rail-status" :class="task.status" aria-hidden="true"
              ><Icon
                :name="task.status === 'done' ? 'play' : task.status === 'failed' ? 'exclamationCircle' : 'refresh'"
                size="xs"
            /></span>
            <span class="rail-text">
              <strong>{{ task.prompt }}</strong>
              <small>{{ task.model }} · {{ task.motion ? t('videoStudio.motionMode') : task.seconds + 's' }}</small>
            </span>
          </button>
        </li>
      </ul>
      <p v-else-if="conversationsReady" class="rail-empty">
        {{ t(totalCount ? 'videoStudio.noMatchingCreations' : 'videoStudio.emptyTasks') }}
      </p>
      <footer class="results-footnote">
        <Icon name="inbox" size="xs" aria-hidden="true" /><span>{{ t('videoStudio.historyNote') }}</span>
      </footer>
    </template>

    <template #header>
      <div v-if="reverseOpen" class="reverse-header">
        <div class="creation-modes" role="group" :aria-label="L.mode">
          <button type="button" aria-pressed="false" @click="setCreationMode('t2v')">{{ t('videoStudio.modeText2Video') }}</button>
          <button type="button" aria-pressed="false" @click="setCreationMode('i2v')">{{ t('videoStudio.modeImage2Video') }}</button>
          <button type="button" class="selected" aria-pressed="true">{{ t('videoStudio.reverse.title') }}</button>
        </div>
        <button v-if="fullscreen" type="button" class="icon-button" :aria-label="L.exitFullscreen" @click="fullscreen = false">
          <Icon name="minimize" size="sm" />
        </button>
      </div>
      <div v-else-if="!isHeroEmpty" class="results-header">
        <h1 class="visually-hidden">{{ t('videoStudio.myCreations') }}</h1>
        <span v-if="activeCount" class="active-tasks-pill" role="status">
          <span class="active-tasks-dot" aria-hidden="true"></span>
          {{ t('videoStudio.activeTasks', { n: activeCount }) }}
        </span>
        <div class="ml-auto flex shrink-0 items-center gap-2">
          <div class="result-filters view-switch" role="group" :aria-label="L.viewMode">
            <button
              v-for="value in ['gallery', 'preview'] as const"
              :key="value"
              type="button"
              :class="{ selected: viewMode === value }"
              :aria-pressed="viewMode === value"
              @click="viewMode = value"
            >
              {{ L[value] }}
            </button>
          </div>
          <button
            v-if="completedTasks.length >= 2"
            type="button"
            class="sequence-btn"
            data-testid="video-sequence-preview"
            @click="sequenceOpen = true"
          >
            <Icon name="film" size="xs" aria-hidden="true" />
            <span>{{ t('videoStudio.sequencePreview') }}</span>
          </button>
          <button
            type="button"
            class="icon-button"
            :aria-label="fullscreen ? L.exitFullscreen : L.fullscreen"
            :title="fullscreen ? L.exitFullscreen : L.fullscreen"
            :aria-pressed="fullscreen"
            @click="fullscreen = !fullscreen"
          >
            <Icon :name="fullscreen ? 'minimize' : 'maximize'" size="sm" />
          </button>
        </div>
      </div>
    </template>

    <KeepAlive :key="reverseSession">
      <VideoReverseStudio v-if="reverseOpen" @apply-video="applyReverseVideo" />
    </KeepAlive>
    <div v-if="!reverseOpen && initError" class="studio-notice error" role="alert">
      <span>{{ initError }}</span
      ><button type="button" @click="retryInit">
        {{ t('imageStudio.retryInit') }}
      </button>
    </div>
    <div v-if="!reverseOpen && conversationStorageError && !conversationInitError" class="studio-notice error" role="alert">
      <span>{{ t('videoStudio.conversationSaveFailed') }}</span
      ><button type="button" @click="persistConversations">
        {{ t('imageStudio.retry') }}
      </button>
    </div>
    <div v-if="!reverseOpen && modelsReady && !models.length && !initError" class="studio-notice warning" role="alert">
      <span>{{ t('videoStudio.noModelsRecovery') }}</span>
      <button type="button" @click="retryInit">{{ t('imageStudio.retryInit') }}</button>
    </div>
    <div v-if="!reverseOpen" ref="resultList" class="results-scroll">
      <div v-if="conversationInitError" class="empty-results" role="alert">
        <p>{{ conversationInitError }}</p>
        <button type="button" class="action primary" @click="initVideoConversations">{{ t('common.retry') }}</button>
      </div>
      <div v-else-if="!conversationsReady" class="empty-results" role="status">
        <span class="button-spinner"></span>
        <p>{{ t('videoStudio.loadingConversations') }}</p>
      </div>
      <template v-else-if="canvasTasks.length">
        <div v-if="viewMode === 'gallery'" class="results-grid">
          <VideoGenerationCard
            v-for="task in canvasTasks"
            :key="task.taskId"
            :task="task"
            :now="now"
            :starred="isVideoTaskStarred(task)"
            @reuse="continueCreation"
            @extend-frame="onExtendLastFrame"
            @frame-to-image="onFrameToImage"
            @frame-capture-error="onFrameCaptureError"
            @switch-model-retry="onSwitchModelRetry"
            @toggle-star="onToggleTaskStar"
            @save-prompt="onSaveVideoPrompt"
            @delete="onDeleteVideoTask"
          />
        </div>
        <div v-else-if="previewTask" class="preview-stage">
          <VideoGenerationCard
            :key="previewTask.taskId"
            :task="previewTask"
            :now="now"
            :starred="isVideoTaskStarred(previewTask)"
            @reuse="continueCreation"
            @extend-frame="onExtendLastFrame"
            @frame-to-image="onFrameToImage"
            @frame-capture-error="onFrameCaptureError"
            @switch-model-retry="onSwitchModelRetry"
            @toggle-star="onToggleTaskStar"
            @save-prompt="onSaveVideoPrompt"
            @delete="onDeleteVideoTask"
          />
        </div>
        <p v-else class="rail-empty">{{ L.nothingToPreview }}</p>
      </template>
      <StudioPolloHeroHeader
        v-else-if="isHeroEmpty"
        icon="play"
        :title="t('canvas.pollo.videoHeroTitle')"
        :subtitle="t('canvas.pollo.videoHeroSubtitle')"
      />
      <div v-else class="empty-results">
        <div class="empty-visual" aria-hidden="true">
          <div class="empty-frame back"></div>
          <div class="empty-frame front"><Icon name="play" size="lg" /><span class="frame-corner"></span></div>
          <span class="empty-spark"><Icon name="sparkles" size="sm" /></span>
        </div>
        <h3>
          {{ t(totalCount ? 'videoStudio.noMatchingCreations' : 'videoStudio.emptyTasks') }}
        </h3>
        <p>
          {{ totalCount ? t('videoStudio.tryOtherFilter') : L.emptyHint }}
        </p>
      </div>
    </div>

    <template v-if="!reverseOpen" #composer>
      <section v-if="videoStoryboardQueue.length" class="storyboard-queue" data-testid="video-storyboard-queue" :aria-label="t('videoStudio.queueTitle', { n: videoStoryboardQueue.length })">
        <header class="sbq-head">
          <strong class="sbq-title">
            <Icon name="film" size="xs" aria-hidden="true" />
            <span>{{ t('videoStudio.queueTitle', { n: videoStoryboardQueue.length }) }}</span>
          </strong>
          <div class="sbq-head-actions">
            <button
              type="button"
              class="sbq-btn primary"
              data-testid="video-queue-submit-all"
              :disabled="!includedQueueItems.length || !canSubmitQueue"
              @click="submitStoryboardQueue"
            >
              <Icon name="play" size="xs" aria-hidden="true" />
              <span>{{ t('videoStudio.queueSubmitAll', { n: includedQueueItems.length }) }}</span>
            </button>
            <button type="button" class="sbq-btn" @click="clearVideoStoryboardQueue">
              {{ t('videoStudio.queueClear') }}
            </button>
          </div>
        </header>
        <ul class="sbq-list">
          <li v-for="(item, idx) in videoStoryboardQueue" :key="item.id" class="sbq-item" :class="{ muted: !item.included }">
            <input
              type="checkbox"
              :checked="item.included"
              :aria-label="item.prompt"
              @change="toggleVideoQueueItem(item.id)"
            />
            <span class="sbq-idx tabular-nums">{{ idx + 1 }}</span>
            <input
              type="text"
              class="sbq-input"
              :value="item.prompt"
              :aria-label="`${t('videoStudio.queueLoadShot')} ${idx + 1}`"
              @input="updateVideoQueueItem(item.id, ($event.target as HTMLInputElement).value)"
            />
            <button type="button" class="sbq-mini" @click="loadQueueShot(item.id)">
              {{ t('videoStudio.queueLoadShot') }}
            </button>
            <button
              type="button"
              class="sbq-mini danger"
              :aria-label="t('common.delete')"
              :title="t('common.delete')"
              @click="removeVideoQueueItem(item.id)"
            >
              <Icon name="x" size="xs" />
            </button>
          </li>
        </ul>
      </section>
      <form class="composer pollo-omni-box" @submit.prevent="send" @dragover.prevent @drop.prevent="onRefDrop" @paste="onPaste">
        <StudioCloudTabs v-if="isHeroEmpty" />
        <StudioSlashMenu
          ref="slashMenu"
          :model-value="prompt"
          mode="video"
          :can-polish="polishEnabled && canPolish"
          :disabled="!conversationsReady"
          @insert-prompt="onSlashPrompt"
          @action="onSlashAction"
        />
        <KlingMotionFields v-if="motionActive" />
        <div v-else-if="mode === 'i2v'" class="ref-strip" :aria-busy="preparingFirstFrame">
          <template v-if="hasKlingReferenceControls()">
            <figure v-for="item in klingRefThumbs" :key="item.name" class="ref-thumb">
              <img :src="item.url" :alt="item.name" referrerpolicy="no-referrer" />
              <button
                type="button"
                :aria-label="t('videoStudio.removeReference', { name: item.name })"
                :disabled="preparingFirstFrame"
                @click="removeKlingReference(item.name)"
              >
                <Icon name="x" size="xs" />
              </button>
            </figure>
          </template>
          <figure v-else-if="refImages.length" class="ref-thumb">
            <img :src="refImages[0].url" :alt="t('videoStudio.firstFrame')" />
            <button type="button" :aria-label="t('videoStudio.removeFirstFrame')" @click="clearFirstFrame">
              <Icon name="x" size="xs" />
            </button>
          </figure>
          <button type="button" class="text-action" @click="showPicker = true">
            <Icon name="inbox" size="xs" />{{ t('videoStudio.materials') }}
          </button>
          <span v-if="preparingFirstFrame" class="settings-note" role="status">{{ t('videoStudio.preparingFrame') }}</span>
          <button
            v-else-if="!hasKlingReferenceControls() && !refImages.length"
            type="button"
            class="text-action ref-upload-hint"
            @click="onPlus"
          >
            <Icon name="upload" size="xs" aria-hidden="true" />{{ L.upload }}
          </button>
          <span v-else-if="referenceHint" class="settings-note" role="status">{{ referenceHint }}</span>
        </div>
        <div class="composer-main pollo-omni-top">
          <button
            type="button"
            v-if="!motionActive" class="plus-button pollo-ref-slot"
            :aria-label="L.upload"
            :title="L.upload"
            :disabled="!conversationsReady || preparingFirstFrame"
            @click="onPlus"
          >
            <Icon name="plus" size="md" />
          </button>
          <input
            ref="fileInput"
            hidden
            type="file"
            tabindex="-1"
            accept="image/png,image/jpeg,image/webp"
            :aria-label="t('videoStudio.addFrame')"
            @change="onRefFilesChange"
          />
          <div class="prompt-box">
            <label for="video-prompt" class="visually-hidden">{{ t('videoStudio.describeIdea') }}</label>
            <textarea
              id="video-prompt"
              ref="promptInput"
              v-model="prompt"
              data-testid="video-prompt"
              :maxlength="capabilities.prompt_max"
              rows="2"
              :disabled="!conversationsReady"
              :placeholder="t('videoStudio.promptPlaceholder')"
              @keydown="onComposerKeydown"
              @input="autoGrowPrompt"
            ></textarea>
            <div v-if="prompt.length > 0" class="prompt-bottom">
              <span>{{ prompt.length }} / {{ capabilities.prompt_max }}</span>
            </div>
          </div>
          <StudioPromptPicker
            testid="video-prompt-picker"
            :disabled="!conversationsReady"
            @pick="insertPromptFromPicker"
          />
        </div>
        <p v-if="contextTaskId !== null" class="settings-note reused-note">
          {{ t('videoStudio.parametersLoaded')
          }}<button type="button" class="text-action" @click="contextTaskId = null">
            {{ t('videoStudio.clearContext') }}
          </button>
        </p>
        <div class="composer-toolbar pollo-omni-bar">
          <div class="creation-modes" role="group" :aria-label="L.mode">
            <button
              v-for="value in ['t2v', 'i2v'] as const"
              :key="value"
              type="button"
              :class="{ selected: !motionActive && mode === value }"
              :aria-pressed="!motionActive && mode === value"
              @click="setCreationMode(value)"
            >
              <Icon :name="value === 't2v' ? 'edit' : 'inbox'" size="xs" aria-hidden="true" />{{
                t(value === 't2v' ? 'videoStudio.modeText2Video' : 'videoStudio.modeImage2Video')
              }}
            </button>
            <button v-if="motionAvailable" type="button" data-testid="motion-mode" :class="{ selected: motionActive }" :aria-pressed="motionActive" @click="enableMotion">
              {{ t('videoStudio.motionMode') }}
            </button>
            <button type="button" data-testid="video-reverse" aria-pressed="false" @click="reverseOpen = true">
              <Icon name="film" size="xs" aria-hidden="true" />{{ t('videoStudio.reverse.title') }}
            </button>
          </div>

          <span class="pollo-sep" aria-hidden="true"></span>

          <WorkbenchPopover
            ref="modelPopover"
            :label="t('imageStudio.model')"
            :width="340"
            :disabled="!modelsReady"
            testid="video-model"
          >
            <template #trigger>
              <Icon name="sparkles" size="xs" aria-hidden="true" /><span class="chip-text">{{
                selectedModelOption ? selectedModelOption.id : L.selectModel
              }}</span
              ><Icon name="chevronDown" size="xs" aria-hidden="true" />
            </template>
            <template #default="{ close }">
            <h3 class="pop-title" id="video-model">{{ t('imageStudio.model') }}</h3>
            <p v-if="!modelOptions.length || !selectedModel" class="settings-note" role="status">{{ t('videoStudio.chooseModel') }}</p>
            <div v-if="modelOptions.length" class="model-options" role="radiogroup" aria-labelledby="video-model">
              <button
                v-for="option in modelOptions"
                :key="option.value"
                type="button"
                role="radio"
                class="model-option"
                :class="{ selected: selectedModel === option.value }"
                :aria-checked="selectedModel === option.value"
                :data-model-key="option.value"
                @click="chooseModel(option.value, close)"
              >
                <strong>{{ option.label }}</strong>
              </button>
            </div>
            </template>
          </WorkbenchPopover>

          <template v-if="isKling && capabilities.native_audio">
            <span class="pollo-sep" aria-hidden="true"></span>
            <span class="pollo-inline-btn is-active" role="note" :title="t('videoStudio.soundNativeHint')">
              <span aria-hidden="true">♪</span>
              <span>{{ t('videoStudio.soundNative') }}</span>
            </span>
          </template>
          <template v-else-if="isKling && capabilities.sound">
            <span class="pollo-sep" aria-hidden="true"></span>
            <button
              type="button"
              class="pollo-inline-btn"
              :class="{ 'is-active': klingSettings.sound === 'on' }"
              :disabled="!audioAllowed"
              :title="t('videoStudio.sound')"
              @click="klingSettings.sound = klingSettings.sound === 'on' ? 'off' : 'on'"
            >
              <span aria-hidden="true">♪</span>
              <span>{{ t(klingSettings.sound === 'on' ? 'videoStudio.soundOn' : 'videoStudio.soundOff') }}</span>
            </button>
          </template>

          <WorkbenchPopover
            v-if="!motionActive && mode === 'i2v' && hasKlingReferenceControls()"
            ref="refPopover"
            :label="L.references"
            :width="400"
          >
            <template #trigger>
              <Icon name="inbox" size="xs" aria-hidden="true" /><span class="chip-text">{{
                t(klingReferences.mode === 'frames' ? (usesDreaminaVideo ? 'videoStudio.dreaminaFrames' : isKling45(model) ? 'videoStudio.klingFrames' : 'videoStudio.referenceFrames') : isKling45(model) ? 'videoStudio.sheetMode' : 'videoStudio.referenceOmni')
              }}</span>
            </template>
            <VideoReferenceControls @pick="refPopover?.close(); showPicker = true" />
          </WorkbenchPopover>

          <span class="pollo-sep" aria-hidden="true"></span>

          <WorkbenchPopover v-if="!motionActive" class="video-output" :label="L.output" :width="380">
            <template #trigger>
              <span class="chip-text">{{ outputSummary }}</span>
              <Icon name="slidersHorizontal" size="xs" aria-hidden="true" />
            </template>
            <div class="settings-panel">
              <VideoParameterControls
                v-model:resolution="selectedResolution"
                v-model:duration="seconds"
                v-model:ratio="videoSize"
                v-model:quantity="quantity"
                :max-quantity="usesDreaminaVideo ? 1 : 4"
                :resolution-options="resolutionOptions"
                :supported-resolutions="supportedResolutions"
                :duration-min="durationRange.min"
                :duration-max="durationRange.max"
                :duration-step="durationRange.step"
                :duration-ticks="durationRange.ticks"
                :allowed-durations="capabilities.durations"
                :ratios="aspectOptions"
                :labels="parameterLabels"
              />
              <label v-if="capabilities.hdr && ['1080p', '4k'].includes(selectedResolution)" class="settings-note">
                <input v-model="klingSettings.hdr" type="checkbox" /> HDR
              </label>
              <p v-if="isKling45(model)" class="settings-note">
                {{ t(quantity > 1 ? 'videoStudio.klingBatchHint' : 'videoStudio.klingTierHint') }}
              </p>
            </div>
            <template #footer="{ close }">
              <div class="output-footer">
                <div class="cost-estimate">
                  <strong>{{ estimatedCost }}</strong>
                  <small v-if="estimateBreakdown">{{ estimateBreakdown }}</small>
                </div>
                <button type="button" class="output-close" @click="close(true)">{{ t('common.close') }}</button>
              </div>
            </template>
          </WorkbenchPopover>

          <WorkbenchPopover :label="L.advanced" :width="360">
            <template #trigger>
              <Icon name="cog" size="xs" aria-hidden="true" /><span class="chip-text advanced-label">{{ L.advanced }}</span>
            </template>
            <template v-if="isKling && hasAdvancedSettings"
              ><div v-if="capabilities.modes.length && !isKling45(model)" class="setting-field">
                <h3>{{ t('videoStudio.generationMode') }}</h3>
                <div class="setting-choices">
                  <button
                    v-for="value in capabilities.modes"
                    :key="value"
                    type="button"
                    :class="{ selected: klingSettings.mode === value }"
                    :aria-pressed="klingSettings.mode === value"
                    @click="klingSettings.mode = value as 'std' | 'pro'"
                  >
                    {{ t(value === 'pro' ? 'videoStudio.professionalMode' : 'videoStudio.standardMode') }}
                  </button>
                </div>
              </div>
              <div v-if="capabilities.sound" class="setting-field">
                <h3>{{ t('videoStudio.sound') }}</h3>
                <div class="setting-choices">
                  <button
                    v-for="value in ['', 'on', 'off'] as const"
                    :key="value"
                    type="button"
                    :class="{ selected: klingSettings.sound === value }"
                    :aria-pressed="klingSettings.sound === value"
                    :disabled="value === 'on' && !audioAllowed"
                    @click="klingSettings.sound = value"
                  >
                    {{
                      t(
                        value === 'on'
                          ? 'videoStudio.soundOn'
                          : value === 'off'
                            ? 'videoStudio.soundOff'
                            : 'videoStudio.upstreamDefault'
                      )
                    }}
                  </button>
                </div>
                <p v-if="!audioAllowed" class="settings-note">
                  {{ t('videoStudio.audioResolutionHint') }}
                </p>
              </div>
              <label v-if="capabilities.negative_prompt" class="ai-field" for="video-negative-prompt"
                >{{ t('videoStudio.negativePrompt')
                }}<textarea
                  id="video-negative-prompt"
                  v-model="klingSettings.negativePrompt"
                  class="setting-input"
                  rows="2"
                  maxlength="2500"
                  :placeholder="t('videoStudio.negativePromptPlaceholder')"
                ></textarea></label
              ><label v-if="capabilities.cfg_scale" class="ai-field" for="video-cfg-scale"
                >{{ t('videoStudio.cfgScale')
                }}<input
                  id="video-cfg-scale"
                  :value="klingSettings.cfgScale ?? ''"
                  class="setting-input"
                  type="number"
                  min="0"
                  max="1"
                  step="0.1"
                  :placeholder="t('videoStudio.upstreamDefault')"
                  :aria-invalid="!cfgValid"
                  @input="setCfgScale"
                /><span class="settings-note" :class="{ 'setting-error': !cfgValid }">{{
                  t('videoStudio.cfgScaleHint')
                }}</span></label
              >
            </template>
            <ChatDrawToolbarSelect
              v-if="compact"
              testid="video-camera-motion"
              :menu-min-width="160"
              :model-value="cameraMotionId"
              :options="cameraMotionOptions"
              :label="t('videoStudio.cameraMotion')"
              :disabled="!conversationsReady"
              @change="setCameraMotion"
            />
            <div class="polish-content">
              <h3 class="pop-title">{{ t('canvasChat.polishSettings') }}</h3>
              <button
                type="button"
                role="switch"
                class="polish-toggle"
                :aria-checked="polishEnabled"
                @click="togglePolish"
              >
                <span>{{ t('canvasChat.polish') }}</span
                ><span class="switch-track" :class="{ enabled: polishEnabled }"><i></i></span></button
              ><template v-if="polishEnabled"
                ><div v-if="!aiKeys.length && !aiOptionsLoading" class="ai-field">
                  <span>{{ t('canvas.aiNoKeys') }}</span>
                  <button
                    type="button"
                    class="pollo-inline-btn is-active self-start"
                    :disabled="creatingStudioKey"
                    @click="createStudioDefaultKey"
                  >
                    <Icon name="plus" size="xs" aria-hidden="true" />
                    <span>{{ t(creatingStudioKey ? 'studioChat.quickCreatingKey' : 'studioChat.quickCreateKey') }}</span>
                  </button>
                </div>
                <div v-else class="flex flex-wrap items-center gap-2 pt-1">
                  <ChatDrawToolbarSelect
                    testid="video-polish-key"
                    :menu-min-width="180"
                    :model-value="aiKeyId"
                    :options="keyOptions"
                    :label="t('canvasChat.polishKey')"
                    :empty-text="t('canvas.aiNoKeys')"
                    @change="setAIKey"
                  />
                  <ChatDrawToolbarSelect
                    testid="video-polish-model"
                    :menu-min-width="220"
                    :model-value="aiModel"
                    :options="aiModelOptions"
                    :label="t('canvasChat.polishModel')"
                    :disabled="!aiModels.length"
                    :empty-text="t('canvas.aiNoModels')"
                    @change="setAIModel"
                  />
                </div>
              </template>
            </div>
          </WorkbenchPopover>

          <ChatDrawToolbarSelect
            v-if="!compact"
            class="video-motion"
            testid="video-camera-motion"
            :menu-min-width="160"
            :model-value="cameraMotionId"
            :options="cameraMotionOptions"
            :label="t('videoStudio.cameraMotion')"
            :disabled="!conversationsReady"
            @change="setCameraMotion"
          />

          <button
            v-if="polishEnabled"
            type="button"
            class="pollo-inline-btn is-active"
            data-testid="video-polish"
            :disabled="!canPolish"
            :aria-busy="aiLoading"
            :aria-label="t('canvasChat.polishDraft')"
            :title="t('canvasChat.polishDraft')"
            @click="onAIPrompt"
          >
            <span v-if="aiLoading" class="button-spinner"></span><Icon v-else name="sparkles" size="xs" aria-hidden="true" /><span class="hidden sm:inline">{{
              t('canvasChat.polish')
            }}</span>
          </button>

          <div class="send-group">
            <div
              class="cost-estimate tabular-nums"
              :class="inlineEstimatedCost || preparingFirstFrame ? 'hidden sm:block' : 'visually-hidden'"
              data-testid="video-cost-estimate"
              aria-live="polite"
              :title="estimateBreakdown || estimatedCost"
            >
              <strong>{{ preparingFirstFrame ? t('videoStudio.preparingFrame') : (inlineEstimatedCost || estimatedCost) }}</strong>
              <small v-if="estimateBreakdown && !preparingFirstFrame" data-testid="video-cost-breakdown" class="visually-hidden">{{ estimateBreakdown }}</small>
            </div>
            <button
              class="generate-button pollo-send-pill tabular-nums"
              data-testid="video-send"
              type="submit"
              :disabled="!canSend"
              :title="sendDisabledReason || (estimatedCost ? `${estimatedCost}${estimateBreakdown ? ` (${estimateBreakdown})` : ''}` : t('videoStudio.generateN', { n: quantity }))"
              :aria-label="usesDreaminaVideo ? t('videoStudio.dreaminaGetQuote') : [t('videoStudio.generateN', { n: quantity }), inlineEstimatedCost].filter(Boolean).join(' · ')"
            >
              <template v-if="usesDreaminaVideo">
                <Icon name="sparkles" size="xs" aria-hidden="true" />
                <span>{{ t('videoStudio.dreaminaGetQuote') }}</span>
              </template>
              <template v-else>
                <Icon name="arrowUp" class="hidden sm:block" size="sm" aria-hidden="true" />
                <span>{{ t('videoStudio.generateBtn') }}<template v-if="quantity > 1"> ×{{ quantity }}</template></span>
                <span v-if="inlineEstimatedCost" class="sm:hidden">· {{ inlineEstimatedCost }}</span>
              </template>
            </button>
          </div>
        </div>
      </form>
    </template>

    <template v-if="isHeroEmpty" #heroFooter>
      <StudioPolloShowcase kind="video" @pick="applyShowcasePrompt">
        <StudioCloudGallery v-if="cloud?.enabled.value && activeTab === 'video'" mode="video" />
      </StudioPolloShowcase>
    </template>

    <template #overlay>
      <CanvasImagePicker v-if="showPicker" :max-select="1" @close="showPicker = false" @import="onImportFromImage" />
      <StudioVideoSequencePlayer :open="sequenceOpen" :tasks="completedTasks" @close="sequenceOpen = false" />
    </template>
  </WorkbenchLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import StudioLegacyHistory from './StudioLegacyHistory.vue'
import StudioPolloHeroHeader from './StudioPolloHeroHeader.vue'
import StudioCloudTabs from './StudioCloudTabs.vue'
import StudioCloudGallery from './StudioCloudGallery.vue'
import { useCloud, useCloudStart } from './studioCloud'
import StudioPolloShowcase from './StudioPolloShowcase.vue'
import StudioPromptPicker from './StudioPromptPicker.vue'
import StudioSlashMenu, { type SlashActionName } from './StudioSlashMenu.vue'
import ChatDrawToolbarSelect from './chatdraw/ChatDrawToolbarSelect.vue'
import VideoGenerationCard from './VideoGenerationCard.vue'
import VideoReverseStudio from './VideoReverseStudio.vue'
import VideoParameterControls from './VideoParameterControls.vue'
import KlingMotionFields from './KlingMotionFields.vue'
import VideoReferenceControls from './VideoReferenceControls.vue'
import StudioVideoSequencePlayer from './StudioVideoSequencePlayer.vue'
import CanvasImagePicker from './CanvasImagePicker.vue'
import WorkbenchLayout from './WorkbenchLayout.vue'
import WorkbenchPopover from './WorkbenchPopover.vue'
import type { ToolbarOption, ToolbarValue } from './chatdraw/format'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { shouldSendOnKeydown, studioPreferences } from '@/composables/useStudioPreferences'
import { registerStudioTopbar } from '@/composables/useStudioTopbar'
import { sessionOwnerKey } from '@/composables/studioSession'
import { activeTab, clearRequestedStudioModel, quickSavePrompt, requestedStudioModel } from '@/composables/useInfiniteCanvas'
import { addDraftRefs, draftText as imageDraft } from '@/composables/useChatDrawEngine'
import { VIDEO_CAMERA_MOTIONS, applyCameraMotionToPrompt } from '@/composables/videoFrameCapture'
import {
  clearVideoStoryboardQueue,
  removeVideoQueueItem,
  toggleVideoQueueItem,
  updateVideoQueueItem,
  videoStoryboardQueue
} from '@/composables/studioVideoQueue'
import {
  isKling45,
  KLING_VIDEO_RESOLUTIONS,
  videoDurationAllowed,
  nearestVideoDuration,
  videoAudioAllowed
} from '@/composables/videoModelCapabilities'
import {
  SECONDS,
  motionEnabled, motionActive, motionAvailable, motionReady, motionDraft, newMotion,
  klingSettings,
  defaultKlingSettings,
  validVideoDuration,
  validVideoQuantity,
  models,
  modelsReady,
  model,
  modelGroupId,
  initError,
  retryInit,
  resolution,
  videoSize,
  seconds,
  prompt,
  quantity,
  mode,
  refImages,
  addRefImages,
  removeRefImage,
  submitBatch,
  tasks,
  activeVideoTaskCount,
  MAX_CONCURRENT_VIDEO_TASKS,
  preparingFirstFrame,
  hasKlingReferenceControls,
  activeKlingReferences,
  usesDreaminaVideo,
  usesFlowVideo,
  selectedReferenceError,
  klingReferences,
  removeKlingReference,
  clearKlingReferences,
  selectedVideoCapabilities,
  formatVideoUsdAmount,
  isVideoTaskStarred,
  loadHistory,
  toggleVideoTaskStar,
  deleteHistory,
  archiveVideoTask,
  type VideoTask,
  type VideoModelOption
} from '@/composables/useVideoStudioEngine'
import {
  activeConversationId,
  activeConversation,
  conversations,
  conversationsReady,
  conversationStorageError,
  conversationInitError,
  initVideoConversations,
  persistConversations,
  newVideoConversation,
  selectVideoConversation,
  reuseVideoTask,
  importVideoHistory
} from '@/composables/useVideoStudioConversations'
import {
  aiEnhancePrompt,
  aiKeys,
  aiKeyId,
  aiModels,
  aiModel,
  aiOptionsLoading,
  createStudioDefaultKey,
  creatingStudioKey,
  initAIOptions,
  onAIKeyChange,
  rememberAIModel
} from '@/composables/useAIPrompt'
import type { StudioImageAsset } from '@/composables/useStudioImageAssets'
import './studio-shell.css'

const { t } = useI18n()
const appStore = useAppStore()
const reverseOpen = ref(false)
const reverseSession = ref(0)
// A prompt or reference sent from another workspace must land in the composer.
watch(activeTab, tab => {
  if (tab !== 'video') reverseOpen.value = false
})
const search = ref('')
const resultFilter = ref<'all' | 'active' | 'done'>('all')
const resultFilters = ['all', 'active', 'done'] as const
const resultList = ref<HTMLElement>()
const visibleTasks = computed(() =>
  tasks.value
    .filter((task) => !task.archived)
    .filter((task) => {
      if (resultFilter.value === 'active' && !['pending', 'processing', 'awaiting_approval'].includes(task.status)) return false
      if (resultFilter.value === 'done' && task.status !== 'done') return false
      return `${task.prompt} ${task.model}`.toLowerCase().includes(search.value.toLowerCase())
    })
    .sort((a, b) => b.submittedAt - a.submittedAt || b.taskId - a.taskId)
)
// 主画布只展示当前会话的任务（点击「+ 新建创作」即可进入干净的新画布），左侧栏继续保留全部历史便于一键回跳。
const canvasTasks = computed(() => {
  const activeId = activeConversationId.value
  const firstId = conversations.value[0]?.id
  return visibleTasks.value.filter((task) =>
    task.conversationId ? task.conversationId === activeId : !activeId || activeId === firstId
  )
})
const activeCount = computed(
  () => tasks.value.filter((task) => !task.archived && ['pending', 'processing', 'awaiting_approval'].includes(task.status)).length
)
const totalCount = computed(() => tasks.value.filter((task) => !task.archived).length)
const completedTasks = computed(() =>
  tasks.value.filter((task) => !task.archived && task.status === 'done' && Boolean(task.videoUrl))
)
const sequenceOpen = ref(false)
const cameraMotionId = ref('')
const cameraMotionOptions = computed<ToolbarOption[]>(() =>
  VIDEO_CAMERA_MOTIONS.map((item) => ({
    value: item.id,
    label: t(item.labelKey)
  }))
)
function setCameraMotion(value: ToolbarValue) {
  cameraMotionId.value = value === null ? '' : String(value)
}
const showPicker = ref(false)
const aiLoading = ref(false)
const polishEnabled = ref(false)
const promptInput = ref<HTMLTextAreaElement>()
const slashMenu = ref<InstanceType<typeof StudioSlashMenu> | null>(null)
const now = ref(Date.now())
const contextTaskId = ref<number | null>(null)
const isKling = computed(() => /^kling/i.test(model.value))
const capabilities = computed(selectedVideoCapabilities)
// Image-to-video may animate the first frame without a prompt on some models.
const promptOptional = computed(() => mode.value === 'i2v' && capabilities.value.prompt_optional === true)
const hasAdvancedSettings = computed(
  () =>
    (!isKling45(model.value) && capabilities.value.modes.length) ||
    capabilities.value.sound ||
    capabilities.value.negative_prompt ||
    capabilities.value.cfg_scale
)
const klingResolutionOptions = KLING_VIDEO_RESOLUTIONS
const supportedResolutions = computed(() => capabilities.value.resolutions)
const resolutionOptions = supportedResolutions
const durationValid = computed(() => videoDurationAllowed(seconds.value, capabilities.value))
const cfgValid = computed(
  () =>
    !capabilities.value.cfg_scale ||
    klingSettings.value.cfgScale === null ||
    (Number.isFinite(klingSettings.value.cfgScale) &&
      klingSettings.value.cfgScale >= 0 &&
      klingSettings.value.cfgScale <= 1)
)
function setCfgScale(event: Event) {
  const input = event.target as HTMLInputElement
  klingSettings.value.cfgScale = input.value === '' && !input.validity.badInput ? null : input.valueAsNumber
}
const durationRange = computed(() => {
  const values = capabilities.value.durations
  const min = values[0] || 1,
    max = values[values.length - 1] || min
  const step =
    values.length > 1 && values.every((value, i) => i === 0 || value - values[i - 1] === values[1] - min)
      ? values[1] - min
      : 1
  return {
    min,
    max,
    step,
    ticks: values.filter((value, i) => i === 0 || i === values.length - 1 || value % 5 === 0)
  }
})
const selectedResolution = computed<string>({
  get: () => (isKling.value ? klingSettings.value.resolution : resolution.value),
  set: (value) => {
    if (!capabilities.value.resolutions.includes(value)) return
    if (isKling.value) {
      if (klingResolutionOptions.includes(value as (typeof klingResolutionOptions)[number]))
        klingSettings.value.resolution = value as (typeof klingResolutionOptions)[number]
    } else resolution.value = value as typeof resolution.value
  }
})
const parameterLabels = computed(() => ({
  resolution: t('videoStudio.resolution'),
  duration: t('videoStudio.duration'),
  ratio: t('canvas.aspectRatio'),
  output: t('videoStudio.output'),
  seconds: t('videoStudio.secondsUnit'),
  defaultResolution: t('videoStudio.upstreamDefault'),
  unsupportedResolution: t('videoStudio.unsupportedResolution'),
  resolutionHint: supportedResolutions.value.some((value) => value !== '')
    ? t('videoStudio.resolutionSupportHint', {
        resolutions: supportedResolutions.value
          .filter(Boolean)
          .map((value) => (value === '4k' ? '4K' : value))
          .join(' / ')
      })
    : t('videoStudio.resolutionDefaultHint'),
  durationHint: durationRange.value.step === 1
    ? t('videoStudio.durationRangeHint', durationRange.value)
    : t('videoStudio.discreteDurationHint', { values: capabilities.value.durations.join(' / ') })
}))
const aspectOptions = computed(() =>
  (capabilities.value.ratios.length ? capabilities.value.ratios : ['auto']).map((ratio) => {
    const [width, height] = ratio.split(':').map(Number)
    return {
      value: ratio === 'auto' ? 'auto' : `${width * 120}x${height * 120}`,
      label: ratio === 'auto' ? t('videoStudio.autoAspect') : ratio,
      width: width || 1,
      height: height || 1
    }
  })
)
const modelKey = (option: VideoModelOption) => `${option.group_id}:${option.id}`
const modelOptions = computed(() =>
  models.value.map((option) => ({
    value: modelKey(option),
    label: option.id
  }))
)
const selectedModel = computed({
  get: () => {
    const selected =
      models.value.find((o) => o.id === model.value && o.group_id === modelGroupId.value) ||
      (modelGroupId.value == null ? models.value.find((o) => o.id === model.value) : undefined)
    return selected ? modelKey(selected) : ''
  },
  set: (value) => {
    const selected = models.value.find((o) => modelKey(o) === value)
    if (selected) {
      model.value = selected.id
      modelGroupId.value = selected.group_id
    }
  }
})
const canSend = computed(
  () =>
    conversationsReady.value &&
    modelsReady.value &&
    (!usesFlowVideo.value || estimatedUnitPrice.value != null) &&
    durationValid.value &&
    capabilities.value.resolutions.includes(selectedResolution.value) &&
    validVideoQuantity(quantity.value) &&
    (!usesDreaminaVideo.value || quantity.value === 1) &&
    cfgValid.value &&
    (motionActive.value ? motionReady() : mode.value !== 'i2v' || (hasKlingReferenceControls() ? !selectedReferenceError() : refImages.value.length > 0)) &&
    activeVideoTaskCount.value + quantity.value <= MAX_CONCURRENT_VIDEO_TASKS &&
    !preparingFirstFrame.value &&
    !aiLoading.value &&
    !initError.value &&
    !!selectedModel.value &&
    (!!prompt.value.trim() || promptOptional.value) &&
    Array.from(prompt.value.trim()).length <= capabilities.value.prompt_max
)
const canPolish = computed(
  () =>
    conversationsReady.value &&
    !preparingFirstFrame.value &&
    !aiLoading.value &&
    !!prompt.value.trim()
)
const includedQueueItems = computed(() => videoStoryboardQueue.value.filter((item) => item.included && item.prompt.trim()))
const canSubmitQueue = computed(
  () =>
    conversationsReady.value &&
    modelsReady.value &&
    (!usesFlowVideo.value || estimatedUnitPrice.value != null) &&
    durationValid.value &&
    capabilities.value.resolutions.includes(selectedResolution.value) &&
    validVideoQuantity(quantity.value) &&
    (!usesDreaminaVideo.value || quantity.value === 1) &&
    cfgValid.value &&
    (motionActive.value ? motionReady() : mode.value !== 'i2v' || (hasKlingReferenceControls() ? !selectedReferenceError() : refImages.value.length > 0)) &&
    activeVideoTaskCount.value < MAX_CONCURRENT_VIDEO_TASKS &&
    !preparingFirstFrame.value &&
    !aiLoading.value &&
    !initError.value &&
    !!selectedModel.value
)
const sendDisabledReason = computed(() => {
  if (canSend.value) return ''
  if (preparingFirstFrame.value || aiLoading.value) return t('canvas.sendBlockedBusy')
  if (activeVideoTaskCount.value + quantity.value > MAX_CONCURRENT_VIDEO_TASKS) {
    return t('videoStudio.concurrencyLimit', { max: MAX_CONCURRENT_VIDEO_TASKS })
  }
  if (!modelsReady.value || !selectedModel.value || initError.value) return t('canvas.sendBlockedNoModel')
  if (usesFlowVideo.value && estimatedUnitPrice.value == null) return t('videoStudio.flowUnavailable')
  if (motionActive.value && !motionReady()) return t('videoStudio.motionRequired')
  if (!motionActive.value && mode.value === 'i2v' && (hasKlingReferenceControls() ? Boolean(selectedReferenceError()) : refImages.value.length === 0)) {
    return referenceHint.value || t('canvas.sendBlockedNoFirstFrame')
  }
  if (!prompt.value.trim() && !promptOptional.value) return t('canvas.sendBlockedNoPrompt')
  if (prompt.value.trim().length > capabilities.value.prompt_max) return t('canvas.sendBlockedTooLong')
  return ''
})
const audioAllowed = computed(() => videoAudioAllowed(capabilities.value, selectedResolution.value)
  && !(mode.value === 'i2v' && hasKlingReferenceControls() && (activeKlingReferences().keepOriginalSound || capabilities.value.references?.disable_generated_audio_with_video && activeKlingReferences().media.some(item=>item.name.startsWith('video_')))))
const estimatedUnitPrice = computed(() => {
  const option = models.value.find((o) => o.id === model.value && o.group_id === modelGroupId.value)
  const isPro = option?.platform === 'kling' && capabilities.value.modes.includes(klingSettings.value.mode) && klingSettings.value.mode === 'pro'
  const prices = isPro ? option?.pro_unit_prices : option?.unit_prices
  const price = prices?.[selectedResolution.value || capabilities.value.default_resolution]
  return typeof price === 'number' && Number.isFinite(price) && price >= 0 ? price : null
})
const hasBillableVideoReference = computed(() => !usesDreaminaVideo.value && mode.value === 'i2v' && hasKlingReferenceControls() && klingReferences.value.mode === 'reference' && klingReferences.value.media.some(item => item.name.startsWith('video_')))
const estimatedCost = computed(() => {
  if (motionActive.value) return t('videoStudio.motionBySource')
  if (!durationValid.value || !validVideoQuantity(quantity.value)) return ''
  const price = estimatedUnitPrice.value
  if (price == null) return t('videoStudio.costUnavailable')
  return t(hasBillableVideoReference.value ? 'videoStudio.estimatedMinimumCost' : 'videoStudio.estimatedCost', {
    cost: (price * seconds.value * quantity.value).toFixed(4)
  })
})
const estimateBreakdown = computed(() => {
  if (motionActive.value) return ''
  if (estimatedUnitPrice.value == null || !durationValid.value || !validVideoQuantity(quantity.value)) return ''
  if (hasBillableVideoReference.value) return t('videoStudio.referenceCostPending')
  return t('videoStudio.costBreakdown', {
    price: estimatedUnitPrice.value.toFixed(4), seconds: seconds.value, count: quantity.value
  })
})

const keyOptions = computed<ToolbarOption[]>(() => aiKeys.value.map((key) => ({ value: key.id, label: key.name })))
const aiModelOptions = computed<ToolbarOption[]>(() => aiModels.value.map((value) => ({ value, label: value })))
function setAIKey(value: ToolbarValue) {
  aiKeyId.value = value === null ? null : Number(value)
  void onAIKeyChange()
}
function setAIModel(value: ToolbarValue) {
  aiModel.value = String(value)
  rememberAIModel()
}
function togglePolish() {
  polishEnabled.value = !polishEnabled.value
  if (polishEnabled.value) void initAIOptions()
}
// Keep generation preferences isolated by account.
let settingsOwner = ''
let settingsLoaded = false
watch(
  modelsReady,
  (ready) => {
    if (!ready || settingsLoaded) return
    settingsOwner = sessionOwnerKey()
    // Start with a duration accepted by every Kling model, then restore preferences.
    seconds.value = isKling.value ? 5 : SECONDS[0]
    try {
      const saved = JSON.parse(localStorage.getItem(`video_studio_settings:${settingsOwner}`) || 'null')
      if (saved) {
        const option = models.value.find((option) => option.id === saved.model && option.group_id === saved.groupId)
        if (option) selectedModel.value = modelKey(option)
        if (validVideoDuration(saved.seconds)) seconds.value = saved.seconds
        if (validVideoQuantity(saved.quantity) && !usesDreaminaVideo.value) quantity.value = saved.quantity
        if (aspectOptions.value.some((option) => option.value === saved.size)) videoSize.value = saved.size
        if (capabilities.value.resolutions.includes(saved.resolution)) resolution.value = saved.resolution
        const settings = defaultKlingSettings()
        if (saved.kling?.mode === 'pro') settings.mode = 'pro'
        if (klingResolutionOptions.includes(saved.kling?.resolution)) settings.resolution = saved.kling.resolution
        if (['on', 'off'].includes(saved.kling?.sound)) settings.sound = saved.kling.sound
        if (saved.kling?.hdr === true && capabilities.value.hdr) settings.hdr = true
        if (typeof saved.kling?.negativePrompt === 'string')
          settings.negativePrompt = saved.kling.negativePrompt.slice(0, 2500)
        if (typeof saved.kling?.cfgScale === 'number' && saved.kling.cfgScale >= 0 && saved.kling.cfgScale <= 1)
          settings.cfgScale = saved.kling.cfgScale
        klingSettings.value = settings
        polishEnabled.value = saved.polish === true
      }
    } catch {
      /* Ignore unavailable storage or corrupt preferences. */
    }
    seconds.value = nearestVideoDuration(seconds.value, capabilities.value)
    settingsLoaded = true
  },
  { immediate: true }
)
watch(
  [modelsReady, models, requestedStudioModel, activeTab],
  ([ready]) => {
    const req = requestedStudioModel.value
    if (!ready || !req || activeTab.value !== 'video') return
    const target = req.model.toLowerCase()
    const matched =
      req.groupId != null
        ? models.value.find((o) => o.id.toLowerCase() === target && o.group_id === req.groupId)
        : models.value.find((o) => o.id.toLowerCase() === target)
    if (matched) {
      reverseOpen.value = false
      selectedModel.value = modelKey(matched)
      clearRequestedStudioModel()
    } else if (req.groupId != null) {
      appStore.showError(t('studioChat.requestedGroupNoKey'))
      clearRequestedStudioModel()
    }
  },
  { immediate: true }
)
watch(
  [capabilities, selectedResolution],
  () => {
    const caps = capabilities.value
    if (usesDreaminaVideo.value || motionActive.value) quantity.value = 1
    if (!caps.hdr || !['1080p','4k'].includes(selectedResolution.value)) klingSettings.value.hdr = false
    if (!caps.resolutions.includes(selectedResolution.value))
      selectedResolution.value = caps.default_resolution || caps.resolutions[0] || ''
    if (!audioAllowed.value && klingSettings.value.sound === 'on') klingSettings.value.sound = 'off'
    if (!caps.modes.includes(klingSettings.value.mode)) klingSettings.value.mode = 'std'
    if (!caps.sound) klingSettings.value.sound = ''
    if (!caps.negative_prompt) klingSettings.value.negativePrompt = ''
    if (!caps.cfg_scale) klingSettings.value.cfgScale = null
  },
  { immediate: true }
)
watch(
  capabilities,
  (caps) => {
    seconds.value = nearestVideoDuration(seconds.value, caps)
  },
  { immediate: true }
)
watch(
  [model, modelGroupId, videoSize, seconds, quantity, resolution, polishEnabled, klingSettings],
  () => {
    if (!settingsLoaded || settingsOwner !== sessionOwnerKey()) return
    try {
      localStorage.setItem(
        `video_studio_settings:${settingsOwner}`,
        JSON.stringify({
          model: model.value,
          groupId: modelGroupId.value,
          size: videoSize.value,
          seconds: seconds.value,
          quantity: quantity.value,
          resolution: resolution.value,
          polish: polishEnabled.value,
          kling: klingSettings.value
        })
      )
    } catch {
      /* Preference storage must not block creation. */
    }
  },
  { deep: true }
)

watch(
  aspectOptions,
  () => {
    const [w, h] = videoSize.value.split('x').map(Number)
    const equivalent = aspectOptions.value.find(
      (option) =>
        option.value === videoSize.value ||
        (Number.isFinite(w / h) && Math.abs(option.width / option.height - w / h) < 0.001)
    )
    if (aspectOptions.value.length) videoSize.value = (equivalent || aspectOptions.value[0]).value
  },
  { immediate: true }
)

watch(
  activeConversationId,
  () => {
    invalidatePolish()
    contextTaskId.value = null
  },
  { flush: 'sync' }
)
function startNew() {
  reverseOpen.value = false
  newVideoConversation()
  while (refImages.value.length) removeRefImage(0)
  clearKlingReferences()
  contextTaskId.value = null
  viewMode.value = 'gallery'
  if (compactViewport.matches) railCollapsed.value = true
  void nextTick(() => promptInput.value?.focus())
}
watch([model, modelGroupId], () => {
  motionEnabled.value = false
  motionDraft.value = newMotion()
}, { flush: 'sync' })
function enableMotion() {
  reverseOpen.value = false
  mode.value = 'i2v'
  quantity.value = 1
  motionEnabled.value = true
}
function setCreationMode(value: 't2v' | 'i2v') {
  motionEnabled.value = false
  reverseOpen.value = false
  // 保留已上传的首帧参考图，避免手滑切到文生视频再切回时丢失参考图（文生视频提交时会自动忽略参考图）。
  mode.value = value
}
function applyReverseVideo(option: VideoModelOption) {
  selectedModel.value = modelKey(option)
  setCreationMode('t2v')
  contextTaskId.value = null
  cameraMotionId.value = ''
  void nextTick(() => promptInput.value?.focus())
}
function clearFirstFrame() {
  removeRefImage(0)
  mode.value = 'i2v'
}
function send() {
  if (!canSend.value) return
  const preset = VIDEO_CAMERA_MOTIONS.find((item) => item.id === cameraMotionId.value && item.promptKey)
  const motionText = preset ? t(preset.promptKey) : ''
  const originalPrompt = prompt.value
  let created: VideoTask[] = []
  try {
    if (motionText) {
      prompt.value = applyCameraMotionToPrompt(originalPrompt, motionText, capabilities.value.prompt_max)
    }
    created = submitBatch(activeConversationId.value)
  } finally {
    if (motionText) {
      prompt.value = originalPrompt
    }
  }
  if (created.length) {
    if (activeConversation.value && !activeConversation.value.title) activeConversation.value.title = created[0].prompt.slice(0, 48)
    contextTaskId.value = null
    resultFilter.value = 'all'
    search.value = ''
    previewTaskId.value = created[0].taskId
    void nextTick(() => resultList.value?.scrollTo({ top: 0, behavior: 'smooth' }))
  }
}

// ---- Workbench layout state (UI only; never triggers generation) ----
const { locale } = useI18n()
const localMessages = {
  zh: {
    workbench: '视频工作台',
    recent: '创作记录',
    gallery: '画廊',
    preview: '预览',
    viewMode: '结果视图',
    previewTask: '预览此作品',
    fullscreen: '全屏',
    exitFullscreen: '退出全屏',
    collapseRail: '收起侧栏',
    expandRail: '展开侧栏',
    upload: '上传参考图',
    references: '参考素材',
    mode: '创作模式',
    advanced: '高级设置',
    output: '输出设置',
    noReference: '图生视频需要上传参考图',
    nothingToPreview: '选择左侧作品进行预览',
    selectModel: '选择模型',
    defaultRes: '默认',
    emptyHint: '在下方描述画面、选择模型与参数，开始创作你的第一支视频。'
  },
  en: {
    workbench: 'Video workbench',
    recent: 'History',
    gallery: 'Gallery',
    preview: 'Preview',
    viewMode: 'Result view',
    previewTask: 'Preview this creation',
    fullscreen: 'Fullscreen',
    exitFullscreen: 'Exit fullscreen',
    collapseRail: 'Collapse sidebar',
    expandRail: 'Expand sidebar',
    upload: 'Upload reference image',
    references: 'References',
    mode: 'Creation mode',
    advanced: 'Advanced settings',
    output: 'Output settings',
    noReference: 'Image-to-video needs a reference image',
    nothingToPreview: 'Pick a creation from the sidebar to preview',
    selectModel: 'Select model',
    defaultRes: 'Default',
    emptyHint: 'Describe your scene below, choose a model and settings, and create your first video.'
  }
} as const
const L = computed(() => (String(locale.value).toLowerCase().startsWith('zh') ? localMessages.zh : localMessages.en))
const viewMode = ref<'gallery' | 'preview'>('gallery')
const previewTaskId = ref<number | null>(null)
const compactViewport = window.matchMedia('(max-width: 860px)')
const railCollapsed = ref(compactViewport.matches || !studioPreferences.autoOpenHistory)
function onCompactViewport(event: MediaQueryListEvent) { if (event.matches) railCollapsed.value = true }
const fullscreen = ref(false)
const cloud = useCloud()
const isHeroEmpty = computed(
  () =>
    !reverseOpen.value &&
    conversationsReady.value &&
    !conversationInitError.value &&
    !canvasTasks.value.length &&
    !search.value.trim() &&
    resultFilter.value === 'all'
)
const fileInput = ref<HTMLInputElement>()
const modelPopover = ref<{ open: () => void; close: () => void }>()
const compact = useMediaQuery('(max-width: 639px)')
const refPopover = ref<{ open: () => void; close: () => void }>()
const previewTask = computed(
  () => canvasTasks.value.find((task) => task.taskId === previewTaskId.value) || canvasTasks.value[0]
)
function selectPreview(task: VideoTask) {
  if (task.conversationId && task.conversationId !== activeConversationId.value) {
    selectVideoConversation(task.conversationId)
  }
  previewTaskId.value = task.taskId
  viewMode.value = 'preview'
}
function openRailPreview(task: VideoTask) {
  reverseOpen.value = false
  selectPreview(task)
  if (compactViewport.matches) {
    railCollapsed.value = true
    void nextTick(() => document.querySelector<HTMLElement>('[data-testid="studio-topbar-history"]')?.focus())
  }
}
function onRailKeydown(event: KeyboardEvent) {
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  const list = visibleTasks.value
  if (!list.length) return
  event.preventDefault()
  const index = list.findIndex((task) => task.taskId === previewTask.value?.taskId)
  const next =
    event.key === 'Home' ? 0 : event.key === 'End' ? list.length - 1
      : Math.min(list.length - 1, Math.max(0, index + (event.key === 'ArrowDown' ? 1 : -1)))
  selectPreview(list[next])
  const target = event.currentTarget as HTMLElement | null
  void nextTick(() =>
    target
      ?.querySelector<HTMLElement>(`[data-rail-task="${list[next].taskId}"]`)
      ?.focus()
  )
}
const selectedModelOption = computed(() => models.value.find((o) => modelKey(o) === selectedModel.value))
function chooseModel(value: string, close: (returnFocus?: boolean) => void) {
  selectedModel.value = value
  close(true)
}
const outputSummary = computed(() => {
  const res = selectedResolution.value
  const ratio = aspectOptions.value.find((option) => option.value === videoSize.value)?.label || ''
  return [ratio, `${seconds.value}${t('videoStudio.secondsUnit')}`, res === '4k' ? '4K' : res, t('videoStudio.clipCount', { n: quantity.value })]
    .filter(Boolean)
    .join(' · ')
})
const inlineEstimatedCost = computed(() => {
  if (motionActive.value) return ''
  if (usesDreaminaVideo.value || !durationValid.value || !validVideoQuantity(quantity.value)) return ''
  const price = estimatedUnitPrice.value
  if (price == null) return ''
  const formatted = formatVideoUsdAmount(price * seconds.value * quantity.value)
  if (!formatted) return ''
  return t(hasBillableVideoReference.value ? 'videoStudio.estimatedMinInline' : 'videoStudio.estimatedCostInline', {
    cost: formatted
  })
})
const klingRefThumbs = computed(() => {
  if (mode.value !== 'i2v' || !hasKlingReferenceControls()) return []
  const draft = klingReferences.value
  return draft.mode === 'frames' ? draft.frames : draft.images
})
const referenceHint = computed(() => {
  if (mode.value !== 'i2v') return ''
  if (hasKlingReferenceControls()) {
    const error = selectedReferenceError()
    return error ? t(`videoStudio.${error}`) : ''
  }
  return refImages.value.length ? '' : L.value.noReference
})
async function onPlus() {
  if (mode.value !== 'i2v') setCreationMode('i2v')
  await nextTick()
  if (hasKlingReferenceControls()) refPopover.value?.open()
  else fileInput.value?.click()
}
function autoGrowPrompt() {
  const el = promptInput.value
  if (!el) return
  el.style.height = 'auto'
  const max = parseFloat(getComputedStyle(el).maxHeight) || 144
  el.style.height = `${Math.min(el.scrollHeight, max)}px`
  el.style.overflowY = el.scrollHeight > max + 1 ? 'auto' : 'hidden'
}
watch([prompt, reverseOpen], () => { void nextTick(autoGrowPrompt) }, { flush: 'post' })

function onSlashPrompt(text: string) {
  prompt.value = text.slice(0, capabilities.value.prompt_max)
  void nextTick(() => promptInput.value?.focus())
}
function onSlashAction(name: SlashActionName) {
  if (name === 'clear') {
    prompt.value = ''
    void nextTick(() => promptInput.value?.focus())
  } else if (name === 'library') {
    prompt.value = ''
    activeTab.value = 'prompts'
  } else if (name === 'polish') {
    prompt.value = ''
    void onAIPrompt()
  }
}
function onComposerKeydown(event: KeyboardEvent) {
  if (slashMenu.value?.handleKeydown(event)) return
  if (shouldSendOnKeydown(event)) {
    event.preventDefault()
    send()
  }
}
async function continueCreation(task: VideoTask) {
  await reuseVideoTask(task)
  seconds.value = nearestVideoDuration(seconds.value, capabilities.value)
  contextTaskId.value = task.taskId
  void nextTick(() => promptInput.value?.focus())
}
async function onSwitchModelRetry(task: VideoTask) {
  await continueCreation(task)
  appStore.showInfo(t('videoStudio.switchModelRetryNotice'))
  await nextTick()
  modelPopover.value?.open()
}
async function onExtendLastFrame(payload: { blob: Blob; task: VideoTask }) {
  const file = new File([payload.blob], `tail-frame-${payload.task.taskId}.png`, {
    type: payload.blob.type || 'image/png'
  })
  const ok = await addRefImages([file], true)
  if (!ok) return
  appStore.showSuccess(t('videoStudio.frameExtendedNotice'))
  void nextTick(() => promptInput.value?.focus())
}
async function onFrameToImage(payload: { blob: Blob; task: VideoTask }) {
  const added = await addDraftRefs([payload.blob])
  if (!added) {
    appStore.showError(t('videoStudio.frameCaptureFailed'))
    return
  }
  const cleaned = payload.task.prompt?.trim()
  if (cleaned && !imageDraft.value.trim()) {
    imageDraft.value = cleaned.slice(0, 4000)
  }
  activeTab.value = 'chat'
  appStore.showSuccess(t('videoStudio.frameToImageNotice'))
}
function onFrameCaptureError() {
  appStore.showError(t('videoStudio.frameCaptureFailed'))
}
async function onToggleTaskStar(task: VideoTask) {
  await toggleVideoTaskStar(task)
}
async function onSaveVideoPrompt(text: string) {
  await quickSavePrompt(text, t('canvas.kindVideo'))
}
async function onDeleteVideoTask(task: VideoTask) {
  if (!(await confirmStudio({ message: t('videoStudio.deleteConfirm'), danger: true }))) return
  if (task.historyId != null) {
    await deleteHistory(task.historyId)
  } else {
    archiveVideoTask(task)
  }
  appStore.showSuccess(t('videoStudio.deleted'))
}
function loadQueueShot(id: string) {
  const item = videoStoryboardQueue.value.find((entry) => entry.id === id)
  if (!item) return
  prompt.value = item.prompt.slice(0, capabilities.value.prompt_max)
  removeVideoQueueItem(id)
  void nextTick(() => promptInput.value?.focus())
}
function submitStoryboardQueue() {
  const batch = includedQueueItems.value
  if (!batch.length || !canSubmitQueue.value) {
    appStore.showError(t('videoStudio.queueBlocked'))
    return
  }
  if (activeVideoTaskCount.value + batch.length > MAX_CONCURRENT_VIDEO_TASKS) {
    appStore.showError(t('videoStudio.concurrencyLimit', { max: MAX_CONCURRENT_VIDEO_TASKS }))
    return
  }
  const preset = VIDEO_CAMERA_MOTIONS.find((item) => item.id === cameraMotionId.value && item.promptKey)
  const motionText = preset ? t(preset.promptKey) : ''
  const originalPrompt = prompt.value
  let submitted = 0
  const submittedIds = new Set<string>()
  try {
    for (const item of batch) {
      const text = motionText
        ? applyCameraMotionToPrompt(item.prompt, motionText, capabilities.value.prompt_max)
        : item.prompt.slice(0, capabilities.value.prompt_max)
      prompt.value = text
      // 分镜队列严格按「每分镜 1 条任务」提交，避免被下方数量设置翻倍计费
      const created = submitBatch(activeConversationId.value, 1)
      if (!created.length) {
        break
      }
      submitted += created.length
      submittedIds.add(item.id)
      previewTaskId.value = created[0].taskId
    }
  } finally {
    prompt.value = originalPrompt
  }
  if (submitted > 0) {
    for (const id of submittedIds) removeVideoQueueItem(id)
    resultFilter.value = 'all'
    search.value = ''
    appStore.showSuccess(t('videoStudio.queueSubmitted', { n: submitted }))
    void nextTick(() => resultList.value?.scrollTo({ top: 0, behavior: 'smooth' }))
  }
}
async function applyShowcasePrompt(text: string) {
  if (prompt.value.trim() && prompt.value !== text && !(await confirmStudio({ message: t('canvas.replaceDraftConfirm', { destination: t('canvas.tabVideo') }) }))) return
  prompt.value = text
  void nextTick(() => promptInput.value?.focus())
}
async function insertPromptFromPicker(text: string) {
  if (prompt.value.trim() && prompt.value !== text && !(await confirmStudio({ message: t('canvas.replaceDraftConfirm', { destination: t('canvas.tabVideo') }) }))) return
  prompt.value = text.slice(0, capabilities.value.prompt_max)
  appStore.showSuccess(t('canvas.promptInserted'))
  void nextTick(() => promptInput.value?.focus())
}
function addFirstFrame(files: File[]) {
  if (!files.some((file) => file.type.startsWith('image/'))) return
  void addRefImages(files, true)
}
function onRefFilesChange(event: Event) {
  const input = event.target as HTMLInputElement
  if (input.files?.length) addFirstFrame(Array.from(input.files))
  input.value = ''
}
function onPaste(event: ClipboardEvent) {
  const files = Array.from(event.clipboardData?.files || []).filter((file) => file.type.startsWith('image/'))
  if (files.length) {
    event.preventDefault()
    addFirstFrame(files)
  }
}
async function onRefDrop(event: DragEvent) {
  if (event.dataTransfer?.files.length) {
    addFirstFrame(Array.from(event.dataTransfer.files))
    return
  }
  const uri = event.dataTransfer?.getData('text/uri-list') || event.dataTransfer?.getData('text/plain') || ''
  const url = uri
    .split('\n')
    .map((s) => s.trim())
    .find((value) => value.startsWith('blob:') || value.startsWith(`${window.location.origin}/`))
  if (!url) return
  try {
    const response = await fetch(url)
    const blob = await response.blob()
    if (blob.type.startsWith('image/')) addFirstFrame([new File([blob], 'first-frame.png', { type: blob.type })])
  } catch {
    appStore.showError(t('canvas.clipboardEmpty'))
  }
}
function onImportFromImage(items: StudioImageAsset[]) {
  const blob = items[0]?.images[0]?.blob
  if (blob) addFirstFrame([new File([blob], 'first-frame.png', { type: blob.type || 'image/png' })])
  showPicker.value = false
}
async function reloadImportedHistory() {
  await loadHistory()
  importVideoHistory()
  appStore.showSuccess(t('videoStudio.historyImported'))
}
let componentEpoch = 0
async function onAIPrompt() {
  if (!canPolish.value) return
  if (!aiKeyId.value) {
    appStore.showError(t('canvas.aiNeedKey'))
    return
  }
  if (!aiModel.value) {
    appStore.showError(t('canvas.aiNoModels'))
    return
  }
  const original = prompt.value
  const conversationId = activeConversationId.value
  const version = ++componentEpoch
  aiLoading.value = true
  try {
    const enhanced = await aiEnhancePrompt('video', original, {
      keyId: aiKeyId.value ?? undefined,
      model: aiModel.value || undefined
    })
    if (version !== componentEpoch || activeConversationId.value !== conversationId) return
    if (prompt.value === original) {
      prompt.value = enhanced
    } else {
      appStore.showError(t('canvasChat.polishInputChanged'))
    }
  } catch (error) {
    if (version === componentEpoch && !(error instanceof Error && error.name === 'StudioSessionChangedError')) {
      appStore.showError(error instanceof Error ? error.message : t('canvas.aiPromptFailed'))
    }
  } finally {
    if (version === componentEpoch) aiLoading.value = false
  }
}
function invalidatePolish() {
  componentEpoch++
  aiLoading.value = false
}
function onSessionEnded() {
  reverseOpen.value = false
  reverseSession.value++
  invalidatePolish()
  settingsLoaded = false
  polishEnabled.value = false
}
let tickTimer: number | undefined
function syncTicker() {
  const active = tasks.value.some(task => !task.archived && ['pending', 'processing'].includes(task.status))
  if (active && tickTimer === undefined) tickTimer = window.setInterval(() => { now.value = Date.now() }, 1000)
  if (!active && tickTimer !== undefined) { window.clearInterval(tickTimer); tickTimer = undefined }
}
watch(() => tasks.value.map(task => `${task.status}:${task.archived}`).join(','), syncTicker)
let unregisterTopbar: (() => void) | undefined
onMounted(() => {
  unregisterTopbar = registerStudioTopbar('video', {
    historyOpen: () => !railCollapsed.value,
    historyCount: () => totalCount.value,
    toggleHistory: () => { railCollapsed.value = !railCollapsed.value },
    newCreation: startNew,
    newDisabled: () => !conversationsReady.value
  })
  window.addEventListener('studio-session-ended', onSessionEnded)
  compactViewport.addEventListener('change', onCompactViewport)
  if (!modelsReady.value) retryInit()
  void initVideoConversations()
  void initAIOptions()
  syncTicker()
})
useCloudStart('video', conversationsReady, () => {
  const refs = klingReferences.value
  if (activeCount.value || prompt.value || refImages.value.length || refs.images.length || refs.frames.length ||
    refs.media.length || videoStoryboardQueue.value.length || conversationStorageError.value || conversationInitError.value) return
  reverseOpen.value = false
  search.value = ''
  resultFilter.value = 'all'
  if (canvasTasks.value.length) newVideoConversation()
})
onUnmounted(() => {
  unregisterTopbar?.()
  unregisterTopbar = undefined
  invalidatePolish()
  window.removeEventListener('studio-session-ended', onSessionEnded)
  compactViewport.removeEventListener('change', onCompactViewport)
  window.clearInterval(tickTimer)
})
</script>

<style scoped>
/* Tokens follow the shared studio shell (studio-shell.css) and fall back to
 * their own values when this panel renders outside the shell. */
.video-studio {
  --vs-bg: var(--st-panel-soft, #f8fafc);
  --vs-panel: var(--st-panel, #fff);
  --vs-surface: var(--st-surface, #eef1f5);
  --vs-text: var(--st-text, #101828);
  --vs-secondary: var(--st-text-soft, #4a5565);
  --vs-muted: var(--st-muted, #8d97a5);
  --vs-border: var(--st-border, #e3e7ec);
  --vs-border-strong: var(--st-border-strong, #cfd6de);
  --vs-accent: var(--st-accent, #059669);
  --vs-accent-hover: var(--st-accent-hover, #047857);
  --vs-on-accent: var(--st-accent-on, #fff);
  --vs-accent-soft: var(--st-accent-soft, #ecfdf5);
  --vs-accent-border: var(--st-accent-border, #a7f3d0);
  --vs-accent-text: var(--st-accent-text, #047857);
  --vs-focus: var(--st-focus, #0d9488);
  --vs-success: var(--st-accent-text, #047857);
  --vs-danger: var(--st-danger, #d4493f);
  --vs-error-bg: var(--st-danger-soft, #fef2f2);
  /* Layout lives in WorkbenchLayout.vue; this rule only supplies palette tokens. */
}
/* Dark fallbacks only matter when this panel renders outside the shell.
 * Inside the shell, .dark .studio-shell already supplies the --st-* values. */
:global(.dark) .video-studio {
  --vs-bg: var(--st-panel-soft, #182234);
  --vs-panel: var(--st-panel, #151e2f);
  --vs-surface: var(--st-surface, #1e293b);
  --vs-text: var(--st-text, #f1f5f9);
  --vs-secondary: var(--st-text-soft, #c3cedd);
  --vs-muted: var(--st-muted, #8b97a9);
  --vs-border: var(--st-border, #2a3650);
  --vs-border-strong: var(--st-border-strong, #3d4b66);
  --vs-accent: var(--st-accent, #10b981);
  --vs-accent-hover: var(--st-accent-hover, #34d399);
  --vs-on-accent: var(--st-accent-on, #04231a);
  --vs-accent-soft: var(--st-accent-soft, rgba(16, 185, 129, 0.14));
  --vs-accent-border: var(--st-accent-border, rgba(16, 185, 129, 0.38));
  --vs-accent-text: var(--st-accent-text, #6ee7b7);
  --vs-focus: var(--st-focus, #2dd4bf);
  --vs-success: var(--st-accent-text, #6ee7b7);
  --vs-danger: var(--st-danger, #fca5a5);
  --vs-error-bg: var(--st-danger-soft, rgba(185, 28, 28, 0.18));
}
button,
input,
textarea,
select {
  font: inherit;
}
button {
  cursor: pointer;
}
button:disabled:not(.pollo-send-pill) {
  opacity: 0.4;
  cursor: not-allowed;
}
button:focus-visible,
summary:focus-visible {
  outline: 2px solid var(--vs-focus);
  outline-offset: 2px;
}
.setting-input:focus-visible,
.ai-field select:focus-visible {
  outline: none;
  border-color: var(--vs-accent-border);
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--vs-focus) 26%, transparent);
}
.prompt-box textarea:focus-visible,
.result-search input:focus-visible {
  outline: none;
  box-shadow: none;
}
input,
textarea,
select {
  min-width: 0;
  color: var(--vs-text);
}
h1 {
  font-size: 15px;
  font-weight: 650;
  letter-spacing: -0.2px;
}
.icon-button {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border: 1px solid var(--vs-border);
  border-radius: 9px;
  color: var(--vs-secondary);
  background: var(--vs-panel);
}
.sequence-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 11px;
  border: 1px solid var(--vs-accent-border);
  border-radius: 999px;
  background: var(--vs-accent-soft);
  color: var(--vs-accent-text);
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}
.sequence-btn:hover {
  border-color: var(--vs-accent);
}
.storyboard-queue {
  width: 100%;
  max-width: 896px;
  margin: 0 auto 10px;
  padding: 10px 12px;
  border: 1px solid var(--vs-accent-border);
  border-radius: 16px;
  background: var(--vs-panel);
  box-shadow: var(--st-shadow-sm, 0 4px 16px rgba(0, 0, 0, 0.1));
}
.sbq-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}
.sbq-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 650;
  color: var(--vs-accent-text);
}
.sbq-head-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.sbq-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-height: 28px;
  padding: 0 10px;
  border-radius: 999px;
  border: 1px solid var(--vs-border);
  background: var(--vs-surface);
  color: var(--vs-secondary);
  font-size: 11.5px;
  font-weight: 600;
}
.sbq-btn.primary {
  border-color: var(--vs-accent-border);
  background: var(--vs-accent-soft);
  color: var(--vs-accent-text);
}
.sbq-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 156px;
  overflow-y: auto;
}
.sbq-item {
  display: flex;
  align-items: center;
  gap: 6px;
}
.sbq-item.muted {
  opacity: 0.5;
}
.sbq-idx {
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  display: grid;
  place-items: center;
  border-radius: 6px;
  background: var(--vs-surface);
  font-size: 10.5px;
  font-weight: 650;
  color: var(--vs-muted);
}
.sbq-input {
  flex: 1;
  min-width: 0;
  height: 30px;
  padding: 0 10px;
  border: 1px solid var(--vs-border);
  border-radius: 8px;
  background: var(--vs-surface);
  color: var(--vs-text);
  font-size: 12px;
}
.sbq-mini {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 28px;
  padding: 0 8px;
  border-radius: 7px;
  border: 1px solid var(--vs-border);
  background: var(--vs-panel);
  color: var(--vs-secondary);
  font-size: 11px;
  font-weight: 550;
}
.sbq-mini.danger:hover {
  color: var(--vs-danger);
  border-color: var(--vs-danger);
}
select option {
  background: var(--vs-panel);
  color: var(--vs-text);
}
.is-reversing :deep(.wb-composer) { display: none; }
.reverse-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 16px;
}
.creation-modes {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-height: 36px;
  padding: 2px;
  border: 1px solid var(--vs-border);
  border-radius: 999px;
  background: color-mix(in srgb, var(--vs-text) 5%, transparent);
}
.creation-modes button {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  justify-content: center;
  gap: 4px;
  height: 32px;
  padding: 0 9px;
  border-radius: 999px;
  font-size: 12px;
  color: var(--vs-secondary);
  white-space: nowrap;
}
.creation-modes button > svg {
  flex-shrink: 0;
}
.creation-modes .selected {
  background: var(--st-pill-gradient, var(--vs-panel));
  color: var(--vs-text);
  font-weight: 600;
  box-shadow: inset 0 0 0 1px var(--vs-accent-border);
}
.visually-hidden {
  position: absolute;
  width: 1px;
  height: 1px;
  margin: -1px;
  padding: 0;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
  border: 0;
}
/* ---- Rail ---- */
.rail-head-actions {
  display: flex;
  align-items: center;
  gap: 4px;
}
.rail-close {
  display: none;
}
@media (min-width: 861px) {
  .video-studio:not(.rail-collapsed) .rail-open-pill {
    display: none;
  }
}
.rail-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 14px 14px 10px;
}
.rail-tools {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 0 14px 10px;
}
.rail-tools .result-filters button {
  flex: 1;
  justify-content: center;
  padding: 0 6px;
}
.rail-tools .result-search {
  width: 100%;
}
.rail-list {
  flex: 1;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  list-style: none;
  margin: 0;
  padding: 4px 8px 10px;
  scrollbar-width: thin;
  scrollbar-color: var(--vs-border-strong) transparent;
}
.rail-item {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 8px;
  border-radius: 10px;
  text-align: left;
  color: var(--vs-secondary);
}
.rail-item:hover {
  background: var(--vs-surface);
}
.rail-item.selected {
  background: var(--vs-accent-soft);
  color: var(--vs-text);
  box-shadow: inset 0 0 0 1px var(--vs-accent-border);
}
.rail-status {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: 34px;
  height: 34px;
  border-radius: 8px;
  background: var(--vs-surface);
  color: var(--vs-muted);
}
.rail-status.done {
  color: var(--vs-success);
}
.rail-status.failed {
  color: var(--vs-danger);
  background: var(--vs-error-bg);
}
.rail-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.rail-text strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  font-weight: 550;
}
.rail-text small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 10.5px;
  color: var(--vs-muted);
}
.rail-empty {
  flex: 1;
  padding: 16px;
  font-size: 12px;
  color: var(--vs-muted);
  text-align: center;
}
/* ---- Header ---- */
.header-text {
  flex: 1;
  min-width: 0;
}
.view-switch {
  flex-shrink: 0;
}
.preview-stage {
  max-width: 880px;
  margin: 0 auto;
}
/* ---- Composer ---- */
.composer {
  display: flex;
  flex-direction: column;
}
.ref-strip {
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: 8px;
  overflow-x: auto;
  max-height: 74px;
}
.ref-thumb {
  flex-shrink: 0;
  position: relative;
  width: 52px;
  height: 52px;
  margin: 0;
  border: 1px solid var(--vs-border);
  border-radius: 9px;
  overflow: hidden;
  background: var(--vs-surface);
}
.ref-thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.ref-thumb button {
  position: absolute;
  top: 2px;
  right: 2px;
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border-radius: 6px;
  background: var(--vs-panel);
  color: var(--vs-text);
  border: 1px solid var(--vs-border);
}
.ref-strip .settings-note {
  margin-top: 0;
}
.composer-main {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.prompt-box {
  flex: 1;
  min-width: 0;
}
.prompt-box textarea {
  display: block;
  width: 100%;
  min-height: 52px;
  max-height: 144px;
  resize: none;
  overflow-y: hidden;
  background: transparent;
  padding: 2px 4px;
  font-size: 14.5px;
  line-height: 1.55;
  outline: none;
  border: 0;
}
.composer-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.send-group {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-left: auto;
  min-width: 0;
}
.pop-title {
  font-size: 12.5px;
  font-weight: 600;
  margin-bottom: 10px;
}
.model-options {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.model-option {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  padding: 8px 10px;
  border-radius: 9px;
  border: 1px solid transparent;
  text-align: left;
  color: var(--vs-text);
}
.model-option:hover {
  background: var(--vs-surface);
}
.model-option.selected {
  border-color: var(--vs-accent-border);
  background: var(--vs-accent-soft);
}
.model-option strong {
  font-size: 12.5px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.model-option small {
  font-size: 11px;
  color: var(--vs-muted);
}
textarea::placeholder {
  color: var(--vs-muted);
}
.prompt-bottom {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 2px 4px 0;
  color: var(--vs-muted);
  font-size: 10.5px;
}
.ai-button {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 9px;
  border: 1px solid var(--vs-accent-border);
  border-radius: 999px;
  background: var(--vs-accent-soft);
  color: var(--vs-accent-text);
  font-size: 11.5px;
  font-weight: 550;
}
.ai-button:disabled {
  border-color: var(--vs-border);
  background: var(--vs-surface);
  color: var(--vs-muted);
}
.polish-content {
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px solid var(--vs-border);
}
.polish-content:first-child {
  margin-top: 0;
  padding-top: 0;
  border-top: 0;
}
.polish-toggle {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
}
.switch-track {
  width: 30px;
  height: 18px;
  padding: 3px;
  border-radius: 20px;
  background: var(--vs-border);
}
.switch-track i {
  display: block;
  width: 12px;
  height: 12px;
  border-radius: 50%;
  background: var(--vs-muted);
  transition: transform 0.15s;
}
.switch-track.enabled {
  background: var(--vs-accent);
}
.switch-track.enabled i {
  transform: translateX(12px);
  background: var(--vs-on-accent);
}
.ai-field {
  display: flex;
  flex-direction: column;
  gap: 7px;
  margin-top: 12px;
  font-size: 11px;
  color: var(--vs-secondary);
}
.ai-field select,
.setting-input {
  border: 1px solid var(--vs-border);
  background: var(--vs-bg);
  padding: 10px;
  border-radius: 8px;
  font-size: 12px;
}
.settings-panel {
  min-width: 0;
}
.settings-panel :deep(.vpc-heading) {
  font-size: 12px;
}
.settings-panel :deep(.vpc-hint) {
  font-size: 10px;
  line-height: 1.7;
}
.settings-panel :deep(.vpc-section) {
  padding: 12px 0;
}
.settings-panel :deep(.vpc-section:first-child) {
  padding-top: 0;
}
.output-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.output-footer .cost-estimate {
  text-align: start;
  font-size: 12px;
}
.output-footer .cost-estimate small {
  font-size: 11px;
}
.output-close {
  flex: none;
  min-height: 44px;
  padding: 0 16px;
  border: 1px solid var(--vs-accent-border);
  border-radius: 9px;
  background: var(--vs-accent-soft);
  color: var(--vs-accent-text);
  font-size: 13px;
  font-weight: 600;
}
.output-close:hover { border-color: var(--vs-focus); }
.settings-note {
  color: var(--vs-muted);
  font-size: 11px;
  line-height: 1.7;
  margin-top: 8px;
}
.setting-field {
  margin-top: 17px;
}
.setting-field h3 {
  font-size: 12px;
  color: var(--vs-secondary);
  margin-bottom: 9px;
}
.setting-choices {
  display: flex;
  gap: 4px;
  padding: 3px;
  background: var(--vs-surface);
  border-radius: 9px;
}
.setting-choices button {
  flex: 1;
  min-width: 0;
  font-size: 11px;
  padding: 8px 4px;
  border-radius: 6px;
  color: var(--vs-secondary);
}
.setting-choices .selected {
  background: var(--vs-panel);
  color: var(--vs-text);
}
.setting-field:first-child {
  margin-top: 0;
}
.setting-error {
  color: var(--vs-danger);
}
.cost-estimate strong { display: block; font-weight: 600; color: var(--vs-accent-text); }
.cost-estimate small { display: block; margin-top: 2px; font-size: 10px; font-weight: 400; color: var(--vs-muted); }
.cost-estimate {
  color: var(--vs-secondary);
  font-size: 11px;
  line-height: 1.4;
  text-align: right;
  min-width: 0;
  overflow-wrap: anywhere;
}
.generate-button {
  flex-shrink: 0;
}
.results-header {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 42px;
  padding: 6px 20px;
}
.active-tasks-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 10px;
  border: 1px solid var(--vs-accent-border);
  border-radius: 999px;
  background: var(--vs-accent-soft);
  color: var(--vs-accent-text);
  font-size: 11.5px;
  font-weight: 600;
}
.active-tasks-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--vs-accent);
}
.ref-upload-hint {
  color: var(--vs-muted);
}
.ref-upload-hint:hover {
  color: var(--vs-accent-text);
}
.results-title {
  display: flex;
  align-items: center;
  gap: 9px;
}
.results-title h2 {
  font-size: 15px;
  font-weight: 650;
  letter-spacing: -0.2px;
}
.count-badge {
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  padding: 2px 7px;
  border-radius: 6px;
  background: var(--vs-surface);
  color: var(--vs-secondary);
}
.results-header p {
  color: var(--vs-muted);
  font-size: 11.5px;
  margin-top: 3px;
}
.result-filters {
  display: flex;
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--vs-border);
  border-radius: 11px;
  background: var(--vs-surface);
}
.result-filters button {
  display: flex;
  align-items: center;
  gap: 5px;
  min-height: 28px;
  padding: 0 12px;
  font-size: 12px;
  font-weight: 550;
  color: var(--vs-secondary);
  white-space: nowrap;
  border-radius: 8px;
}
.result-filters button:hover:enabled {
  color: var(--vs-text);
}
.result-filters .selected {
  background: var(--vs-panel);
  color: var(--vs-text);
  box-shadow: 0 1px 2px rgba(16, 24, 40, 0.06);
}
.result-filters span {
  font-size: 10px;
  font-variant-numeric: tabular-nums;
  color: var(--vs-muted);
}
.result-search {
  width: 200px;
  min-width: 0;
  display: flex;
  gap: 7px;
  align-items: center;
  height: 34px;
  padding: 0 10px;
  background: var(--vs-panel);
  border: 1px solid var(--vs-border);
  border-radius: 10px;
  color: var(--vs-muted);
}
.result-search:focus-within {
  border-color: var(--vs-accent-border);
}
.result-search input {
  width: 100%;
  background: transparent;
  outline: none;
  font-size: 12px;
}
.results-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  padding: 16px 20px 16px;
  scrollbar-width: thin;
  scrollbar-color: var(--vs-border-strong) transparent;
}
.results-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 310px), 1fr));
  gap: 20px;
  align-items: start;
}
.empty-results {
  min-height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 30px 16px;
}
.empty-visual {
  width: 180px;
  height: 132px;
  position: relative;
  margin-bottom: 28px;
}
.empty-frame {
  position: absolute;
  width: 132px;
  height: 84px;
  border-radius: 14px;
  border: 1px solid var(--vs-border);
  background: var(--vs-panel);
  backdrop-filter: blur(14px);
  -webkit-backdrop-filter: blur(14px);
}
.empty-frame.back {
  transform: rotate(-10deg);
  left: 15px;
  top: 14px;
  background: var(--st-pill-gradient, var(--vs-surface));
  border-color: var(--vs-accent-border);
}
.empty-frame.front {
  display: grid;
  place-items: center;
  transform: rotate(7deg);
  left: 31px;
  top: 32px;
  color: var(--vs-accent-text);
  box-shadow: var(--st-shadow);
}
.empty-frame.front > svg {
  padding: 10px;
  box-sizing: content-box;
  border: 1px solid var(--vs-accent-border);
  background: var(--vs-accent-soft);
  border-radius: 50%;
}
.empty-spark {
  position: absolute;
  right: 6px;
  top: 9px;
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  border: 1px solid var(--vs-accent-border);
  border-radius: 11px;
  background: var(--st-cta-gradient, var(--vs-accent-soft));
  color: #fff;
  box-shadow: var(--st-cta-shadow, none);
  transform: rotate(10deg);
}
.empty-results h3 {
  font-size: 16px;
  font-weight: 650;
  letter-spacing: -0.2px;
}
.empty-results > p {
  max-width: 24rem;
  color: var(--vs-secondary);
  font-size: 12.5px;
  line-height: 1.8;
  margin-top: 8px;
}
.inspirations {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 20px;
}
.inspirations button {
  display: flex;
  align-items: center;
  gap: 7px;
  min-height: 34px;
  padding: 0 14px;
  border: 1px solid var(--vs-border);
  background: var(--vs-panel);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border-radius: 999px;
  font-size: 12px;
  font-weight: 550;
  color: var(--vs-secondary);
  transition: transform 0.16s ease, border-color 0.16s ease, background 0.16s ease, color 0.16s ease;
}
.inspirations button:hover:enabled {
  border-color: var(--vs-accent-border);
  background: var(--st-pill-gradient, var(--vs-accent-soft));
  color: var(--vs-text);
  transform: translateY(-1px);
}
.inspirations button > svg:last-child {
  width: 11px;
  transform: rotate(45deg);
  color: var(--vs-muted);
}
.results-footnote {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 11px 20px;
  color: var(--vs-muted);
  font-size: 10.5px;
  border-top: 1px solid var(--vs-border);
}
.text-action {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: var(--vs-secondary);
}
.text-action:hover:enabled {
  color: var(--vs-text);
}
.reused-note {
  display: flex;
  gap: 6px;
  justify-content: space-between;
}
.studio-notice {
  font-size: 11.5px;
  padding: 10px 12px;
  margin-bottom: 12px;
  line-height: 1.7;
  border: 1px solid var(--st-danger-border, #fecaca);
  border-radius: 11px;
  background: var(--vs-error-bg);
  color: var(--vs-danger);
  overflow-wrap: anywhere;
}
.studio-notice button {
  text-decoration: underline;
  margin-left: 8px;
}
.legacy-notice {
  margin: 0 14px 8px;
}
.legacy-notice:empty {
  display: none;
}
.studio-notice {
  margin: 12px 20px 0;
}
.results-footnote {
  flex-shrink: 0;
  padding: 9px 12px;
  line-height: 1.6;
  text-align: center;
}
.button-spinner {
  width: 14px;
  height: 14px;
  display: inline-block;
  border: 2px solid currentColor;
  border-right-color: transparent;
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
  flex-shrink: 0;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
@media (max-width: 860px) {
  /* Compact screens keep the canvas and composer visible; history opens as a drawer. */
  .rail-close { display: grid; }
  .rail-head,
  .rail-tools {
    padding: 8px 10px 6px;
  }
  .rail-tools {
    flex-direction: row;
    flex-wrap: wrap;
  }
  .rail-tools .result-search {
    flex: 1 1 140px;
    width: auto;
  }
  .rail-list { overflow-y: auto; padding: 0 10px 8px; }
  .results-footnote {
    display: none;
  }
  .results-header,
  .results-scroll {
    padding-left: 12px;
    padding-right: 12px;
  }
  .header-text p {
    display: none;
  }
  .results-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .empty-results {
    min-height: 240px;
    padding: 20px 6px;
  }
  .empty-visual {
    display: none;
  }
}
@media (max-width: 1560px) {
  .advanced-label {
    display: none;
  }
}
@media (max-width: 639px) {
  .composer-toolbar > .creation-modes + .pollo-sep + .wb-popover { flex: 1 0 74px; }
  .composer-toolbar > .video-output { max-width: 52%; }
  .composer-toolbar :deep(.wb-chip) { gap: 3px; padding-inline: 6px; }
  .reverse-header { padding: 8px; }
  .creation-modes { max-width: 100%; flex-wrap: wrap; border-radius: 14px; }
  .composer-toolbar > .creation-modes { flex: 1 0 100%; justify-content: center; }
  .composer-toolbar > .creation-modes + .pollo-sep { display: none; }
  .composer-toolbar > .creation-modes button svg { display: none; }
  .composer-toolbar {
    gap: 4px;
  }
  .creation-modes button {
    padding: 0 6px;
  }
  .prompt-box textarea {
    font-size: 16px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .button-spinner {
    animation: none;
  }
}
</style>
