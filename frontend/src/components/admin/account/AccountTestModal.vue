<template>
  <AccountDrawer
    :show="show"
    :title="t('admin.accounts.testAccountConnection')"
    width="wide"
    :blocked="previewOpen" @close="handleClose"
  >
    <AntButton v-if="mixedVideo && !useVideoTest" class="mb-3" @click="grokTestMode='video'">测试视频生成</AntButton>
    <AntButton v-if="useVideoTest && !videoOnly" class="mb-3" @click="grokTestMode='text'">返回其他测试</AntButton>
    <VideoTest v-if="show && account && useVideoTest" :account="account" :key="account.id"/>
    <div v-else class="test-panel">
      <div v-if="account" class="account-drawer-context">
        <div class="test-identity">
          <PlatformBrandIcon :platform="account.platform" :size="24" />
          <strong>{{ account.name }}</strong>
          <AntTag>{{ account.type }}</AntTag>
        </div>
        <AntBadge :status="account.status === 'active' ? 'success' : account.status === 'error' ? 'error' : 'default'"
          :text="t(`admin.accounts.status.${account.status}`)" />
      </div>
      <div class="test-choices">
        <div v-if="supportsManualTestType">
          <label class="input-label" for="test-kind">{{ t('admin.accounts.testKind') }}</label>
          <AntSelect id="test-kind" v-model:value="testKind" :options="testKindOptions" :disabled="isRunning" />
        </div>
        <div v-if="isGrokAccount">
          <label class="input-label" for="test-grok-mode">{{ t('admin.accounts.grok.testMode') }}</label>
          <AntSelect id="test-grok-mode" v-model:value="grokTestMode" :options="grokTestModeOptions" :disabled="isRunning" />
        </div>
        <div v-if="showEndpointSelect">
          <label class="input-label" for="test-endpoint">{{ t('admin.accounts.testEndpoint') }}</label>
          <AntSelect id="test-endpoint" :value="testEndpoint" :options="testEndpointOptions"
            :disabled="isRunning" @update:value="selectTestEndpoint(String($event))" />
        </div>
        <div v-else-if="endpointSummary">
          <label class="input-label">{{ t('admin.accounts.testEndpoint') }}</label>
          <AntTag>{{ endpointSummary }}</AntTag>
        </div>
        <div v-if="showModelSelect">
          <label class="input-label" for="test-model">{{ t('admin.accounts.testModel') }}</label>
          <AntSelect id="test-model" :value="selectedModelId || undefined" show-search :filter-option="false"
            :options="searchableModels" :loading="loadingModels" :disabled="loadingModels || isRunning"
            @search="modelSearch = $event" @dropdown-visible-change="modelSearch = ''"
            :placeholder="loadingModels ? t('common.loading') : t('admin.accounts.selectTestModel')"
            @update:value="selectTestModel(String($event))" />
        </div>
      </div>
      <AntAlert v-if="showModelSelect && !loadingModels && !modelChoices.length && !selectedModelId" show-icon :type="modelLoadFailed ? 'error' : 'warning'"
        :message="t(modelLoadFailed ? 'admin.accounts.testModelsUnavailable' : 'admin.accounts.emptyTestModelsHint')">
        <template #action><AntButton size="small" type="link" @click="loadAvailableModels">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <p v-if="isGrokAccount" class="input-hint">{{ t('admin.accounts.grok.testModeHint') }}</p>
      <div v-if="supportsPromptInput">
        <label class="input-label" for="test-prompt">{{ promptInputLabel }}</label>
        <AntTextarea id="test-prompt" v-model:value="testPrompt" :placeholder="promptInputPlaceholder"
          :disabled="isRunning" :auto-size="{ minRows: 3, maxRows: 8 }" />
        <p v-if="promptInputHint" class="input-hint">{{ promptInputHint }}</p>
      </div>
      <p v-else-if="isGrokAccount && promptInputHint" class="input-hint">{{ promptInputHint }}</p>

      <!-- Optional media uploads for real generation / transcription -->
      <div v-if="supportsImageUpload" class="space-y-1.5">
        <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ imageUploadLabel }}
        </label>
        <div class="flex items-center gap-3">
          <AntButton class="shrink-0"
            :disabled="status === 'connecting'"
            @click="imageFileInput?.click()"
          >
            {{ t('admin.accounts.grok.chooseImageFile') }}
          </AntButton>
          <span class="min-w-0 truncate text-xs text-gray-500 dark:text-gray-400">
            {{
              uploadImageName
                ? t('common.selectedFile', { name: uploadImageName })
                : t('common.noFileSelected')
            }}
          </span>
          <input
            ref="imageFileInput"
            type="file"
            accept="image/png,image/jpeg,image/webp,image/gif"
            class="hidden"
            :disabled="status === 'connecting'"
            @change="onImageFileChange"
          />
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ imageUploadHint }}</p>
        <div v-if="uploadImagePreview" class="overflow-hidden rounded-lg border border-gray-200 dark:border-dark-500">
          <img
            :src="uploadImagePreview"
            :alt="t('admin.accounts.grok.uploadPreviewAlt')"
            class="max-h-40 w-full object-contain bg-gray-50 dark:bg-dark-700"
          />
        </div>
      </div>

      <div v-if="supportsAudioUpload" class="space-y-1.5">
        <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ t('admin.accounts.grok.audioUploadLabel') }}
        </label>
        <div class="flex items-center gap-3">
          <AntButton class="shrink-0"
            :disabled="status === 'connecting'"
            @click="audioFileInput?.click()"
          >
            {{ t('admin.accounts.grok.chooseAudioFile') }}
          </AntButton>
          <span class="min-w-0 truncate text-xs text-gray-500 dark:text-gray-400">
            {{
              uploadAudioName
                ? t('common.selectedFile', { name: uploadAudioName })
                : t('common.noFileSelected')
            }}
          </span>
          <input
            ref="audioFileInput"
            type="file"
            accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm"
            class="hidden"
            :disabled="status === 'connecting'"
            @change="onAudioFileChange"
          />
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.grok.audioUploadHint') }}</p>
      </div>

      <section class="test-result" aria-live="polite">
        <header>
          <AntBadge :status="resultStatus" :text="t(resultLabel)" />
          <AntButton v-if="outputLines.length || errorMessage" type="text" size="small" @click="copyOutput">
            <CopyOutlined /> {{ t('admin.accounts.copyOutput') }}
          </AntButton>
        </header>
        <AntAlert v-if="errorMessage && !emptyImageResult" type="error" show-icon :message="errorMessage" />
        <section v-if="generatedImages.length || emptyImageResult" class="test-images" aria-labelledby="test-image-heading">
          <h3 id="test-image-heading">{{ t('admin.accounts.testImageResult') }}</h3>
          <div v-if="generatedImages.length" class="test-image-grid">
            <div v-for="(image, index) in generatedImages" :key="index" class="test-image-item">
              <AntImage v-if="!image.failed" :src="image.url" :alt="t('admin.accounts.imagePreviewAlt', { index: index + 1 })"
                :preview="{ onVisibleChange: (open: boolean) => previewOpen = open }" @error="image.failed = true" />
              <AntAlert v-else type="warning" show-icon :message="t('admin.accounts.testImageLoadFailed')" />
            </div>
          </div>
          <div v-else-if="status === 'connecting'" class="test-image-pending">
            <AntSpin size="small" />{{ t('admin.accounts.testImageWaiting') }}
          </div>
          <AntAlert v-else type="warning" show-icon :message="errorMessage" />
        </section>
        <div v-if="status !== 'idle' && (outputLines.length || streamingContent)" ref="terminalRef" class="test-log" role="log">
          <div v-for="(line, index) in outputLines" :key="index" :class="line.class">{{ line.text }}</div>
          <div v-if="streamingContent" class="text-green-300">{{ streamingContent }}</div>
        </div>
        <div v-if="testMetrics" class="test-metrics" data-test="account-test-metrics">
          <div class="test-metrics-title">{{ t('admin.accounts.testUsageAndSpeed') }}</div>
          <div class="test-metrics-grid">
            <div class="test-metrics-usage">
              <span class="test-metrics-label">{{ t('admin.accounts.testTokenUsage') }}</span>
              <UsageTokenCounts v-if="testMetrics.usage_available" :row="testUsageCounts" />
              <span v-else class="test-metrics-unavailable">{{ t('admin.accounts.testUsageUnavailable') }}</span>
            </div>
            <dl class="test-metrics-timing">
              <div><dt>{{ t('admin.accounts.testDuration') }}</dt><dd>{{ formatTestMetricMs(testMetrics.duration_ms) }}</dd></div>
              <div><dt>{{ t('admin.accounts.testFirstToken') }}</dt><dd>{{ formatTestMetricMs(testMetrics.first_token_ms) }}</dd></div>
              <div><dt>{{ t('admin.accounts.testTPS') }}</dt><dd>{{ testMetrics.tokens_per_second > 0 ? `${testMetrics.tokens_per_second.toFixed(1)} tok/s` : '—' }}</dd></div>
            </dl>
          </div>
        </div>
      </section>

      <div v-if="generatedAudios.length > 0" class="space-y-2">
        <div class="text-xs font-medium text-gray-600 dark:text-gray-300">
          {{ t('admin.accounts.audioPreview') }}
        </div>
        <div
          v-for="(audio, index) in generatedAudios"
          :key="`audio-${index}`"
          class="rounded-xl border border-gray-200 bg-white p-3 dark:border-dark-500 dark:bg-dark-700"
        >
          <audio :src="audio.url" controls class="w-full" :type="audio.mimeType" />
          <div class="mt-1 text-xs text-gray-500 dark:text-gray-300">{{ audio.mimeType || 'audio/*' }}</div>
        </div>
      </div>

      <div v-if="generatedVideos.length > 0" class="space-y-2">
        <div class="text-xs font-medium text-gray-600 dark:text-gray-300">
          {{ t('admin.accounts.videoPreview') }}
        </div>
        <div
          v-for="(video, index) in generatedVideos"
          :key="`video-${index}`"
          class="overflow-hidden rounded-xl border border-gray-200 bg-black dark:border-dark-500"
        >
          <video :src="video.url" controls class="max-h-[360px] w-full" :type="video.mimeType" />
          <div class="border-t border-gray-100 bg-white px-3 py-1.5 text-xs text-gray-500 dark:border-dark-500 dark:bg-dark-700 dark:text-gray-300">
            {{ video.mimeType || 'video/*' }}
          </div>
        </div>
      </div>

    </div>

    <template #footer>
      <div class="flex justify-end gap-3">
        <AntButton @click="handleClose">{{ t('common.close') }}</AntButton>
        <AntButton v-if="!useVideoTest" type="primary" :disabled="!canStartTest" :loading="status === 'connecting'" @click="startTest">
          <template v-if="status !== 'connecting'" #icon>
            <PlayCircleOutlined v-if="status === 'idle'" /><ReloadOutlined v-else />
          </template>
          {{ t(status === 'connecting' ? 'admin.accounts.testing' : status === 'idle' ? 'admin.accounts.startTest' : 'admin.accounts.retry') }}
        </AntButton>
      </div>
    </template>
  </AccountDrawer>
