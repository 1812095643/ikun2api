<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import { formatDateTime } from '@/utils/format'
import type { AdminUser, AdminGroup, ApiKey } from '@/types'

import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'

const props = defineProps<{ show: boolean; user: AdminUser | null }>()
const emit = defineEmits(['close','changed'])
const { t } = useI18n()
const appStore = useAppStore()

const apiKeys = ref<ApiKey[]>([])
const allGroups = ref<AdminGroup[]>([])
const loading = ref(false)
let requestVersion = 0
const updatingKeyIds = ref(new Set<number>())
const changeGroup = async (key: ApiKey, newGroupId: number | null) => {

  if (loadingGroups.value || groupsFailed.value || updatingKeyIds.value.has(key.id)) return
  if (key.group_id === newGroupId || (!key.group_id && newGroupId === null)) return

  updatingKeyIds.value.add(key.id)
  try {
    const result = await adminAPI.apiKeys.updateApiKeyGroup(key.id, newGroupId)
    // Update local data
    emit('changed')
    const idx = apiKeys.value.findIndex((k) => k.id === key.id)
    if (idx !== -1) {
      apiKeys.value[idx] = result.api_key
    }
    if (result.auto_granted_group_access && result.granted_group_name) {
      appStore.showSuccess(t('admin.users.groupChangedWithGrant', { group: result.granted_group_name }))
    } else {
      appStore.showSuccess(t('admin.users.groupChangedSuccess'))
    }
  } catch (error: any) {
    appStore.showError(error?.message || t('admin.users.groupChangeFailed'))
  } finally {
    updatingKeyIds.value.delete(key.id)
  }
}


const page = ref(1)
const total = ref(0)
const failed = ref(false)
const groupsFailed = ref(false)
const loadingGroups = ref(false)
let groupVersion = 0
const options = computed(() => [
  { value: 0, label: t('admin.users.none'), group: null },
  ...allGroups.value.map(group => ({ value: group.id, label: `${group.name} · ${group.rate_multiplier}×`, group }))
])
async function load(next: number) {
  if (!props.user) return
  const version = ++requestVersion
  apiKeys.value = []
  page.value = next
  loading.value = true
  failed.value = false
  try {
    const result = await adminAPI.users.getUserApiKeys(props.user.id, next, 20)
    if (version !== requestVersion) return
    total.value = result.total
    apiKeys.value = result.items ?? []
  } catch (error) {
    if (version !== requestVersion) return
    failed.value = true
    console.error('Failed to load API keys:', error)
  } finally {
    if (version === requestVersion) loading.value = false
  }
}
async function loadGroups() {
  const version = ++groupVersion
  loadingGroups.value = true
  groupsFailed.value = false
  try {
    const groups = await adminAPI.groups.getAll()
    if (groupVersion !== version) return
    if (!Array.isArray(groups)) { groupsFailed.value = true; return }
    allGroups.value = groups
  } catch {
    if (groupVersion === version) groupsFailed.value = true
  } finally {
    if (groupVersion === version) loadingGroups.value = false
  }
}
watch([() => props.show, () => props.user?.id], ([open], _, onCleanup) => {
  onCleanup(() => { requestVersion++; groupVersion++ })
  if (!open || !props.user) return
  total.value = 0
  page.value = 1
  allGroups.value = []
  void load(1)
  void loadGroups()
}, { immediate:true })
</script>
<template>
  <BusinessDrawer :open="show" :title="`${t('admin.users.userApiKeys')} · ${user?.email ?? ''}`" :width="780" :busy="updatingKeyIds.size > 0" @close="emit('close')">
    <AntAlert v-if="groupsFailed" type="warning" :message="t('admin.users.failedToLoadGroups')"><template #action><AntButton @click="loadGroups">{{ t('common.refresh') }}</AntButton></template></AntAlert>
    <AntSpin v-if="loading" />
    <AntAlert v-else-if="failed" type="warning" :message="t('admin.users.failedToLoadApiKeys')"><template #action><AntButton @click="load(page)">{{ t('common.refresh') }}</AntButton></template></AntAlert>
    <AntEmpty v-else-if="!apiKeys.length" :description="t('admin.users.noApiKeys')" />
    <div v-for="key in apiKeys" :key="key.id" class="key-row">
      <div>{{ key.name }} <AntTag :color="key.status === 'active' ? 'green' : 'default'">{{ key.status === 'active' ? t('common.active') : key.status === 'inactive' ? t('admin.users.disabled') : key.status }}</AntTag> <small>#{{ key.id }} · ••••{{ key.key?.slice(-4) }}</small><small class="created">{{ t('admin.users.columns.created') }} {{ formatDateTime(key.created_at) }}</small></div>
      <AntSelect :title="key.group?.name" :aria-label="`${key.name} · ${t('admin.users.group')}`" :value="key.group_id || 0" :options="options" show-search option-filter-prop="label" :disabled="loadingGroups || groupsFailed || updatingKeyIds.has(key.id)" :loading="updatingKeyIds.has(key.id)" @change="id => changeGroup(key, Number(id) || null)">
        <template #option="{ group, label }"><GroupOptionItem v-if="group" :name="group.name" :platform="group.platform" :subscription-type="group.subscription_type" :rate-multiplier="group.rate_multiplier" :previous-rate-multiplier="group.previous_rate_multiplier" :rate-multiplier-changed-at="group.rate_multiplier_changed_at" :created-at="group.created_at" :peak-rate-enabled="group.peak_rate_enabled" :peak-start="group.peak_start" :peak-end="group.peak_end" :peak-rate-multiplier="group.peak_rate_multiplier" :description="group.description" :selected="key.group_id === group.id" /><span v-else>{{ label }}</span></template>
      </AntSelect>
    </div>
    <AntPagination v-if="total > 20" :current="page" :total="total" :page-size="20" :disabled="loading || !!updatingKeyIds.size" :show-size-changer="false" size="small" @change="load" />
  </BusinessDrawer>
</template>
<style scoped>
.key-row { display:grid; grid-template-columns:minmax(0,1fr) minmax(0,44%); align-items:center; gap:8px 14px; padding:16px 0; border-bottom:1px solid var(--ikun-line); overflow-wrap:anywhere; }
.key-row small { color:var(--ikun-muted); font-size:13px; }
.key-row .created { display:block; }
.ant-pagination { margin-top:18px; }
@media (max-width:550px) { .key-row { grid-template-columns:minmax(0,1fr); }  }
</style>
