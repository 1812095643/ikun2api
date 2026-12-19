<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntTable from 'ant-design-vue/es/table'
import BusinessDrawer from './BusinessDrawer.vue'
import BusinessError from './BusinessError.vue'
import {
  businessAPI,
  type DownstreamUser,
  type DownstreamUsage
} from '@/api/admin/business'
import { businessMoney } from '@/utils/business'
import { useBusinessRequest } from '@/composables/useBusinessRequest'
const props = defineProps<{
  user: DownstreamUser | null
  range: Record<string, unknown>
  startDate: string
  endDate: string
}>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const { data, loading, error, load, clear } = useBusinessRequest<{
  items: DownstreamUsage[]
}>()
function reload() {
  if (props.user)
    void load((signal) =>
      businessAPI.usage(props.user!.id, props.range, signal)
    )
}
watch(
  () => props.user,
  (user) => {
    clear()
    if (user) reload()
  }
)
const columns = computed(() => ['group', 'model', 'requests', 'tokens', 'cost'].map(key => ({
  key, dataIndex: key === 'group' ? 'group_name' : key, title: t(`business.${key}`),
  align: ['group', 'model'].includes(key) ? 'left' as const : 'right' as const
})))
const rowKey = (row: DownstreamUsage) => `${row.group_id}-${row.model}`
</script>
<template>
  <BusinessDrawer :open="!!user" :title="`${t('business.usage')} · ${user?.email || ''}`" @close="$emit('close')">
    <BusinessError v-if="error" :message="error" @retry="reload" />
    <AntTable v-else :columns="columns" :data-source="data?.items || []" :loading="loading" :pagination="false"
      :row-key="rowKey" :scroll="{ x: 660 }" size="middle">
      <template #bodyCell="{ column, text }">
        <span v-if="column.key === 'cost'" class="tabular-nums">{{ businessMoney(text) }}</span>
        <span v-else-if="column.key === 'tokens' || column.key === 'requests'" class="tabular-nums">{{ text.toLocaleString() }}</span>
        <span v-else class="break-all">{{ text }}</span>
      </template>
      <template #emptyText>{{ t('business.noUsage') }}</template>
    </AntTable>
    <template #footer>
      <router-link v-if="user" v-slot="{ href, navigate }" custom :to="{ path: '/admin/usage', query: { user_id: user.id, start_date: startDate, end_date: endDate } }">
        <AntButton :href="href" type="primary" @click="navigate">{{ t('business.usageDetails') }}</AntButton>
      </router-link>
    </template>
  </BusinessDrawer>
</template>