</template>

<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import AntSelect from 'ant-design-vue/es/select'
import { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntBadge from 'ant-design-vue/es/badge'
import AntAlert from 'ant-design-vue/es/alert'
import AntImage from 'ant-design-vue/es/image'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import { CopyOutlined, PlayCircleOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { computed, ref, watch, nextTick, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import UsageTokenCounts from '@/components/usage/UsageTokenCounts.vue'
import { useClipboard } from '@/composables/useClipboard'
import { isGeminiImageGenerationModel } from '@/utils/imageModels'
import { buildApiUrl } from '@/api/client'
import { ADMIN_UI_REQUEST_HEADER } from '@/api/adminUIRequest'
import { adminAPI } from '@/api/admin'
import type { Account, ClaudeModel } from '@/types'

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

interface OutputLine {
  text: string
  class: string
}

interface PreviewMedia {
  url: string
  mimeType?: string
}

interface PreviewImage {
  url: string
  failed?: boolean
}

interface AccountTestMetrics {
  usage_available: boolean
  input_tokens: number
  output_tokens: number
  cache_read_tokens: number
  cache_creation_tokens: number
  duration_ms: number
  first_token_ms: number
  tokens_per_second: number
}

const props = defineProps<{
  show: boolean
  account: Account | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const terminalRef = ref<HTMLElement | null>(null)
const status = ref<'idle' | 'connecting' | 'success' | 'error'>('idle')
const outputLines = ref<OutputLine[]>([])
const streamingContent = ref('')
const errorMessage = ref('')
const availableModels = ref<ClaudeModel[]>([])
const selectedModelId = ref('')
const testKind = ref<'text' | 'image'>('text')
const textTestPrompt = ref('')
const imageTestPrompt = ref('')
const testPrompt = computed({
  get: () => testKind.value === 'image' ? imageTestPrompt.value : textTestPrompt.value,
  set: (value: string) => {
    if (testKind.value === 'image') imageTestPrompt.value = value
    else textTestPrompt.value = value
  }
})
const loadingModels = ref(false)
let abortController: AbortController | null = null
const generatedImages = ref<PreviewImage[]>([])
const generatedAudios = ref<PreviewMedia[]>([])
const generatedVideos = ref<PreviewMedia[]>([])
const testMetrics = ref<AccountTestMetrics | null>(null)
const previewOpen = ref(false)
const modelLoadFailed = ref(false)
const isRunning = computed(() => status.value === 'connecting')
const imagePreviewUnavailable = computed(() => status.value === 'success' && generatedImages.value.length > 0 && generatedImages.value.every(image => image.failed))
const resultStatus = computed(() => imagePreviewUnavailable.value ? 'warning' : ({
  idle: 'default', connecting: 'processing', success: 'success', error: 'error'
} as const)[status.value])
const resultLabel = computed(() => imagePreviewUnavailable.value ? 'admin.accounts.testImagePreviewUnavailable' : ({
  idle: 'admin.accounts.testWaiting', connecting: 'admin.accounts.connectingToApi',
  success: 'admin.accounts.testCompleted', error: 'admin.accounts.testFailed'
})[status.value])
const testMode = ref<'default' | 'compact'>('default')
const testEndpoint = ref('auto')
const defaultTestEndpoint = computed(() =>
  props.account?.platform === 'openai' && props.account?.type !== 'apikey' ? 'responses' : 'auto'
)
const grokTestMode = ref<'text' | 'image' | 'video' | 'search' | 'tts' | 'stt' | 'realtime'>('text')
const uploadImageDataURL = ref('')
const uploadImagePreview = ref('')
const uploadImageName = ref('')
const uploadAudioDataURL = ref('')
const uploadAudioName = ref('')
const imageFileInput = ref<HTMLInputElement | null>(null)
const audioFileInput = ref<HTMLInputElement | null>(null)
const isOpenAIAccount = computed(() => props.account?.platform === 'openai')
import VideoTest from './VideoTest.vue'
const videoOnly = computed(()=>!!(props.account?.extra?.video as {only?:boolean})?.only)
const mixedVideo = computed(()=>(props.account?.platform==='openai'||props.account?.platform==='minimax') && !videoOnly.value && (!!props.account.extra?.video || (props.account.credentials?.openai_capabilities as string[] | undefined)?.includes('seedance')))
const useVideoTest=computed(()=>videoOnly.value || grokTestMode.value==='video' && (props.account?.platform==='grok'||mixedVideo.value))
const isGrokAccount = computed(() => props.account?.platform === 'grok')
const supportsManualTestType = computed(() => ['openai', 'gemini', 'antigravity'].includes(props.account?.platform || ''))
const testKindOptions = computed(() => [
  { value: 'text', label: t('admin.accounts.testKindText') },
  { value: 'image', label: t('admin.accounts.testKindImage') }
])
const testEndpointOptions = computed(() => {
  const platform = props.account?.platform
  if (platform === 'openai' && testKind.value === 'image') {
    return [{ value: 'images', label: t('admin.accounts.testEndpoints.images') }]
  }
  if (platform === 'openai') {
    const options = props.account?.type === 'apikey'
      ? [{ value: 'auto', label: t('admin.accounts.testEndpoints.accountDefault') }]
      : []
    options.push({ value: 'responses', label: t('admin.accounts.testEndpoints.responses') })
    if (props.account?.type === 'apikey') options.push({ value: 'chat_completions', label: t('admin.accounts.testEndpoints.chatCompletions') })
    options.push({ value: 'compact', label: t('admin.accounts.openai.testModeCompact') })
    return options
  }
  if (platform === 'qwen') {
    return [
      { value: 'auto', label: t('admin.accounts.testEndpoints.accountDefault') },
      { value: 'responses', label: t('admin.accounts.testEndpoints.responses') },
      { value: 'chat_completions', label: t('admin.accounts.testEndpoints.chatCompletions') },
      { value: 'anthropic', label: t('admin.accounts.testEndpoints.messages') }
    ]
  }
  return []
})
const showEndpointSelect = computed(() => testEndpointOptions.value.length > 1)
const endpointSummary = computed(() => {
  if (props.account?.platform === 'openai' && testKind.value === 'image') return t('admin.accounts.testEndpoints.images')
  if (props.account?.platform === 'gemini') return t('admin.accounts.testEndpoints.gemini')
  if (props.account?.platform === 'antigravity') return t('admin.accounts.testEndpoints.antigravity')
  return ''
})
const grokTestModeOptions = computed(() => [
  { value: 'text', label: t('admin.accounts.grok.testModeText') },
  { value: 'image', label: t('admin.accounts.grok.testModeImage') },
  { value: 'video', label: t('admin.accounts.grok.testModeVideo') },
  { value: 'search', label: t('admin.accounts.grok.testModeSearch') },
  { value: 'tts', label: t('admin.accounts.grok.testModeTTS') },
  { value: 'stt', label: t('admin.accounts.grok.testModeSTT') },
  { value: 'realtime', label: t('admin.accounts.grok.testModeRealtime') }
])
const prioritizedGeminiModels = ['gemini-3.1-flash-image', 'gemini-2.5-flash-image', 'gemini-3.5-flash', 'gemini-2.5-flash', 'gemini-2.5-pro', 'gemini-3-flash-preview', 'gemini-3-pro-preview', 'gemini-2.0-flash']
const supportsGeminiImageTest = computed(() => {
  const account = props.account
  if (account?.platform !== 'gemini' && account?.platform !== 'antigravity') return false
  return isGeminiImageGenerationModel(selectedModelId.value, account.credentials?.model_mapping)
})

function isOpenAIImageModel(id: string) {
  const account = props.account
  if (account?.platform !== 'openai') return false
  // 透传模式的映射键只用于筛选，不能用旧的映射目标判断测试端点。
  const passthrough = account.extra?.openai_passthrough ?? account.extra?.openai_oauth_passthrough
  const mapping = account.credentials?.model_mapping as Record<string, unknown> | undefined
  const target = passthrough ? id : mapping?.[id]
  return (typeof target === 'string' && target.trim() || id).toLowerCase().startsWith('gpt-image-')
}
const supportsOpenAIImageTest = computed(() => isOpenAIImageModel(selectedModelId.value))

const isGrokImageModel = (id: string) => {
  const modelID = id.toLowerCase()
  return (
    modelID === 'grok-imagine' ||
    modelID === 'grok-imagine-edit' ||
    modelID.startsWith('grok-imagine-image')
  )
}
const isGrokVideoModel = (id: string) => {
  const modelID = id.toLowerCase()
  return modelID.startsWith('grok-imagine-video') || modelID.startsWith('grok-video')
}
const isGrokTextModel = (id: string) => !isGrokImageModel(id) && !isGrokVideoModel(id)

const supportsGrokImageTest = computed(
  () => isGrokAccount.value && grokTestMode.value === 'image'
)
const supportsGrokVideoTest = computed(
  () => isGrokAccount.value && grokTestMode.value === 'video'
)

const supportsImageTest = computed(
  () => supportsGeminiImageTest.value || supportsOpenAIImageTest.value || supportsGrokImageTest.value
)
const emptyImageResult = computed(() => supportsImageTest.value && status.value !== 'idle' && generatedImages.value.length === 0)

// Model select only when the mode needs a model.
const showModelSelect = computed(() => {
  if (!isGrokAccount.value) return true
  return grokTestMode.value === 'text' || grokTestMode.value === 'image' || grokTestMode.value === 'video'
})

const isImageGenerationModel = (id: string) => {
  const account = props.account
  if (account?.platform === 'openai') return isOpenAIImageModel(id)
  if (account?.platform === 'gemini' || account?.platform === 'antigravity') {
    return isGeminiImageGenerationModel(id, account.credentials?.model_mapping)
  }
  return false
}
const modelOptionsForMode = computed(() => {
  if (isGrokAccount.value) {
    if (grokTestMode.value === 'image') return availableModels.value.filter(model => isGrokImageModel(model.id))
    if (grokTestMode.value === 'video') return availableModels.value.filter(model => isGrokVideoModel(model.id))
    if (grokTestMode.value === 'text') return availableModels.value.filter(model => isGrokTextModel(model.id))
    return []
  }
  if (supportsManualTestType.value) {
    return availableModels.value.filter(model => isImageGenerationModel(model.id) === (testKind.value === 'image'))
  }
  return availableModels.value
})

const supportsPromptInput = computed(() => {
  if (isOpenAIAccount.value && testMode.value === 'compact') return false
  if (isGrokAccount.value) return ['text', 'image', 'video', 'search', 'tts'].includes(grokTestMode.value)
  return true
})

const supportsImageUpload = computed(
  () => isGrokAccount.value && (grokTestMode.value === 'image' || grokTestMode.value === 'video')
)
const supportsAudioUpload = computed(() => isGrokAccount.value && grokTestMode.value === 'stt')
const imageUploadLabel = computed(() =>
  grokTestMode.value === 'video'
    ? t('admin.accounts.grok.videoFirstFrameLabel')
    : t('admin.accounts.grok.imageUploadLabel')
)

const imageUploadHint = computed(() =>
  grokTestMode.value === 'video'
    ? t('admin.accounts.grok.videoFirstFrameHint')
    : t('admin.accounts.grok.imageUploadHint')
)

const readFileAsDataURL = (file: File): Promise<string> =>
  new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result || ''))
    reader.onerror = () => reject(new Error(t('admin.accounts.grok.fileReadFailed')))
    reader.readAsDataURL(file)
  })

