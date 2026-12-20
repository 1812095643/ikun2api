<script setup lang="ts">
import AntTag from 'ant-design-vue/es/tag'
import { lotteryConditionText, lotteryDrawText, lotteryMoney, lotteryTime, prizeNames, statusNames, type LotteryActivity } from '@/api/lottery'

defineProps<{ item: LotteryActivity }>()
</script>

<template>
  <section class="lottery-admin-overview" aria-label="活动概况">
    <div class="lottery-overview-bar">
      <AntTag :color="item.status === 'open' ? 'processing' : item.status === 'drawn' ? 'success' : 'default'">{{ statusNames[item.status] }}</AntTag>
      <span>开始 {{ lotteryTime(item.spec.start_at) }}</span>
      <span>{{ lotteryDrawText(item.spec) }}</span>
      <span class="reward-inline-muted">北京时间</span>
    </div>
    <dl class="reward-facts">
      <div><dt>报名人数</dt><dd>{{ item.entry_count.toLocaleString() }}<small v-if="item.spec.capacity"> / {{ item.spec.capacity.toLocaleString() }}</small></dd></div>
      <div><dt>中奖名额</dt><dd>{{ item.prize_count.toLocaleString() }}</dd></div>
      <div><dt>总奖额</dt><dd><small>$</small>{{ lotteryMoney(item.prize_total) }}</dd></div>
    </dl>
    <div class="lottery-overview-rules">
      <div class="lottery-overview-chips">
        <AntTag v-for="prize in item.spec.prizes" :key="prize.key">
          {{ prizeNames[prize.key] }} · ${{ lotteryMoney(prize.amount) }} × {{ prize.count.toLocaleString() }}
        </AntTag>
      </div>
      <div class="lottery-overview-chips">
        <span v-if="!item.spec.conditions.length" class="reward-note">所有正常用户均可报名</span>
        <template v-else>
          <span v-if="item.spec.conditions.length > 1" class="reward-note">{{ item.spec.match === 'all' ? '满足全部' : '满足任一' }}</span>
          <AntTag v-for="(condition, index) in item.spec.conditions" :key="index">{{ lotteryConditionText(condition) }}</AntTag>
          <span v-if="item.spec.conditions.some(condition => condition.kind.endsWith('_today'))" class="reward-note">统计日期 {{ item.spec.business_date }}</span>
        </template>
      </div>
    </div>
    <p v-if="item.spec.description" class="lottery-admin-description">{{ item.spec.description }}</p>
  </section>
</template>
