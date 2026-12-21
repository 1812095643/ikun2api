<script setup lang="ts">
import { computed, onScopeDispose, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { watchDebounced } from '@vueuse/core'
import AntSelect from 'ant-design-vue/es/select'
import { affiliatesAPI as api, type SimpleUser } from '@/api/admin/affiliates'

const props = defineProps<{ users: SimpleUser[]; enabled: boolean; disabled: boolean }>()
const all = defineModel<boolean>('all', { required: true })
const ids = defineModel<number[]>('ids', { required: true })
const { t } = useI18n()
const tr = (key: string) => t('admin.affiliates.campaign.' + key)
const scopes = computed(() => [
  { value: 'all', label: tr('allInviters') },
  { value: 'selected', label: tr('selectedInviters') },
])
const keyword = ref('')
const searching = ref(false)
const failed = ref(false)
const candidates = ref<SimpleUser[]>([])
const known = new Map(props.users.map(user => [user.id, user]))
const options = computed(() => {
  const selected = new Set(ids.value)
  const users = new Set([...ids.value, ...candidates.value.map(user => user.id)])
  return Array.from(users, value => {
    const user = known.get(value)
    const name = [user?.username, user?.email].filter(Boolean).join(' · ')
    return { value, label: name || '#' + value, disabled: selected.size >= 100 && !selected.has(value) }
  })
})

function matchesSearch(input: string, option?: { value?: unknown }) {
  return !input.trim() || candidates.value.some(user => user.id === option?.value)
}

let revision = 0
watch(keyword, () => {
  revision++
  failed.value = false
  searching.value = !!keyword.value.trim()
  candidates.value = []
}, { flush: 'sync' })
watchDebounced(keyword, async value => {
  const query = value.trim()
  if (!query) return
  const current = revision
  try {
    const results = await api.lookupUsers(query)
    if (current !== revision) return
    for (const user of results) known.set(user.id, user)
    candidates.value = results
  } catch {
    if (current === revision) failed.value = true
  } finally {
    if (current === revision) searching.value = false
  }
}, { debounce: 240 })
onScopeDispose(() => { revision++ })
</script>

<template>
  <label for="first-recharge-scope">{{ tr('inviterScope') }}</label>
  <AntSelect id="first-recharge-scope" :value="all ? 'all' : 'selected'" :options="scopes"
    :disabled="disabled" @update:value="all = $event === 'all'" />
  <AntSelect v-if="!all" id="first-recharge-inviters" v-model:value="ids" mode="multiple" show-search
    :filter-option="matchesSearch" :options="options" :loading="searching" :disabled="disabled"
    :aria-label="tr('selectedInviters')" :placeholder="tr('findInviters')" :max-tag-text-length="34"
    :not-found-content="searching ? t('common.loading') : keyword.trim() ? tr('noInviters') : tr('findInviters')"
    @search="keyword = $event" @blur="keyword = ''" />
  <p v-if="!all && failed" role="alert">{{ tr('searchRetry') }}</p>
  <p v-else-if="!all && enabled && !ids.length" role="alert">{{ tr('requiredInviters') }}</p>
  <p v-else-if="!all && ids.length >= 100" role="status">{{ tr('inviterLimit') }}</p>
  <p>{{ tr(all ? 'allInvitersHint' : 'inviterHint') }}</p>
</template>

<style scoped>
.ant-select { width: 100%; min-width: 0; }
p { margin: 0; font-size: 13px; color: var(--ikun-muted); }
p[role="alert"] { color: var(--ant-color-error, #d4380d); }
</style>