const onImageFileChange = async (event: Event) => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) {
    uploadImageDataURL.value = ''
    uploadImagePreview.value = ''
    uploadImageName.value = ''
    return
  }
  if (file.size > 6 * 1024 * 1024) {
    errorMessage.value = t('admin.accounts.grok.mediaTooLarge')
    status.value = 'error'
    input.value = ''
    return
  }
  try {
    const dataURL = await readFileAsDataURL(file)
    uploadImageDataURL.value = dataURL
    uploadImagePreview.value = dataURL
    uploadImageName.value = file.name
  } catch {
    uploadImageDataURL.value = ''
    uploadImagePreview.value = ''
    uploadImageName.value = ''
    errorMessage.value = t('admin.accounts.grok.fileReadFailed')
    status.value = 'error'
  }
}

const onAudioFileChange = async (event: Event) => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) {
    uploadAudioDataURL.value = ''
    uploadAudioName.value = ''
    return
  }
  if (file.size > 6 * 1024 * 1024) {
    errorMessage.value = t('admin.accounts.grok.mediaTooLarge')
    status.value = 'error'
    input.value = ''
    return
  }
  try {
    uploadAudioDataURL.value = await readFileAsDataURL(file)
    uploadAudioName.value = file.name
  } catch {
    uploadAudioDataURL.value = ''
    uploadAudioName.value = ''
    errorMessage.value = t('admin.accounts.grok.fileReadFailed')
    status.value = 'error'
  }
}

