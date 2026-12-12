<script setup lang="ts">
import AntEmpty from 'ant-design-vue/es/empty'
import { checkinMoney } from '@/api/checkin'
import type { BlindboxStatus } from '@/api/blindbox'
defineProps<{ status: BlindboxStatus }>()
</script>

<template>
  <aside class="lottery-blindbox-leaderboards">
    <section class="lottery-user-surface blindbox-ranking" aria-label="参与榜">
      <header class="lottery-panel-heading"><h3>参与榜</h3><small>{{ status.participants }} 人 · {{ status.round.count }} 份</small></header>
      <ol v-if="status.ranking.length">
        <li v-for="(item, index) in status.ranking" :key="index">
          <span class="blindbox-ranking-position">{{ index + 1 }}</span>
          <span class="blindbox-ranking-name">{{ item.name }}<small v-if="item.mine">我</small></span>
          <strong class="blindbox-ranking-amount">{{ item.count }} 份</strong>
        </li>
      </ol>
      <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="还没有人参与" />
      <p v-if="status.ranking.length === 20" class="lottery-muted">展示前 20 名</p>
    </section>
    <section class="lottery-user-surface blindbox-ranking" aria-label="盈利中奖公示">
      <header class="lottery-panel-heading"><h3>中奖公示</h3><small>{{ status.winners_date || '等待首场开奖' }}</small></header>
      <ol v-if="status.winners.length">
        <li v-for="(item, index) in status.winners" :key="index">
          <span class="blindbox-ranking-position">{{ index + 1 }}</span>
          <span class="blindbox-ranking-name">{{ item.name }}<small v-if="item.mine">我</small><span class="lottery-table-meta">参与 {{ item.count }} 份</span></span>
          <span class="blindbox-ranking-amount lottery-money">+{{ checkinMoney(item.profit || '0') }}<small>到账 {{ checkinMoney(item.reward || '0') }}</small></span>
        </li>
      </ol>
      <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="暂无盈利记录" />
      <p v-if="status.winners.length" class="lottery-muted">仅公示整场净收益为正的用户</p>
    </section>
  </aside>
</template>