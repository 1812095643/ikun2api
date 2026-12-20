<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntTable, { type ColumnsType } from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import adminAPI from '@/api/admin'
import { universalError, subscriptionTime } from '@/api/universalSubscriptions'
import type { UserSubscription } from '@/types'
import SubscriptionUserSelect from './SubscriptionUserSelect.vue'

const props = defineProps<{ userId?: number }>()
const emit = defineEmits<{ user: [id?: number] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.subscriptions.workspace.' + key)
const pageSize = 30
const page = shallowRef(1)
const total = shallowRef(0)
const rows = shallowRef<UserSubscription[]>([])
const loading = shallowRef(false)
const error = shallowRef('')
let generation = 0

const columns = computed<ColumnsType<UserSubscription>>(() => [
  { key: 'id', dataIndex: 'id', title: 'ID', width: 80 },
  { key: 'user', title: t('admin.subscriptions.columns.user'), width: 220 },
  { key: 'group', title: t('admin.subscriptions.columns.group'), width: 185 },
  { key: 'status', title: tr('originalStatus'), width: 108 },
  { key: 'expires_at', title: tr('originalExpiry'), width: 165 },
])

async function refresh() {
  const token = ++generation
  loading.value = true
  error.value = ''
  try {
    const data = await adminAPI.subscriptions.list(page.value, pageSize, { user_id: props.userId })
    if (token !== generation) return
    rows.value = data.items ?? []
    total.value = data.total
  } catch (err) {
    if (token === generation) error.value = universalError(err, tr('archiveUnavailable'))
  } finally {
    if (token === generation) loading.value = false
  }
}

function changePage(value: number) {
  page.value = value
  void refresh()
}
watch(() => props.userId, () => changePage(1), { immediate: true })
</script>

<template>
  <div>
    <header class="subscription-toolbar">
      <div class="subscription-filters">
        <SubscriptionUserSelect :value="userId" include-deleted @update:value="emit('user', $event)" />
        <AntTag>{{ tr('readOnly') }}</AntTag>
      </div>
      <div class="subscription-toolbar-actions">
        <AntButton :loading="loading" @click="refresh"><template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}</AntButton>
      </div>
    </header>
    <AntAlert v-if="error" type="error" class="subscription-list-alert" show-icon :message="error" />
    <AntTable :columns="columns" :data-source="error ? [] : rows" row-key="id" size="small" :scroll="{ x: 758 }" :loading="loading" :pagination="false">
      <template #emptyText><AntEmpty :description="tr(error ? 'archiveUnavailable' : 'noArchive')" /></template>
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'user'">
          <span class="subscription-primary">{{ record.user?.email || record.user?.username || '#' + record.user_id }}</span>
          <span v-if="record.user?.email" class="subscription-meta">#{{ record.user_id }}</span>
        </template>
        <template v-else-if="column.key === 'group'"><span class="subscription-primary">{{ record.group?.name || '#' + record.group_id }}</span></template>
        <AntTag v-else-if="column.key === 'status'">{{ tr('status.' + record.status) }}</AntTag>
        <span v-else-if="column.key === 'expires_at'" class="subscription-number">{{ record.expires_at ? subscriptionTime(record.expires_at) : '—' }}</span>
      </template>
    </AntTable>
    <div v-if="total && !error" class="subscription-pagination">
      <AntPagination :total="total" :current="page" :page-size="pageSize" :show-size-changer="false"
        :show-total="count => t('admin.subscriptions.workspace.count', { count })" size="small" :disabled="loading" @change="changePage" />
    </div>
  </div>
</template>