const clearMediaUploads = () => {
  uploadImageDataURL.value = ''
  uploadImagePreview.value = ''
  uploadImageName.value = ''
  uploadAudioDataURL.value = ''
  uploadAudioName.value = ''
  if (imageFileInput.value) imageFileInput.value.value = ''
  if (audioFileInput.value) audioFileInput.value.value = ''
}

const promptInputLabel = computed(() => {
  if (supportsGrokVideoTest.value || grokTestMode.value === 'video') {
    return t('admin.accounts.videoPromptLabel')
  }
  if (testKind.value === 'image' || supportsImageTest.value || grokTestMode.value === 'image') {
    return t('admin.accounts.imagePromptLabel')
  }
  if (!isGrokAccount.value) return t('admin.accounts.testTextPromptLabel')
  if (grokTestMode.value === 'search') {
    return t('admin.accounts.grok.searchQueryLabel')
  }
  if (grokTestMode.value === 'tts') {
    return t('admin.accounts.grok.ttsTextLabel')
  }
  return t('admin.accounts.imagePromptLabel')
})

const promptInputPlaceholder = computed(() => {
  if (grokTestMode.value === 'video') {
    return t('admin.accounts.videoPromptPlaceholder')
  }
  if (testKind.value === 'image' || grokTestMode.value === 'image' || supportsImageTest.value) {
    return t('admin.accounts.imagePromptPlaceholder')
  }
  if (!isGrokAccount.value) return t('admin.accounts.testTextPromptPlaceholder')
  if (grokTestMode.value === 'search') {
    return t('admin.accounts.grok.searchQueryPlaceholder')
  }
  if (grokTestMode.value === 'tts') {
    return t('admin.accounts.grok.ttsTextPlaceholder')
  }
  return ''
})

