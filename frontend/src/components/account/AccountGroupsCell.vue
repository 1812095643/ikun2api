<template>
  <div v-if="groups && groups.length > 0" class="relative max-w-56">
    <!-- 限制列宽但不裁切行高，完整显示分组名称和 +N 按钮 -->
    <div class="flex flex-wrap gap-1">
      <GroupBadge
        v-for="group in displayGroups"
        :key="group.id"
        :name="group.name"
        :title="group.name"
        :platform="group.platform"
        :subscription-type="group.subscription_type"
        :rate-multiplier="group.rate_multiplier"
        :show-rate="false"
        :truncate="false"
        class="min-w-0 max-w-full"
      />
      <AntPopover v-if="hiddenCount > 0" trigger="click" placement="topLeft"
        :title="t('admin.accounts.groupCountTotal', { count: groups.length })">
        <template #content>
          <div class="flex max-h-64 max-w-[min(360px,80vw)] flex-wrap gap-1.5 overflow-auto">
            <GroupBadge v-for="group in groups" :key="group.id" :name="group.name" :platform="group.platform"
              :subscription-type="group.subscription_type" :rate-multiplier="group.rate_multiplier" :show-rate="false"
              :truncate="false" class="min-w-0 max-w-full" />
          </div>
        </template>
        <AntButton type="text" size="small" class="account-inline-btn" @click.stop>+{{ hiddenCount }}</AntButton>
      </AntPopover>
    </div>
  </div>
  <span v-else class="text-gray-400">-</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import AntButton from 'ant-design-vue/es/button'
import AntPopover from 'ant-design-vue/es/popover'
import { useI18n } from 'vue-i18n'
import GroupBadge from '@/components/common/GroupBadge.vue'
import type { Group } from '@/types'

interface Props {
  groups: Group[] | null | undefined
  maxDisplay?: number
}

const props = withDefaults(defineProps<Props>(), {
  maxDisplay: 4
})

const { t } = useI18n()

// 显示的分组（最多显示 maxDisplay 个）
const displayGroups = computed(() => {
  if (!props.groups) return []
  if (props.groups.length <= props.maxDisplay) {
    return props.groups
  }
  // 留一个位置给 +N 按钮
  return props.groups.slice(0, props.maxDisplay - 1)
})

// 隐藏的数量
const hiddenCount = computed(() => {
  if (!props.groups) return 0
  if (props.groups.length <= props.maxDisplay) return 0
  return props.groups.length - (props.maxDisplay - 1)
})
</script>
