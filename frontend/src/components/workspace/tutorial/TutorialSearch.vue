<script setup lang="ts">
import { computed, nextTick, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { useAppStore } from '@/stores/app'
import { useRouter } from 'vue-router'
import { useEventListener } from '@vueuse/core'
import { ArrowRightOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntModal from 'ant-design-vue/es/modal'
import { searchTutorial, type TutorialSearchResult } from '@/utils/tutorialSearch'

const router = useRouter()
const app = useAppStore()
const trigger = useTemplateRef<InstanceType<typeof AntButton>>('trigger')
const field = useTemplateRef<InstanceType<typeof AntInput>>('field')
const list = useTemplateRef<HTMLUListElement>('list')
const open = shallowRef(false)
const query = shallowRef('')
const selected = shallowRef(0)
const inputId = useId()
const resultListId = useId()
const results = computed(() => open.value ? searchTutorial(query.value, app.siteName, app.cachedPublicSettings?.checkin) : [])
const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ K' : 'Ctrl K'

function optionId(index: number) {
  return `${resultListId}-${index}`
}

function focusInput() {
  document.getElementById(inputId)?.focus({ preventScroll: true })
}

function show() {
  if (open.value) {
    focusInput()
    return
  }
  trigger.value?.$el.focus({ preventScroll: true })
  query.value = ''
  selected.value = 0
  open.value = true
}

function choose(item: TutorialSearchResult) {
  open.value = false
  void router.push(item.href)
}

function handleSearchKey(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229 || !results.value.length) return
  if (event.key === 'Enter') {
    event.preventDefault()
    choose(results.value[selected.value])
    return
  }
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    const length = results.value.length
    selected.value = (selected.value + (event.key === 'ArrowDown' ? 1 : length - 1)) % length
    document.getElementById(optionId(selected.value))?.scrollIntoView({ block: 'nearest' })
  }
}

watch(field, input => { if (input) focusInput() }, { flush: 'post' })
watch(query, async () => {
  selected.value = 0
  await nextTick()
  if (list.value) list.value.scrollTop = 0
}, { flush: 'sync' })

useEventListener(window, 'keydown', event => {
  if (event.defaultPrevented || event.isComposing || event.altKey || !(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'k') return
  event.preventDefault()
  show()
})
</script>

<template>
  <AntButton ref="trigger" class="tutorial-search-trigger" aria-label="搜索教程" aria-haspopup="dialog"
    aria-keyshortcuts="Control+K Meta+K" :aria-expanded="open" @click="show">
    <template #icon><SearchOutlined aria-hidden="true" /></template>
    <span>搜索教程</span>
    <kbd aria-hidden="true">{{ shortcut }}</kbd>
  </AntButton>
  <AntModal :open="open" :width="620" :footer="null" title="搜索教程" wrap-class-name="tutorial-search-dialog"
    destroy-on-close @cancel="open = false">
    <AntInput :id="inputId" ref="field" v-model:value="query" size="large" allow-clear autocomplete="off"
      placeholder="搜索章节、接口路径或错误码" role="combobox" aria-label="搜索教程"
      aria-autocomplete="list" :aria-controls="resultListId" :aria-expanded="true"
      :aria-activedescendant="results.length ? optionId(selected) : undefined" @keydown="handleSearchKey">
      <template #prefix><SearchOutlined aria-hidden="true" /></template>
    </AntInput>
    <div class="tutorial-search-results">
      <p v-if="results.length" class="tutorial-search-caption">{{ query.trim() ? '搜索结果' : '快速跳转' }}</p>
      <ul :id="resultListId" ref="list" class="tutorial-search-list" role="listbox" aria-label="教程搜索结果">
        <li v-for="(item, index) in results" :id="optionId(index)" :key="item.href" role="option"
          class="tutorial-search-option" :aria-selected="selected === index" @mouseenter="selected = index"
          @mousedown.prevent @click="choose(item)">
          <div class="tutorial-search-option-copy">
            <span class="tutorial-search-path">{{ item.category }}<template v-if="item.article"> / {{ item.article }}</template></span>
            <strong class="tutorial-search-title">{{ item.title }}</strong>
            <span v-if="item.excerpt" class="tutorial-search-excerpt">{{ item.excerpt }}</span>
          </div>
          <ArrowRightOutlined class="tutorial-search-arrow" aria-hidden="true" />
        </li>
      </ul>
      <AntEmpty v-if="!results.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="没有匹配的教程，试试接口路径或错误码。" />
    </div>
    <footer class="tutorial-search-hints" aria-hidden="true"><span><kbd>↑</kbd> <kbd>↓</kbd> 选择</span><span><kbd>↵</kbd> 打开</span><span><kbd>Esc</kbd> 关闭</span></footer>
  </AntModal>
</template>

<style scoped>
:global(.tutorial-search-dialog .ant-modal) { max-width: calc(100vw - 24px); }
.tutorial-search-results { margin-block-start: 12px; }
.tutorial-search-caption { margin: 0 0 5px; color: var(--ikun-muted); font-size: 12px; }
.tutorial-search-list { max-height: min(46dvh, 400px); margin: 0; padding: 0; overflow-y: auto; overscroll-behavior: contain; }
.tutorial-search-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 10px;
  border-radius: 6px;
  cursor: pointer;
}
.tutorial-search-option[aria-selected='true'] { background: var(--ikun-nav-hover); }
.tutorial-search-option-copy { display: grid; min-width: 0; gap: 2px; }
.tutorial-search-path, .tutorial-search-excerpt { overflow: hidden; color: var(--ikun-muted); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.tutorial-search-title { overflow-wrap: anywhere; font-size: 14px; font-weight: 600; }
.tutorial-search-arrow { flex: none; color: var(--ikun-accent); opacity: 0; }
.tutorial-search-option[aria-selected='true'] .tutorial-search-arrow { opacity: 1; }
.tutorial-search-hints { display: flex; flex-wrap: wrap; gap: 8px 16px; padding-block-start: 10px; border-block-start: 1px solid var(--ikun-line); margin-block-start: 8px; color: var(--ikun-muted); font-size: 12px; }
.tutorial-search-hints kbd { font-family: inherit; }
@media (max-width: 600px) { .tutorial-search-hints { display: none; } }
</style>