const promptInputHint = computed(() => {
  if (grokTestMode.value === 'video') {
    return t('admin.accounts.videoTestHint')
  }
  if (testKind.value === 'image' || grokTestMode.value === 'image' || supportsImageTest.value) {
    return t('admin.accounts.imageTestHint')
  }
  if (!isGrokAccount.value) return t('admin.accounts.testTextPromptHint')
  if (grokTestMode.value === 'search') {
    return t('admin.accounts.grok.searchTestHint')
  }
  if (grokTestMode.value === 'tts') {
    return t('admin.accounts.grok.ttsTestHint')
  }
  if (grokTestMode.value === 'stt') {
    return t('admin.accounts.grok.sttTestHint')
  }
  if (grokTestMode.value === 'realtime') {
    return t('admin.accounts.grok.realtimeTestHint')
  }
  return ''
})

const modelChoices = computed(() => modelOptionsForMode.value.map(model => ({
  value: model.id, label: model.display_name && model.display_name !== model.id ? `${model.display_name} · ${model.id}` : model.id
})))

const modelSearch = ref('')
const searchableModels = computed(() => {
  const id = modelSearch.value.trim()
  if (!id) return modelChoices.value
  const matches = modelChoices.value.filter(option => option.label.toLowerCase().includes(id.toLowerCase()))
  if (!matches.some(option => option.value === id)) {
    matches.push({ value: id, label: `${t('admin.accounts.useCustomTestModel')} ${id}` })
  }
  return matches
})

function selectTestModel(id: string) {
  modelSearch.value = ''
  if (supportsManualTestType.value) testKind.value = isImageGenerationModel(id) ? 'image' : 'text'
  selectedModelId.value = id
}

const canStartTest = computed(() => {
  if (status.value === 'connecting') return false
  if (isGrokAccount.value) {
    if (
      grokTestMode.value === 'search' ||
      grokTestMode.value === 'tts' ||
      grokTestMode.value === 'stt' ||
      grokTestMode.value === 'realtime'
    ) {
      return true // standalone modes (prompt/model optional)
    }
    return Boolean(selectedModelId.value)
  }
  return Boolean(selectedModelId.value)
})

