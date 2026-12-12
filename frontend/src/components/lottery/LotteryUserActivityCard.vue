<script setup lang="ts">
import { computed } from 'vue'
import { ArrowRightOutlined, CheckOutlined, ClockCircleOutlined, TeamOutlined, TrophyOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import { lotteryDrawText, lotteryMoney, statusNames, type LotteryActivity } from '@/api/lottery'
import LotteryRules from './LotteryRules.vue'
import LotteryPrizeList from './LotteryPrizeList.vue'
import { lotteryJoinWindow } from '@/utils/lotteryRegistration'

const props = defineProps<{
  item: LotteryActivity
  now: number
  busy?: boolean
  disabled?: boolean
  confirmed?: boolean
}>()
defineEmits<{ join: []; detail: [] }>()
const joinWindow = computed(() => lotteryJoinWindow(props.item, props.now))
const countdown = computed(() => {
  const { started, due } = joinWindow.value
  if (props.item.status !== 'open') return ''
  if (due) return '正在开奖'
  const target = started ? props.item.spec.draw_at : props.item.spec.start_at
  if (!target) return ''
  const seconds = Math.max(0, Math.ceil((new Date(target).getTime() - props.now) / 1000))
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  const rest = seconds % 60
  const time = hours >= 24 ? `${Math.floor(hours / 24)} 天` : `${String(hours).padStart(2, '0')}:${String(minutes).padStart(2, '0')}:${String(rest).padStart(2, '0')}`
  return `${started ? '距开奖' : '距报名'} ${time}`
})
const registrationLabel = computed(() => {
  if (props.confirmed) return '报名成功'
  if (props.item.joined) return '已报名'
  if (joinWindow.value.due) return '正在开奖'
  if (!joinWindow.value.started) return '即将开始'
  if (joinWindow.value.full) return '名额已满'
  if (!props.item.eligible) return '暂未满足条件'
  return '立即报名'
})
const registrationDisabled = computed(() => !!props.disabled || !!props.busy || props.item.joined || !props.item.eligible ||
  !joinWindow.value.started || joinWindow.value.full || !!joinWindow.value.due)
const statusColor = computed(() => ({ draft: 'default', open: 'processing', drawn: 'success', cancelled: 'default' })[props.item.status])
const statusLabel = computed(() => {
  if (props.item.status === 'open' && joinWindow.value.due) return '开奖中'
  if (props.item.status === 'open' && !joinWindow.value.started) return '即将开始'
  return statusNames[props.item.status]
})
</script>

<template>
  <article class="lottery-activity" :class="{ 'lottery-ticket-confirmed': confirmed }">
    <header class="lottery-card-header">
      <AntTag :color="statusColor">{{ statusLabel }}</AntTag>
      <span v-if="countdown" class="lottery-card-countdown"><ClockCircleOutlined aria-hidden="true" />{{ countdown }}</span>
      <span v-else class="lottery-muted">活动 #{{ item.id }}</span>
    </header>
    <button type="button" class="lottery-card-title" @click="$emit('detail')">
      <h2>{{ item.spec.title }}</h2><ArrowRightOutlined aria-hidden="true" />
    </button>
    <p v-if="item.spec.description" class="lottery-description">{{ item.spec.description }}</p>
    <div class="lottery-card-pool">
      <span><TrophyOutlined aria-hidden="true" />奖池<strong><small>$</small>{{ lotteryMoney(item.prize_total) }}</strong></span>
      <span>{{ item.prize_count }} 个中奖名额</span>
    </div>
    <LotteryPrizeList :prizes="item.spec.prizes" />
    <div class="lottery-card-conditions"><LotteryRules :spec="item.spec" /></div>
    <footer class="lottery-card-footer">
      <div class="lottery-card-schedule">
        <span><TeamOutlined aria-hidden="true" /><strong>{{ item.entry_count }}</strong>{{ item.spec.capacity ? ` / ${item.spec.capacity} 人` : '人已报名' }}</span>
        <small>{{ lotteryDrawText(item.spec) }}</small>
      </div>
      <AntButton v-if="item.status === 'open'" type="primary" :loading="busy" :disabled="registrationDisabled" @click="$emit('join')">
        <template v-if="item.joined || confirmed" #icon><CheckOutlined aria-hidden="true" /></template>{{ registrationLabel }}
      </AntButton>
      <AntButton v-else @click="$emit('detail')">{{ item.my_win ? `中了 $${lotteryMoney(item.my_win.amount)}` : '查看结果' }}</AntButton>
    </footer>
  </article>
</template>
