<script setup lang="ts">
import { computed, watch } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntPagination from 'ant-design-vue/es/pagination'
import { lotteryMoney, type LotteryWin } from '@/api/lottery'
import { useAppStore } from '@/stores/app'
import { useLotteryHistory } from '@/composables/workspace/useLotteryHistory'
import LotteryHistoryFilters from './LotteryHistoryFilters.vue'
import LotteryHistoryTable from './LotteryHistoryTable.vue'
import '@/styles/lottery-user.css'

const props = withDefaults(
  defineProps<{ manage?: boolean; compact?: boolean; lotteryId?: number; revision?: number; busy?: number | null }>(),
  { manage: false, busy: null }
)
defineEmits<{ detail: [id: number]; claim: [win: LotteryWin]; share: [win: LotteryWin] }>()
const app = useAppStore()
const { data, loading, error, page, result, activity, search, load, apply, changePage } = useLotteryHistory(props)
const showSummary = computed(() => data.value && (!props.compact || data.value.summary.won || data.value.summary.lost || data.value.summary.cancelled))
watch(error, message => { if (message && !props.manage) app.showError(message) })
</script>

<template>
  <section class="lottery-history" :class="{ 'lottery-history-compact': compact }">
    <dl v-if="showSummary && data" class="lottery-participation-summary">
      <div><dt>累计参与</dt><dd>{{ data.summary.entries }}<small>次</small></dd></div>
      <div><dt>等待开奖</dt><dd>{{ data.summary.pending }}<small>{{ manage ? '条' : '场' }}</small></dd></div>
      <div><dt>累计中奖</dt><dd>{{ data.summary.won }}<small>次</small></dd></div>
      <div><dt>中奖总额 / 已到账</dt><dd><small>$</small>{{ lotteryMoney(data.summary.amount) }}<span> / </span><small>$</small>{{ lotteryMoney(data.summary.credited_amount) }}</dd></div>
    </dl>
    <div class="lottery-user-surface lottery-history-surface">
      <div class="lottery-history-toolbar">
        <LotteryHistoryFilters v-model:result="result" v-model:activity="activity" v-model:search="search"
          :manage="manage" :compact="compact" :fixed-activity="!!lotteryId" :loading="loading" @apply="apply" @refresh="load" />
        <span v-if="data" class="lottery-count">{{ data.total }} 条记录</span>
      </div>
      <AntAlert v-if="manage && error" class="lottery-history-alert" type="error" show-icon :message="error" />
      <LotteryHistoryTable v-if="!manage || !error || data" :items="data?.items || []" :manage="manage" :fixed-activity="!!lotteryId" :busy="busy" :loading="loading"
        @detail="$emit('detail', $event)" @claim="$emit('claim', $event)" @share="$emit('share', $event)" />
      <footer v-if="(data?.total || 0) > 20" class="lottery-history-footer">
        <span class="lottery-muted">时间均为北京时间</span>
        <AntPagination :current="page" :total="data?.total || 0" :page-size="20" :show-size-changer="false" :disabled="loading"
          size="small" show-less-items @change="changePage($event - page)" />
      </footer>
    </div>
  </section>
</template>
