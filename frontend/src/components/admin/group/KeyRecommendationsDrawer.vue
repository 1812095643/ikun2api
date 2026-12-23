<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDownOutlined, ArrowUpOutlined, CloseOutlined, DeleteOutlined, PlusOutlined, SaveOutlined } from '@ant-design/icons-vue'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput, { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntModal from 'ant-design-vue/es/modal'
import AntSelect from 'ant-design-vue/es/select'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import AntSwitch from 'ant-design-vue/es/switch'
import { adminAPI } from '@/api/admin'
import type { KeyGroupRecommendation } from '@/api/groups'
import type { AdminGroup } from '@/types'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import KeyRecommendationTag from '@/components/keys/KeyRecommendationTag.vue'
import { platformLabel } from '@/utils/platformColors'
import { useAppStore } from '@/stores/app'

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.groups.keyPicks.' + key)
const app = useAppStore()
const items = ref<KeyGroupRecommendation[]>([])
const groups = shallowRef(new Map<number, AdminGroup>())
const loading = shallowRef(true)
const loadFailed = shallowRef(false)
const saving = shallowRef(false)
const confirmClose = shallowRef(false)
const index = shallowRef(0)
const current = computed(() => items.value[index.value])
const showIssues = shallowRef(false)
let snapshot = '[]'

async function load() {
  loading.value = true
  loadFailed.value = false
  try {
    const [tags, options] = await Promise.all([
      adminAPI.groups.getKeyRecommendations(),
      adminAPI.groups.getAllIncludingInactive(),
    ])
    groups.value = new Map(options.map(group => [group.id, group]))
    items.value = tags
    snapshot = JSON.stringify(tags)
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}
onMounted(load)

const options = computed(() => [...groups.value.values()]
  .filter(group => group.status === 'active' && !current.value?.group_ids.includes(group.id))
  .map(group => ({ value: group.id, label: `${group.name} · ${platformLabel(group.platform)} · #${group.id}` })))
const targets = computed(() => current.value?.group_ids.map(id => ({ id, group: groups.value.get(id) })) ?? [])
const preview = computed(() => items.value.flatMap((tag, i) => tag.enabled && tag.label.trim() &&
  tag.group_ids.some(id => groups.value.get(id)?.status === 'active') ? [{ tag, i }] : []))
const errors = computed(() => {
  const names = items.value.map(item => item.label.trim().toLowerCase())
  return items.value.map((item, i) => {
    if (!names[i] || names.indexOf(names[i]) !== i) return 'repeated'
    if (!item.group_ids.length || item.group_ids.some(id => !groups.value.has(id))) return 'missing'
    return ''
  })
})
const dirty = computed(() => JSON.stringify(items.value) !== snapshot)

function add() {
  if (items.value.length >= 20) return
  items.value.push({ label: '', description: '', color: '', enabled: true, group_ids: [] })
  index.value = items.value.length - 1
}
function remove() {
  items.value.splice(index.value, 1)
  index.value = Math.max(0, Math.min(index.value, items.value.length - 1))
}
function move<T>(rows: T[], from: number, to: number) {
  if (to < 0 || to >= rows.length) return
  rows.splice(to, 0, rows.splice(from, 1)[0])
  if (rows === items.value) index.value = to
}
function addGroup(id: number) {
  const ids = current.value.group_ids
  if (groups.value.get(id)?.status === 'active' && ids.length < 32 && !ids.includes(id)) ids.push(id)
}
function close() {
  if (saving.value) return
  if (dirty.value) confirmClose.value = true
  else emit('close')
}
async function save() {
  if (loading.value || loadFailed.value || saving.value || !dirty.value) return
  showIssues.value = true
  const invalid = errors.value.findIndex(Boolean)
  if (invalid >= 0) {
    index.value = invalid
    return
  }
  saving.value = true
  try {
    await adminAPI.groups.updateKeyRecommendations(items.value.map(item => ({
      ...item, label: item.label.trim(), description: item.description.trim(), group_ids: [...item.group_ids],
    })))
    app.showSuccess(tr('saved'))
    emit('close')
  } catch (error) {
    app.showError(error instanceof Error ? error.message : tr('saveError'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <AntDrawer open root-class-name="group-editor-drawer keys-drawer" width="min(100%, 790px)" :title="tr('title')"
    :body-style="{ padding: '16px 20px' }" :footer-style="{ padding: '12px 20px' }"
    :closable="!saving" :keyboard="!saving && !confirmClose" :mask-closable="false" @close="close">
    <AntSkeleton v-if="loading" active :paragraph="{ rows: 6 }" />
    <AntEmpty v-else-if="loadFailed" :description="tr('loadError')">
      <AntButton @click="load">{{ t('common.refresh') }}</AntButton>
    </AntEmpty>
    <div v-else class="tag-settings" :inert="saving || undefined">
      <p class="tag-intro">{{ tr('intro') }}</p>
      <AntEmpty v-if="!items.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="tr('empty')">
        <AntButton type="primary" @click="add"><PlusOutlined />{{ tr('add') }}</AntButton>
      </AntEmpty>
      <div v-else-if="current" class="tag-grid">
        <div class="tag-sidebar">
          <div class="tag-list">
            <button v-for="(item, i) in items" :key="i" type="button" class="tag-row" :class="{ invalid: showIssues && errors[i] }"
              :aria-pressed="i === index" @click="index = i">
              <i :style="{ backgroundColor: item.color || 'var(--ikun-accent)' }"></i>
              <span>{{ item.label || tr('unnamed') }}</span>
              <small>{{ item.enabled ? item.group_ids.length : tr('disabled') }}</small>
            </button>
          </div>
          <AntButton block type="dashed" :disabled="items.length >= 20" :title="tr('limit')" @click="add"><PlusOutlined />{{ tr('add') }}</AntButton>
        </div>
        <div :key="index" class="tag-editor">
          <header>
            <label>{{ tr('enabled') }} <AntSwitch v-model:checked="current.enabled" size="small" :aria-label="tr('enabled')" /></label>
            <AntButton type="text" size="small" :title="tr('up')" :aria-label="tr('up')" :disabled="!index" @click="move(items, index, index - 1)"><ArrowUpOutlined /></AntButton>
            <AntButton type="text" size="small" :title="tr('down')" :aria-label="tr('down')" :disabled="index === items.length - 1" @click="move(items, index, index + 1)"><ArrowDownOutlined /></AntButton>
            <AntButton type="text" size="small" danger :title="tr('remove')" :aria-label="tr('remove')" @click="remove"><DeleteOutlined /></AntButton>
          </header>
          <div class="tag-fields">
            <div>
              <label for="key-tag-label">{{ tr('label') }}</label>
              <AntInput id="key-tag-label" v-model:value="current.label" :maxlength="24" :placeholder="tr('placeholder')" />
              <p v-if="showIssues && errors[index] === 'repeated'" role="alert">{{ tr('repeated') }}</p>
            </div>
            <div>
              <label for="key-tag-color">{{ tr('color') }}</label>
              <div class="tag-color">
                <input id="key-tag-color" type="color" :value="current.color || '#1677ff'"
                  @input="current.color = ($event.target as HTMLInputElement).value" />
                <AntButton type="link" size="small" :disabled="!current.color" @click="current.color = ''">{{ tr('reset') }}</AntButton>
              </div>
            </div>
          </div>
          <label for="key-tag-description">{{ tr('description') }}</label>
          <AntTextarea id="key-tag-description" v-model:value="current.description" :maxlength="200" :rows="3" :placeholder="tr('hint')" />
          <label for="key-tag-groups">{{ tr('groups') }} <small>{{ targets.length }} / 32</small></label>
          <AntSelect id="key-tag-groups" :value="[]" :options="options" show-search option-filter-prop="label"
            :disabled="targets.length >= 32" :placeholder="tr('select')" :aria-label="tr('groups')" @select="addGroup(Number($event))" />
          <p v-if="showIssues && errors[index] === 'missing'" role="alert">{{ tr('missing') }}</p>
          <ol>
            <li v-for="({ group, id }, i) in targets" :key="id">
              <small>{{ i + 1 }}</small>
              <PlatformBrandIcon v-if="group" :platform="group.platform" :size="17" />
              <span class="target-name">{{ group?.name || '#' + id }}</span>
              <small v-if="!group || group.status !== 'active'" class="missing">{{ tr(group ? 'disabled' : 'deleted') }}</small>
              <small v-else-if="!i" class="primary">{{ tr('first') }}</small>
              <AntButton type="text" size="small" :disabled="i === 0" :aria-label="tr('up')" @click="move(current.group_ids, i, i - 1)"><ArrowUpOutlined /></AntButton>
              <AntButton type="text" size="small" :disabled="i === targets.length - 1" :aria-label="tr('down')" @click="move(current.group_ids, i, i + 1)"><ArrowDownOutlined /></AntButton>
              <AntButton type="text" size="small" :aria-label="tr('removeGroup')" @click="current.group_ids.splice(i, 1)"><CloseOutlined /></AntButton>
            </li>
          </ol>
        </div>
      </div>
      <div v-if="preview.length" class="tag-preview">
        <h4>{{ tr('preview') }}</h4>
        <KeyRecommendationTag v-for="{ tag, i } in preview" :key="i" :tag="tag" :active="index === i" @click="index = i" />
        <p v-if="current?.description && preview.some(item => item.i === index)">{{ current.description }}</p>
      </div>
    </div>
    <template #footer>
      <div class="tag-footer">
        <AntButton :disabled="saving" @click="close">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :disabled="loading || loadFailed || !dirty" :loading="saving" @click="save">
          <template #icon><SaveOutlined /></template>
          {{ tr('save') }}
        </AntButton>
      </div>
    </template>
    <AntModal v-model:open="confirmClose" :title="tr('discard')" :ok-text="t('common.confirm')" :cancel-text="t('common.cancel')"
      @ok="emit('close')" />
  </AntDrawer>
</template>

<style scoped>
.tag-settings { color: var(--ikun-text); font-size: 13px; font-family: var(--ikun-font-ui); }
.tag-intro { margin: 0 0 16px; line-height: 1.7; color: var(--ikun-muted); }
.tag-grid { display: grid; grid-template-columns: minmax(155px, 28%) minmax(0, 1fr); gap: 20px; }
.tag-sidebar { min-width: 0; border-right: 1px solid var(--ikun-line); padding-right: 16px; }
.tag-list { display: grid; gap: 4px; max-height: 50vh; overflow-y: auto; margin-bottom: 10px; scrollbar-width: thin; }
.tag-row, header, .tag-editor header label, .tag-color, li, .tag-preview, .tag-footer { display: flex; align-items: center; gap: 8px; }
.tag-row { min-width: 0; text-align: left; padding: 10px; border-radius: 6px; overflow-wrap: anywhere; }
.tag-row:hover { background: var(--ikun-nav-hover); }
.tag-row[aria-pressed="true"] { color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 8%, var(--ikun-panel)); font-weight: 500; }
.tag-row i { width: 8px; height: 8px; flex: none; border-radius: 50%; box-shadow: 0 0 0 1px var(--ikun-line); }
small { color: var(--ikun-muted); font-weight: 400; white-space: nowrap; font-size: 12px; }
.tag-row span, header label, .target-name { flex: 1; overflow-wrap: anywhere; }
.tag-editor { min-width: 0; }
.tag-editor label { display: block; margin: 15px 0 6px; }
.tag-editor header label { margin: 0; }
.tag-fields { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 14px; }
.tag-color input { width: 34px; height: 32px; border: 1px solid var(--ikun-line); border-radius: 6px; background: var(--ikun-panel); padding: 3px; cursor: pointer; }
.tag-editor :deep(.ant-select) { width: 100%; }
.tag-editor :deep(.ant-btn-sm) { padding: 0 4px; font-size: 12px; }
.tag-editor header :deep(.ant-btn), .tag-editor li :deep(.ant-btn) { width: 26px; flex: none; }
ol { padding: 0; margin: 10px 0 0; max-height: 260px; overflow-y: auto; scrollbar-width: thin; }
li { padding: 7px 0; gap: 6px; }
li + li { border-top: 1px solid var(--ikun-line); }
li > small:first-child { width: 18px; text-align: center; }
.primary { color: var(--ikun-accent); }
.tag-row.invalid, [role="alert"], .missing { color: #e0524c; }
[role="alert"] { margin: 4px 0 0; font-size: 12px; }
.tag-preview { margin-top: 20px; padding: 16px 0 0; border-top: 1px solid var(--ikun-line); flex-wrap: wrap; }
.tag-preview h4 { width: 100%; margin: 0 0 2px; font-weight: 500; }
.tag-preview p { width: 100%; color: var(--ikun-muted); margin: 0; font-size: 12px; line-height: 1.7; white-space: pre-line; overflow-wrap: anywhere; }
.tag-footer { justify-content: flex-end; }
@media (max-width: 620px) {
  .tag-grid { display: block; }
  .tag-sidebar { padding: 0 0 12px; border: 0; }
  .tag-list { display: flex; overflow: auto; }
  .tag-row { flex: none; max-width: 90%; }
  .tag-fields { gap: 8px; }
}
</style>