const sortTestModels = (models: ClaudeModel[]) => {
  const priorityMap = new Map(prioritizedGeminiModels.map((id, index) => [id, index]))

  return [...models].sort((a, b) => {
    const aPriority = priorityMap.get(a.id) ?? Number.MAX_SAFE_INTEGER
    const bPriority = priorityMap.get(b.id) ?? Number.MAX_SAFE_INTEGER
    if (aPriority !== bPriority) return aPriority - bPriority
    return 0
  })
}

// Load available models when modal opens
const applyDefaultPromptForMode = () => {
  if (!supportsPromptInput.value) return
  if (testPrompt.value.trim()) return
  if (grokTestMode.value === 'video') {
    testPrompt.value = t('admin.accounts.videoPromptDefault')
  } else if (testKind.value === 'image' || grokTestMode.value === 'image' || supportsImageTest.value) {
    testPrompt.value = t('admin.accounts.imagePromptDefault')
  } else if (grokTestMode.value === 'search') {
    testPrompt.value = t('admin.accounts.grok.searchQueryDefault')
  } else if (grokTestMode.value === 'tts') {
    testPrompt.value = t('admin.accounts.grok.ttsTextDefault')
  }
}

const pickDefaultModelForMode = () => {
  const opts = modelOptionsForMode.value
  if (!opts.length) {
    selectedModelId.value = ''
    return
  }
  if (opts.some((m) => m.id === selectedModelId.value)) return
  if (isGrokAccount.value && grokTestMode.value === 'text') {
    const preferred = opts.find(model => model.id.includes('grok-4.5')) || opts.find(model => model.id === 'grok') || opts[0]
    selectedModelId.value = preferred.id
    return
  }
  if (testKind.value === 'text') {
    const preferred = props.account?.platform === 'anthropic' ? opts.find(model => model.id.includes('sonnet')) : undefined
    selectedModelId.value = (preferred || opts[0]).id
    return
  }
  selectedModelId.value = opts[0].id
}

let catalogVersion = 0
async function loadAvailableModels() {
  const account = props.account
  if (!account || !props.show) return
  modelSearch.value = ''
  const version = ++catalogVersion
  loadingModels.value = true
  modelLoadFailed.value = false
  availableModels.value = []
  selectedModelId.value = ''
  try {
    const models = await adminAPI.accounts.getAvailableModels(account.id)
    // 连续打开不同账号时，只接收当前抽屉的结果。
    if (version !== catalogVersion) return
    availableModels.value = ['gemini', 'antigravity'].includes(account.platform) ? sortTestModels(models) : models
    pickDefaultModelForMode()
    applyDefaultPromptForMode()
  } catch {
    if (version === catalogVersion) modelLoadFailed.value = true
  } finally {
    if (version === catalogVersion) loadingModels.value = false
  }
}

const resetState = () => {
  status.value = 'idle'
  outputLines.value = []
  streamingContent.value = ''
  errorMessage.value = ''
  generatedImages.value = []
  generatedAudios.value = []
  generatedVideos.value = []
  testMetrics.value = null
  previewOpen.value = false
}

const testUsageCounts = computed(() => ({
  input_tokens: testMetrics.value?.input_tokens ?? 0,
  output_tokens: testMetrics.value?.output_tokens ?? 0,
  cache_read_tokens: testMetrics.value?.cache_read_tokens ?? 0,
  cache_creation_tokens: testMetrics.value?.cache_creation_tokens ?? 0,
  cache_creation_5m_tokens: 0,
  cache_creation_1h_tokens: 0,
  image_input_tokens: 0,
  image_output_tokens: 0
}))

function formatTestMetricMs(value: number) {
  return value > 0 ? `${value.toLocaleString()} ms` : '—'
}

const handleClose = () => {
  stopRequests()
  emit('close')
}

const abortStream = () => {
  if (abortController) {
    abortController.abort()
    abortController = null
  }
}

function stopRequests() {
  catalogVersion++
  abortStream()
}

watch([() => props.show, () => props.account?.id], ([visible]) => {
  stopRequests()
  if (!visible || !props.account) return
  resetState()
  clearMediaUploads()
  textTestPrompt.value = ''
  imageTestPrompt.value = ''
  testMode.value = 'default'
  testKind.value = 'text'
  testEndpoint.value = defaultTestEndpoint.value
  grokTestMode.value = 'text'
  void loadAvailableModels()
}, { immediate: true })
onBeforeUnmount(stopRequests)

watch(testKind, () => {
  if (!supportsManualTestType.value) return
  const keepSelection = selectedModelId.value && isImageGenerationModel(selectedModelId.value) === (testKind.value === 'image')
  testMode.value = 'default'
  testEndpoint.value = testKind.value === 'image' && props.account?.platform === 'openai' ? 'images' : defaultTestEndpoint.value
  clearMediaUploads()
  if (!keepSelection) pickDefaultModelForMode()
  applyDefaultPromptForMode()
})

function selectTestEndpoint(endpoint: string) {
  testEndpoint.value = endpoint
  testMode.value = endpoint === 'compact' ? 'compact' : 'default'
  if (endpoint === 'compact' && supportsManualTestType.value && testKind.value === 'image') testKind.value = 'text'
}

watch([selectedModelId, testMode, grokTestMode, testEndpoint], () => {
  if (!isRunning.value) resetState()
  applyDefaultPromptForMode()
})
watch(grokTestMode, () => {
  if (!isGrokAccount.value) return
  textTestPrompt.value = ''
  imageTestPrompt.value = ''
  clearMediaUploads()
  pickDefaultModelForMode()
  applyDefaultPromptForMode()
})

const addLine = (text: string, className: string = 'text-gray-300') => {
  outputLines.value.push({ text, class: className })
  scrollToBottom()
}

