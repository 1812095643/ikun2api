<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { SearchOutlined } from '@ant-design/icons-vue'
import AntSelect from 'ant-design-vue/es/select'
import { addPinyinSearchText, normalizeSettingsSearchText, rankSettingsSearch, type SettingsSearchDocument } from './settingsSearch'

const props = defineProps<{ getDocuments: () => SettingsSearchDocument[]; inputId?: string }>()
const emit = defineEmits<{ select: [result: SettingsSearchDocument] }>()
const { t } = useI18n()
const query = ref('')
const open = ref(false)
const documents = shallowRef<SettingsSearchDocument[]>([])
const dictionary = shallowRef<typeof import('pinyin-pro')['pinyin']>()
const select = ref<{ blur: () => void }>()
const inputId = computed(() => props.inputId || 'settings-search-input')
const pinyinCache = new Map<string, string>()
let dictionaryLoad: Promise<unknown> | undefined
const hasLatinQuery = (value: string) => /[a-z]{2}/.test(normalizeSettingsSearchText(value).replace(/ /g, ''))

function transliterate(value: string): string {
  const cached = pinyinCache.get(value)
  if (cached !== undefined) return cached
  const converted = addPinyinSearchText(value, phrase => dictionary.value?.(phrase, { toneType: 'none' }) ?? '')
  pinyinCache.set(value, converted)
  return converted
}

const results = computed(() => {
  const pinyin = dictionary.value && hasLatinQuery(query.value)
  return rankSettingsSearch(documents.value, query.value, pinyin ? transliterate : undefined)
})
const options = computed(() => results.value.map(({ element: _element, ...result }, value) => ({ ...result, value })))

function updateQuery(value: string) {
  query.value = value
  if (!documents.value.length && value.trim()) documents.value = props.getDocuments()
  if (!dictionaryLoad && hasLatinQuery(value)) {
    dictionaryLoad = import('pinyin-pro').then(module => { dictionary.value = module.pinyin })
      .catch(() => { dictionaryLoad = undefined })
  }
}

function onOpen(value: boolean) {
  open.value = value
  if (value) {
    pinyinCache.clear()
    documents.value = props.getDocuments()
  } else {
    query.value = ''
  }
}

function selectResult(value: unknown) {
  const result = typeof value === 'number' ? results.value[value] : undefined
  if (!result) return
  select.value?.blur()
  onOpen(false)
  emit('select', result)
}
</script>

<template>
  <div class="settings-search" @keydown.enter.prevent>
    <label :for="inputId" class="sr-only">{{ t('admin.settings.workspace.search') }}</label>
    <AntSelect ref="select" :id="inputId" class="w-full" :value="[]" :search-value="query" :open="open" show-search
      :filter-option="false" :options="options" :placeholder="t('admin.settings.workspace.search')"
      :aria-label="t('admin.settings.workspace.search')" :not-found-content="t(query.trim() ? 'admin.settings.workspace.noResults' : 'admin.settings.workspace.searchHint')"
      :dropdown-match-select-width="false" popup-class-name="settings-search-popup" placement="bottomRight"
      :virtual="false" :list-height="336" @dropdown-visible-change="onOpen" @search="updateQuery" @select="selectResult">
      <template #suffixIcon><SearchOutlined aria-hidden="true" /></template>
      <template #option="option">
        <div class="settings-search-result">
          <span>{{ option.label }}</span>
          <small>{{ option.path }}</small>
          <p v-if="option.description" :title="option.description">{{ option.description }}</p>
        </div>
      </template>
    </AntSelect>
  </div>
</template>
