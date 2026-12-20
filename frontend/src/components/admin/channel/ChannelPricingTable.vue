<script setup lang="ts">
import { computed } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { DeleteOutlined, EditOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTable from 'ant-design-vue/es/table'
import AntTooltip from 'ant-design-vue/es/tooltip'
import type { ColumnsType, TableProps } from 'ant-design-vue/es/table'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { listPlatformIds, platformDisplayName } from '@/constants/platformCatalog'
import type { Channel } from '@/api/admin/channels'
import type { AdminGroup } from '@/types'

type LinkedGroup = Pick<AdminGroup, 'id' | 'name' | 'platform'>

export type ChannelSortKey = 'name' | 'status' | 'created_at'

const props = defineProps<{
  items: Channel[]
  groups: ReadonlyMap<number, AdminGroup>
  loading: boolean
  busyIds: ReadonlySet<number>
  sortBy: ChannelSortKey
  sortOrder: 'asc' | 'desc'
}>()
const emit = defineEmits<{
  edit: [channel: Channel, platform?: string]
  status: [channel: Channel]
  remove: [channel: Channel]
  sort: [key: ChannelSortKey, order: 'asc' | 'desc']
}>()
const { t, locale } = useI18n()
const compact = useMediaQuery('(max-width: 700px)')
const showDate = useMediaQuery('(min-width: 1150px)')
const dateFormatter = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium' }))
const columns = computed<ColumnsType<Channel>>(() => {
  const sort = (key: ChannelSortKey) => ({
    sorter: true, sortOrder: props.sortBy === key ? (props.sortOrder === 'asc' ? 'ascend' : 'descend') as 'ascend' | 'descend' : null,
  })
  return [
    { key: 'name', title: t('admin.channels.columns.name'), ...sort('name') },
    ...(!compact.value ? [
      { key: 'platforms', title: t('admin.accounts.columns.platform'), width: '15%' },
      { key: 'groups', title: t('admin.channels.columns.groups'), width: '20%' },
      { key: 'pricing', title: t('admin.channels.columns.pricing'), width: 105 },
    ] : []),
    { key: 'status', title: t('admin.channels.columns.status'), width: compact.value ? 66 : 90, ...sort('status') },
    ...(!compact.value && showDate.value ? [{ key: 'created_at', title: t('admin.channels.columns.createdAt'), width: 116, ...sort('created_at' as const) }] : []),
    { key: 'actions', title: t('admin.channels.columns.actions'), width: compact.value ? 96 : 108, align: 'center' },
  ]
})

const tableChanged: TableProps<Channel>['onChange'] = (_page, _filters, sorter) => {
  const sort = Array.isArray(sorter) ? sorter[0] : sorter
  if (sort?.order && (sort.columnKey === 'name' || sort.columnKey === 'status' || sort.columnKey === 'created_at')) {
    emit('sort', sort.columnKey, sort.order === 'ascend' ? 'asc' : 'desc')
  } else emit('sort', 'created_at', 'desc')
}

function platformLabel(platform: string) {
  return t(`admin.groups.platforms.${platform}`, platformDisplayName(platform))
}

const rows = computed(() => {
  const catalog = listPlatformIds()
  return props.items.map(channel => {
    const groups = (channel.group_ids ?? []).map(id => props.groups.get(id) ?? { id, name: `#${id}`, platform: '' })
    const pricing = channel.model_pricing ?? []
    const platformIds = new Set([
      ...groups.map(group => group.platform),
      ...pricing.map(entry => entry.platform || 'anthropic'),
      ...Object.keys(channel.model_mapping ?? {}),
    ].filter(Boolean))
    const platforms = [...catalog.filter(platform => platformIds.delete(platform)), ...platformIds]
    return { ...channel, channel, groups, platforms, ruleCount: pricing.length }
  })
})
</script>

<template>
  <AntTable class="channel-pricing-table" :data-source="rows" :columns="columns" row-key="id" size="small"
    :pagination="false" :loading="loading" table-layout="fixed" :sort-directions="['ascend', 'descend', 'ascend']"
    :show-sorter-tooltip="false" @change="tableChanged">
    <template #bodyCell="{ column, record: row }">
      <div v-if="column.key === 'name'" class="channel-identity">
        <button type="button" class="channel-text-button" :disabled="busyIds.has(row.id)" @click="emit('edit', row.channel)">{{ row.name }}</button>
        <span v-if="row.description" class="channel-description">{{ row.description }}</span>
        <span v-if="compact" class="channel-description">{{ t('admin.channels.workspace.mobileCoverage', { groups: row.groups.length, rules: row.ruleCount }) }}</span>
      </div>
      <div v-else-if="column.key === 'platforms'" class="channel-platforms">
        <button v-for="platform in row.platforms.slice(0, 4)" :key="platform" type="button" class="channel-platform-link"
          :disabled="busyIds.has(row.id)" @click="emit('edit', row.channel, platform === 'composite' ? undefined : platform)">
          <PlatformBrandIcon :platform="platform" :size="19" />{{ platformLabel(platform) }}
        </button>
        <AntTooltip v-if="row.platforms.length > 4" :title="row.platforms.slice(4).map(platformLabel).join('、')">
          <span class="channel-description" tabindex="0">+{{ row.platforms.length - 4 }}</span>
        </AntTooltip>
        <span v-if="!row.platforms.length" class="channel-description">—</span>
      </div>
      <div v-else-if="column.key === 'groups'" class="channel-group-list">
        <span v-for="group in row.groups.slice(0, 2)" :key="group.id">{{ group.name }}</span>
        <AntTooltip v-if="row.groups.length > 2" :title="row.groups.slice(2).map((group: LinkedGroup) => group.name).join('、')">
          <span class="channel-description" tabindex="0">+{{ row.groups.length - 2 }}</span>
        </AntTooltip>
        <span v-if="!row.groups.length" class="channel-description">{{ t('admin.channels.workspace.noBoundGroups') }}</span>
      </div>
      <div v-else-if="column.key === 'pricing'" class="channel-nowrapping">
        <span v-if="row.ruleCount">{{ t('admin.channels.workspace.pricingCount', { count: row.ruleCount }) }}</span>
        <span v-else class="channel-description">{{ t('admin.channels.workspace.noCustomPricing') }}</span>
      </div>
      <div v-else-if="column.key === 'status'" class="channel-status">
        <AntSwitch size="small" :checked="row.status === 'active'" :loading="busyIds.has(row.id)"
          :aria-label="`${row.name} · ${t('admin.channels.columns.status')}`" @change="emit('status', row.channel)" />
        <span v-if="!compact" class="channel-description">{{ t(row.status === 'active' ? 'admin.channels.statusActive' : 'admin.channels.statusDisabled') }}</span>
      </div>
      <span v-else-if="column.key === 'created_at'" class="channel-nowrapping channel-description">
        {{ row.created_at ? dateFormatter.format(new Date(row.created_at)) : '—' }}
      </span>
      <div v-else-if="column.key === 'actions'" class="channel-actions">
        <AntButton size="small" type="text" :disabled="busyIds.has(row.id)" @click="emit('edit', row.channel)">
          <template #icon><EditOutlined /></template>{{ t('common.edit') }}
        </AntButton>
        <AntPopconfirm placement="left" :title="t('admin.channels.deleteChannel')"
          :description="t('admin.channels.deleteConfirm', { name: row.name })" :ok-text="t('common.delete')"
          :cancel-text="t('common.cancel')" :ok-button-props="{ danger: true }" @confirm="emit('remove', row.channel)">
          <AntButton size="small" type="text" danger :disabled="busyIds.has(row.id)">
            <template #icon><DeleteOutlined /></template>{{ t('common.delete') }}
          </AntButton>
        </AntPopconfirm>
      </div>
    </template>
    <template #emptyText><slot name="empty" /></template>
  </AntTable>
</template>

<style scoped>
.channel-identity, .channel-group-list { display: grid; justify-items: start; gap: 3px; overflow-wrap: anywhere; }
.channel-description { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); }
.channel-text-button, .channel-platform-link { padding: 0; border: 0; background: none; text-align: start; cursor: pointer; }
.channel-text-button { color: var(--ikun-accent); overflow-wrap: anywhere; }
.channel-platform-link { display: inline-flex; flex: none; align-items: center; gap: 5px; color: inherit; max-width: 100%; overflow-wrap: anywhere; }
.channel-text-button:is(:hover, :focus-visible), .channel-platform-link:is(:hover, :focus-visible) { text-decoration: underline; }
.channel-text-button:focus-visible, .channel-platform-link:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; }
.channel-platforms { display: flex; flex-wrap: wrap; align-items: center; gap: 5px 12px; }
.channel-status, .channel-actions { display: flex; align-items: center; gap: 7px; white-space: nowrap; }
.channel-nowrapping { white-space: nowrap; font-variant-numeric: tabular-nums; }
.channel-actions { justify-content: center; gap: 2px; }
.channel-actions :deep(.ant-btn) { flex-direction: column; height: auto; padding: 5px 6px; gap: 3px; line-height: 1.2; }
.channel-pricing-table :deep(.ant-table-cell) { padding-inline: 12px; }
@media (max-width: 700px) {
  .channel-pricing-table :deep(.ant-table-cell) { padding-inline: 7px; }
}
</style>
