<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import { BranchesOutlined } from '@ant-design/icons-vue'
import type { ApiKey, Group } from '@/types'
import GroupBadge from '@/components/common/GroupBadge.vue'
import KeyGroupSelect from './KeyGroupSelect.vue'

defineProps<{
  apiKey: ApiKey
  groups: Group[]
  userRates: Record<number, number>
  loading?: boolean
}>()
const emit = defineEmits<{ edit: []; change: [groupId: number] }>()
const { t } = useI18n()
</script>

<template>
  <AntButton v-if="(apiKey.group_ids?.length ?? 0) > 1" type="text" class="keys-routing-group" @click="emit('edit')">
    <GroupBadge
      v-if="apiKey.group" :name="apiKey.group.name" :platform="apiKey.group.platform"
      :subscription-type="apiKey.group.subscription_type" :rate-multiplier="apiKey.group.rate_multiplier"
      :user-rate-multiplier="userRates[apiKey.group.id]"
    />
    <span class="keys-route-count"><BranchesOutlined aria-hidden="true" />{{ t('keys.smartRouting') }} +{{ apiKey.group_ids!.length - 1 }}</span>
  </AntButton>
  <KeyGroupSelect
    v-else inline :value="apiKey.group_id" :groups="groups" :user-rates="userRates" :current-group="apiKey.group"
    :disabled="loading" @change="emit('change', $event)"
  />
</template>

<style scoped>
.keys-routing-group.ant-btn { display: grid; width: 100%; height: auto; min-height: 32px; justify-content: start; padding: 3px 0; text-align: left; }
.keys-route-count { display: flex; align-items: center; gap: 4px; color: var(--ikun-muted); font-size: 11px; }
</style>