const scrollToBottom = async () => {
  await nextTick()
  if (terminalRef.value) {
    terminalRef.value.scrollTop = terminalRef.value.scrollHeight
  }
}

const startTest = async () => {
  if (!props.account || !canStartTest.value) return
  resetState()
  status.value = 'connecting'
  addLine(t('admin.accounts.startingTestForAccount', { name: props.account.name }), 'text-blue-400')
  addLine(t('admin.accounts.testAccountTypeLabel', { type: props.account.type }), 'text-gray-400')
  if (isGrokAccount.value) {
    const modeLabel =
      grokTestModeOptions.value.find((o) => o.value === grokTestMode.value)?.label || grokTestMode.value
    addLine(t('admin.accounts.grok.selectedTestMode', { mode: modeLabel }), 'text-gray-400')
  }
  addLine('', 'text-gray-300')

  abortStream()

  const controller = new AbortController()
  abortController = controller

  try {
    const requestBody: {
      model_id: string
      prompt: string
      mode?: string
      endpoint?: string
      image_data_url?: string
      audio_data_url?: string
    } = {
      model_id: showModelSelect.value ? selectedModelId.value : '',
      prompt: supportsPromptInput.value ? testPrompt.value.trim() : ''
    }
    if (isOpenAIAccount.value) requestBody.mode = testMode.value
    if (isOpenAIAccount.value || props.account.platform === 'qwen') {
      if (testEndpoint.value !== 'auto' && testEndpoint.value !== 'compact') requestBody.endpoint = testEndpoint.value
    }
    if (isGrokAccount.value) {
      // Always send explicit Grok mode. search/tts/stt/realtime are standalone
      // endpoints (no free-form model select). text/image/video use optional model.
      requestBody.mode = grokTestMode.value
      if (
        grokTestMode.value === 'search' ||
        grokTestMode.value === 'tts' ||
        grokTestMode.value === 'stt' ||
        grokTestMode.value === 'realtime'
      ) {
        requestBody.model_id = ''
      }
      if (uploadImageDataURL.value && (grokTestMode.value === 'image' || grokTestMode.value === 'video')) {
        requestBody.image_data_url = uploadImageDataURL.value
      }
      if (uploadAudioDataURL.value && grokTestMode.value === 'stt') {
        requestBody.audio_data_url = uploadAudioDataURL.value
      }
    }

    // Use the configured API base; EventSource does not support POST.
    const url = buildApiUrl(`/admin/accounts/${props.account.id}/test`)

    // Use fetch with streaming for SSE since EventSource doesn't support POST
    const response = await fetch(url, {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${localStorage.getItem('auth_token')}`,
        'Content-Type': 'application/json',
        [ADMIN_UI_REQUEST_HEADER]: '1'
      },
      body: JSON.stringify(requestBody),
      signal: controller.signal
    })

    if (controller.signal.aborted) return
    if (!response.ok) {
      throw new Error(`HTTP error! status: ${response.status}`)
    }

    const reader = response.body?.getReader()
    if (!reader) {
      throw new Error(t('admin.accounts.grok.noResponseBody'))
    }

    const decoder = new TextDecoder()
    let buffer = ''

    while (true) {
      const { done, value } = await reader.read()
      if (controller.signal.aborted) return
      buffer += done ? decoder.decode() + '\n' : decoder.decode(value, { stream: true })
      const lines = buffer.split('\n')
      buffer = lines.pop() || ''

      for (const line of lines) {
        if (line.startsWith('data:')) {
          const jsonStr = line.slice(5).trim()
          if (jsonStr) {
            try {
              const event = JSON.parse(jsonStr)
              handleEvent(event, requestBody)
            } catch (e) {
              console.error('Failed to parse SSE event:', e)
            }
          }
        }
      }
      if (done) break
    }
    if (status.value === 'connecting') {
      status.value = 'error'
      errorMessage.value = t('admin.accounts.testStreamInterrupted')
    }
  } catch (error: unknown) {
    if (controller.signal.aborted) return
    if (error instanceof DOMException && error.name === 'AbortError') {
      status.value = 'idle'
      return
    }
    status.value = 'error'
    const msg = error instanceof Error ? error.message : t('common.unknownError')
    errorMessage.value = msg

  } finally {
    if (controller === abortController) abortController = null
  }
}

const handleEvent = (event: {
  type: string
  text?: string
  model?: string
  upstream_model?: string
  code?: string
  success?: boolean
  error?: string
  metrics?: AccountTestMetrics
  image_url?: string
  audio_url?: string
  video_url?: string
  mime_type?: string
}, request: { model_id: string; prompt: string }) => {
  if (streamingContent.value && ['status', 'response_model', 'test_complete', 'error'].includes(event.type)) {
    addLine(streamingContent.value, 'text-green-300')
    streamingContent.value = ''
  }
  switch (event.type) {
    case 'test_start':
      addLine(t('admin.accounts.connectedToApi'), 'text-green-400')
      if (request.model_id) {
        addLine(t('admin.accounts.testRequestedModel', { model: request.model_id }), 'text-cyan-400')
      }
      if (event.upstream_model || event.model) {
        addLine(t('admin.accounts.testOutboundModel', { model: event.upstream_model || event.model }), 'text-cyan-400')
      }
      addLine(
        isGrokAccount.value
          ? grokTestMode.value === 'video'
            ? t('admin.accounts.sendingVideoRequest')
            : grokTestMode.value === 'image'
              ? t('admin.accounts.sendingImageRequest')
              : grokTestMode.value === 'search'
                ? t('admin.accounts.grok.sendingSearchRequest')
                : grokTestMode.value === 'tts'
                  ? t('admin.accounts.grok.sendingTTSRequest')
                  : grokTestMode.value === 'stt'
                    ? t('admin.accounts.grok.sendingSTTRequest')
                    : grokTestMode.value === 'realtime'
                      ? t('admin.accounts.grok.sendingRealtimeRequest')
                      : t('admin.accounts.testSentPrompt', { prompt: request.prompt || 'hi' })
          : supportsImageTest.value
            ? t('admin.accounts.sendingImageRequest')
            : t('admin.accounts.testSentPrompt', { prompt: request.prompt || 'hi' }),
        'text-gray-400'
      )
      addLine('', 'text-gray-300')
      addLine(t('admin.accounts.response'), 'text-yellow-400')
      break

    case 'response_model':
      if (event.model) addLine(t('admin.accounts.testResponseModel', { model: event.model }), 'text-cyan-300')
      break

    case 'content':
      if (event.text) {
        streamingContent.value += event.text
        scrollToBottom()
      }
      break

    case 'image':
      if (event.image_url) {
        generatedImages.value.push({ url: event.image_url })
        addLine(t('admin.accounts.imageReceived', { count: generatedImages.value.length }), 'text-purple-300')
      }
      break

    case 'audio':
      if (event.audio_url) {
        generatedAudios.value.push({
          url: event.audio_url,
          mimeType: event.mime_type
        })
        addLine(t('admin.accounts.audioReceived', { count: generatedAudios.value.length }), 'text-purple-300')
      }
      break

    case 'video':
      if (event.video_url) {
        generatedVideos.value.push({
          url: event.video_url,
          mimeType: event.mime_type
        })
        addLine(t('admin.accounts.videoReceived', { count: generatedVideos.value.length }), 'text-purple-300')
      }
      break

    case 'status':
      if (event.text) {
        addLine(event.text, 'text-cyan-300')
      }
      break

    case 'test_complete':
      testMetrics.value = event.metrics || null
      if (event.success && supportsImageTest.value && generatedImages.value.length === 0) {
        status.value = 'error'
        errorMessage.value = t('admin.accounts.testImageNoOutput')
      } else if (event.success) {
        status.value = 'success'
      } else {
        status.value = 'error'
        errorMessage.value = event.error || t('admin.accounts.testFailed')
      }
      break

    case 'error':
      testMetrics.value = event.metrics || null
      status.value = 'error'
      errorMessage.value = event.code === 'image_no_output' ? t('admin.accounts.testImageNoOutput') : event.error || t('common.unknownError')
      break
  }
}

const copyOutput = () => {
  const text = [...outputLines.value.map(line => line.text), streamingContent.value, errorMessage.value].filter(Boolean).join('\n')
  copyToClipboard(text, t('admin.accounts.outputCopied'))
}
</script>

<style scoped>
.test-panel { display: grid; gap: 16px; grid-template-columns: minmax(0, 1fr); }
.test-identity, .test-result header { display: flex; align-items: center; gap: 10px; }
.test-identity strong { min-width: 0; font-size: 15px; font-weight: 500; }
.test-identity .ant-tag { margin: 0; }
.test-choices { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr)); gap: 12px; }
.test-choices .ant-select { width: 100%; }
.test-result { border-block-start: 1px solid var(--ikun-line); padding-top: 14px; display: grid; gap: 10px; }
.test-result header { justify-content: space-between; min-height: 24px; flex-wrap: wrap; }
.test-log { max-height: 44dvh; overflow: auto; padding: 14px 16px; border-radius: 8px; background: #101722; font: 13px/1.7 ui-monospace, monospace; white-space: pre-wrap; }
.test-metrics { display: grid; gap: 10px; padding: 12px 14px; border: 1px solid var(--ikun-line); border-radius: 9px; background: var(--ikun-panel); }
.test-metrics-title { color: var(--ikun-text); font-size: 13px; font-weight: 600; }
.test-metrics-grid { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.35fr); align-items: center; gap: 14px; }
.test-metrics-usage { display: grid; gap: 5px; min-width: 0; }
.test-metrics-label { color: var(--ikun-muted); font-size: 11px; }
.test-metrics-unavailable { color: var(--ikun-muted); font-size: 13px; }
.test-metrics-timing { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; margin: 0; }
.test-metrics-timing > div { display: grid; gap: 2px; min-width: 0; }
.test-metrics-timing dt { color: var(--ikun-muted); font-size: 11px; }
.test-metrics-timing dd { margin: 0; color: var(--ikun-text); font-size: 13px; font-variant-numeric: tabular-nums; white-space: nowrap; }
.test-result :deep(.ant-alert-message) { overflow-wrap: anywhere; }
.test-images { display: grid; gap: 8px; min-width: 0; }
.test-images h3 { margin: 0; font-size: 14px; font-weight: 600; color: var(--ikun-text); }
.test-image-grid { display: flex; flex-wrap: wrap; justify-content: center; gap: 10px; }
.test-image-grid, .test-image-pending { padding: 10px; border: 1px solid var(--ikun-line); border-radius: 8px; background: var(--ikun-panel); }
.test-image-item { min-width: 0; max-width: 100%; }
.test-image-item :deep(.ant-image) { display: block; max-width: 100%; overflow: hidden; border-radius: 6px; }
.test-image-item :deep(.ant-image-img) { display: block; width: auto; max-width: 100%; max-height: 340px; object-fit: contain; }
.test-image-pending { display: flex; align-items: center; justify-content: center; gap: 8px; min-height: 72px; color: var(--ikun-muted); }
.test-images :deep(.ant-alert-message) { overflow-wrap: anywhere; }
@media (max-width: 560px) {
  .test-metrics-grid { grid-template-columns: minmax(0, 1fr); }
  .test-metrics-timing { gap: 6px; }
}
</style>
