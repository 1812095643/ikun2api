<script setup lang="ts">
import { shallowRef, watch } from 'vue'
import { EditOutlined, ReloadOutlined, RocketOutlined, ShareAltOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntTabs, { TabPane as AntTabPane } from 'ant-design-vue/es/tabs'
import AntTimeline, { TimelineItem as AntTimelineItem } from 'ant-design-vue/es/timeline'
import LotteryAdminOverview from './LotteryAdminOverview.vue'
import LotteryHistory from './LotteryHistory.vue'
import { lotteryMoney, lotteryTime, type LotteryActivity } from '@/api/lottery'

const props = defineProps<{ item: LotteryActivity; busy: boolean; loading?: boolean }>()
const emit = defineEmits<{ cancel: []; publish: []; edit: [item: LotteryActivity]; refresh: []; share: [item: LotteryActivity] }>()
const revision = shallowRef(0)
const eventNames: Record<string, string> = {
  save: '保存规则', update: '调整活动', publish: '发布活动', cancel: '取消活动',
  join: '用户报名', draw: '系统开奖', claim: '奖金入账', amend_conditions: '调整参与条件',
  amend_draw_schedule: '调整开奖时间',
}

watch(() => props.item, () => { revision.value++ })
</script>

<template>
  <section class="lottery-admin-detail">
    <div class="lottery-detail-actions">
      <AntButton v-if="item.status === 'draft' || item.status === 'open'" :disabled="busy || loading" @click="emit('edit', item)">
        <template #icon><EditOutlined aria-hidden="true" /></template>{{ item.status === 'open' ? '调整活动' : '编辑草稿' }}
      </AntButton>
      <AntButton v-if="item.status === 'draft' || item.status === 'open'" :disabled="busy || loading" @click="emit('share', item)">
        <template #icon><ShareAltOutlined aria-hidden="true" /></template>分享报名
      </AntButton>
      <AntPopconfirm v-if="item.status === 'draft'" title="发布本场活动？" ok-text="确认发布" cancel-text="返回"
        :disabled="busy || loading" @confirm="emit('publish')">
        <template #description>按当前规则开放报名，共 {{ item.prize_count }} 个名额，总奖额 ${{ lotteryMoney(item.prize_total) }}。</template>
        <AntButton type="primary" :disabled="busy || loading">
          <template #icon><RocketOutlined aria-hidden="true" /></template>发布活动
        </AntButton>
      </AntPopconfirm>
      <AntPopconfirm v-if="item.status === 'open'" title="取消本场活动？" ok-text="确认取消" cancel-text="返回"
        :ok-button-props="{ danger: true }" :disabled="busy || loading" @confirm="emit('cancel')">
        <template #description>已有 {{ item.entry_count }} 人报名，取消后本场不再开奖。</template>
        <AntButton type="text" danger :disabled="busy || loading">取消活动</AntButton>
      </AntPopconfirm>
      <AntButton aria-label="刷新活动详情" :loading="loading" :disabled="busy" @click="emit('refresh')">
        <template #icon><ReloadOutlined aria-hidden="true" /></template>刷新
      </AntButton>
    </div>
    <LotteryAdminOverview :item="item" />
    <AntTabs :animated="false" class="reward-tabs lottery-detail-tabs">
      <AntTabPane key="entries" :tab="`参与记录 ${item.entry_count}`">
        <LotteryHistory manage compact :lottery-id="item.id" :revision="revision" />
      </AntTabPane>
      <AntTabPane key="audit" tab="操作记录">
        <div v-if="item.result_digest" class="lottery-digest">
          <span>开奖凭证</span><code>{{ item.result_digest }}</code>
        </div>
        <AntTimeline v-if="item.events?.length" class="lottery-audit-timeline">
          <AntTimelineItem v-for="event in item.events" :key="event.id" :color="event.action === 'cancel' ? 'red' : 'blue'">
            <div class="lottery-audit-event">
              <strong>{{ eventNames[event.action] || event.action }}</strong>
              <span>{{ event.actor_id ? `操作人 #${event.actor_id}` : '系统' }}</span>
              <time>{{ lotteryTime(event.created_at) }}</time>
            </div>
          </AntTimelineItem>
        </AntTimeline>
        <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="暂无操作记录" />
      </AntTabPane>
    </AntTabs>
  </section>
</template>
