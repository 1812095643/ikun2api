<script setup lang="ts">
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntSelect from 'ant-design-vue/es/select'
import { adminAPI } from '@/api/admin'
import type { SimpleUser } from '@/api/admin/usage'

const props = defineProps<{ modelValue: number[]; inputId?: string; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [ids: number[]] }>()
const { t } = useI18n()
const tr = (key: string, params: Record<string, number> = {}) => t('admin.settings.openaiFastPolicy.' + key, params)
const search = shallowRef('')
const loading = shallowRef(false)
const results = shallowRef<SimpleUser[]>([])
const selectedUsers = shallowRef<Record<number, SimpleUser>>({})
let timer: ReturnType<typeof setTimeout> | undefined
let revision = 0

function normalizeIds(ids: unknown[]) {
  return [...new Set(ids.filter((id): id is number => typeof id === 'number' && Number.isSafeInteger(id) && id > 0))]
}

const selectedIds = computed(() => normalizeIds(props.modelValue))
const options = computed(() => {
  const selected = new Set(selectedIds.value)
  const candidates = results.value.filter(user => !selected.has(user.id)).sort((a, b) => Number(a.deleted) - Number(b.deleted))
  return [
    ...selectedIds.value.map(id => ({ value: id, label: userLabel(id, selectedUsers.value[id]) })),
    ...candidates.map(user => ({ value: user.id, label: userLabel(user.id, user) })),
  ]
})

function userLabel(id: number, user?: SimpleUser) {
  if (!user?.email) return tr('userIdFallback', { id })
  return [user.email, '#' + id, user.deleted ? tr('userDeleted') : ''].filter(Boolean).join(' · ')
}

function startSearch(value: string) {
  if (value === search.value) return
  search.value = value
  clearTimeout(timer)
  const requestId = ++revision
  const term = value.trim()
  results.value = []
  loading.value = Boolean(term)
  if (!term) return
  timer = setTimeout(async () => {
    try {
      const users = await adminAPI.usage.searchUsers(term)
      if (requestId === revision) results.value = users ?? []
    } catch {
      if (requestId === revision) results.value = []
    } finally {
      if (requestId === revision) loading.value = false
    }
  }, 300)
}

function changeSelection(value: unknown) {
  if (!Array.isArray(value)) return
  const ids = normalizeIds(value)
  const users = { ...selectedUsers.value }
  for (const user of results.value) {
    if (ids.includes(user.id)) users[user.id] = user
  }
  selectedUsers.value = users
  emit('update:modelValue', ids)
  startSearch('')
}

watch(selectedIds, async (ids, _, onCleanup) => {
  const missing = ids.filter(id => !selectedUsers.value[id])
  if (!missing.length) return
  let active = true
  onCleanup(() => { active = false })
  // 依次回填已保存的选择；找不到用户时仍保留编号，避免保存时误删。
  for (let start = 0; start < missing.length && active; start += 6) {
    const users = await Promise.all(missing.slice(start, start + 6).map(async id => {
      try {
        const user = await adminAPI.users.getById(id, true)
        return { id: user.id, email: user.email, deleted: Boolean(user.deleted_at) }
      } catch {
        return null
      }
    }))
    if (!active) return
    const next = { ...selectedUsers.value }
    for (const user of users) if (user && props.modelValue.includes(user.id)) next[user.id] = user
    selectedUsers.value = next
  }
}, { immediate: true })

onScopeDispose(() => { clearTimeout(timer); revision++ })
</script>

<template>
  <AntSelect :id="inputId" :value="selectedIds" :options="options" :search-value="search" :disabled="disabled"
    :loading="loading" :filter-option="false" option-label-prop="label" mode="multiple" show-search class="policy-user-select"
    :placeholder="tr('userSearchPlaceholder')" :aria-label="inputId ? undefined : tr('userSearchPlaceholder')"
    @search="startSearch" @change="changeSelection">
    <template #notFoundContent>
      {{ loading ? t('common.loading') : tr(search.trim() ? 'userSearchEmpty' : 'userSearchPlaceholder') }}
    </template>
  </AntSelect>
</template>

<style scoped>
.policy-user-select { width: 100%; }
.policy-user-select :deep(.ant-select-selection-item) { max-width: 100%; }
.policy-user-select :deep(.ant-select-selection-item-content) { overflow-wrap: anywhere; }
</style>
