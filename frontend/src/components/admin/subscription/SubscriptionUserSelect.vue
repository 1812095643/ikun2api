<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import adminAPI from '@/api/admin'

interface UserOption { value: number; label: string }
const props = defineProps<{ value?: number; includeDeleted?: boolean; disabled?: boolean; inputId?: string }>()
const emit = defineEmits<{ 'update:value': [value?: number] }>()
const { t } = useI18n()
const search = shallowRef('')
const searching = shallowRef(false)
const failed = shallowRef(false)
const results = shallowRef<UserOption[]>([])
const selected = shallowRef<UserOption>()
let generation = 0

function option(user: { id: number; email: string; username?: string; deleted?: boolean }): UserOption {
  const id = '#' + user.id
  return { value: user.id, label: [user.email || user.username, id, user.deleted ? t('admin.subscriptions.workspace.deletedUser') : ''].filter(Boolean).join(' · ') }
}

const options = computed(() => {
  const value = props.value
  if (!value || results.value.some(item => item.value === value)) return results.value
  const current = selected.value?.value === value ? selected.value : { value, label: '#' + value }
  return [current, ...results.value]
})

watch(() => props.value, async (id, _, onCleanup) => {
  if (!id || selected.value?.value === id) return
  let current = true
  onCleanup(() => { current = false })
  try {
    const user = await adminAPI.users.getById(id, props.includeDeleted)
    if (current) selected.value = option({ ...user, deleted: !!user.deleted_at })
  } catch {
    // 用户可能已经注销，保留编号以便继续查历史记录。
  }
}, { immediate: true })

function startSearch(value: string) {
  if (search.value === value) return
  generation++
  results.value = []
  failed.value = false
  searching.value = Boolean(value.trim())
  search.value = value
}

watchDebounced(search, async (value, _, onCleanup) => {
  const term = value.trim()
  if (!term) return
  const token = generation
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    let users
    if (/^\d+$/.test(term)) {
      const id = Number(term)
      if (!Number.isSafeInteger(id) || id <= 0) return
      const user = await adminAPI.users.getById(id, props.includeDeleted)
      users = props.includeDeleted || user.status === 'active' ? [{ ...user, deleted: !!user.deleted_at }] : []
    } else {
      users = props.includeDeleted
        ? await adminAPI.usage.searchUsers(term)
        : (await adminAPI.users.list(1, 20, { search: term, status: 'active', include_subscriptions: false }, { signal: controller.signal })).items
    }
    if (token === generation) results.value = users.map(option)
  } catch (error) {
    if (token === generation) failed.value = (error as { status?: number })?.status !== 404
  } finally {
    if (token === generation) searching.value = false
  }
}, { debounce: 260 })

function select(value: unknown) {
  const id = typeof value === 'number' ? value : undefined
  selected.value = options.value.find(item => item.value === id)
  emit('update:value', id)
  startSearch('')
}
</script>

<template>
  <AntSelect
    :id="inputId" class="subscription-user-select" :value="value" :disabled="disabled"
    :search-value="search" :options="options" :filter-option="false" :loading="searching"
    :placeholder="t('admin.subscriptions.workspace.searchUser')" :aria-label="t('admin.subscriptions.workspace.searchUser')"
    show-search allow-clear option-label-prop="label" @search="startSearch" @change="select"
  >
    <template #notFoundContent>
      <AntSpin v-if="searching" size="small" />
      <span v-else-if="failed">{{ t('admin.subscriptions.workspace.usersUnavailable') }}</span>
      <span v-else>{{ t(search.trim() ? 'common.noOptionsFound' : 'admin.subscriptions.workspace.searchUser') }}</span>
    </template>
  </AntSelect>
</template>
