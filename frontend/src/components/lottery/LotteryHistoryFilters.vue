<script setup lang="ts">
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { historyFilterOptions, type LotteryHistoryFilter } from '@/api/lottery'

defineProps<{ manage: boolean; compact?: boolean; fixedActivity?: boolean; loading: boolean }>()
const result = defineModel<LotteryHistoryFilter>('result', { required: true })
const activity = defineModel<string>('activity', { required: true })
const search = defineModel<string>('search', { required: true })
defineEmits<{ apply: []; refresh: [] }>()
</script>

<template>
  <form class="lottery-history-filters" @submit.prevent="$emit('apply')">
    <AntInput v-if="!fixedActivity" v-model:value="activity" class="lottery-activity-search" allow-clear :maxlength="100"
      aria-label="活动名称或编号" placeholder="搜索活动名称或编号" @press-enter.prevent="$emit('apply')">
      <template #prefix><SearchOutlined aria-hidden="true" /></template>
    </AntInput>
    <AntInput v-if="manage" v-model:value="search" class="lottery-activity-search" allow-clear :maxlength="100"
      aria-label="邮箱、用户名或用户编号" placeholder="邮箱、用户名或用户编号" @press-enter.prevent="$emit('apply')" />
    <AntSelect v-model:value="result" class="lottery-result-select" :options="historyFilterOptions" aria-label="参与结果" />
    <AntButton v-if="!manage" html-type="submit" :disabled="loading">查询</AntButton>
    <AntButton aria-label="刷新参与记录" :loading="loading" @click="$emit('refresh')">
      <template #icon><ReloadOutlined aria-hidden="true" /></template>刷新
    </AntButton>
  </form>
</template>
