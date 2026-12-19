<script setup lang="ts">
import { ref, watch, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { AdminUser, AdminGroup } from '@/types'

import AntSelect from 'ant-design-vue/es/select'
import AntAlert from 'ant-design-vue/es/alert'
import AntSpin from 'ant-design-vue/es/spin'
import AntButton from 'ant-design-vue/es/button'
import type { ApiKey } from '@/types'

interface Props {
  show: boolean
  user: AdminUser | null
  oldGroup: { id: number; name: string } | null
  allGroups: AdminGroup[]
}

const props = defineProps<Props>()
const emit = defineEmits(['close', 'success', 'busy', 'ready'])
const { t } = useI18n()
const appStore = useAppStore()

const selectedGroupId = ref<number>()
const submitting = ref(false)

// 可选的专属标准分组（排除当前 oldGroup）
const availableGroups = computed(() => {
  if (!props.oldGroup) return []
  return props.allGroups.filter(
    g => g.status === 'active' && g.is_exclusive && g.subscription_type === 'standard' && g.id !== props.oldGroup!.id
  )
})

const affected = ref<Pick<ApiKey, 'id' | 'name'>[]>([])
const loading = ref(false)
const failed = ref(false)
let request = 0
async function preview() {
  const version = ++request
  const userId = props.user?.id
  const groupId = props.oldGroup?.id
  if (!userId || !groupId) return
  loading.value = true
  failed.value = false
  affected.value = []
  try {
    let page = 1
    let pages = 1
    do {
      const result = await adminAPI.users.getUserApiKeys(userId, page, 100)
      if (version !== request) return
      affected.value.push(...result.items.filter(key => key.group_id === groupId).map(({ id, name }) => ({ id, name })))
      pages = result.pages
      page++
    } while (page <= pages)
  } catch {
    if (version === request) failed.value = true
  } finally {
    if (version === request) loading.value = false
  }
}
watch([() => props.show, () => props.user?.id, () => props.oldGroup?.id], ([open], _, cleanup) => {
  cleanup(() => { request++ })
  selectedGroupId.value = undefined
  if (open) void preview()
}, { immediate:true })
watch([selectedGroupId, loading, failed], () => {
  emit('ready', !!selectedGroupId.value && !loading.value && !failed.value)
})
const handleReplace = async () => {
  if (failed.value || loading.value || submitting.value || !props.user || !props.oldGroup || !selectedGroupId.value) return
  submitting.value = true
  emit('busy', true)

  try {
    const result = await adminAPI.users.replaceGroup(props.user.id, props.oldGroup.id, selectedGroupId.value)
    appStore.showSuccess(t('admin.users.replaceGroupSuccess', { count: result.migrated_keys }))
    emit('success')
    emit('close')
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
    console.error('Failed to replace group:', error)
  } finally {
    submitting.value = false
    emit('busy', false)
  }
}
</script>
<template>
  <form id="replace-user-group" class="replace" @submit.prevent="handleReplace">
    <h3>{{ t('admin.users.replaceGroupTitle') }} · {{ oldGroup?.name }}</h3>
    <AntSelect v-if="availableGroups.length" v-model:value="selectedGroupId" show-search option-filter-prop="label" :placeholder="t('admin.users.selectNewGroup')" :options="availableGroups.map(g => ({ value:g.id, label:g.name }))" />
    <AntAlert v-else type="info" :message="t('admin.users.noOtherGroups')" />
    <AntAlert type="warning" :message="t('admin.users.replaceGroupHint', { old: oldGroup?.name })" />
    <AntSpin v-if="loading" />
    <AntAlert v-else-if="failed" type="warning" :message="t('admin.users.failedToLoadApiKeys')"><template #action><AntButton @click="preview">{{ t('common.refresh') }}</AntButton></template></AntAlert>
    <template v-else><div>{{ t('admin.users.migratingKeys', { count: affected.length }) }}</div><div v-for="key in affected" :key="key.id">#{{ key.id }} · {{ key.name }}</div></template>
  </form>
</template>
<style scoped>.replace { display:grid; gap:14px; overflow-wrap:anywhere; grid-template-columns:minmax(0,1fr); }</style>
