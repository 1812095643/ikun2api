<script setup lang="ts">
import { computed, watch } from 'vue'
import { ReloadOutlined, GiftOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntModal from 'ant-design-vue/es/modal'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import BlindboxPool from './BlindboxPool.vue'
import BlindboxLeaderboard from './BlindboxLeaderboard.vue'
import BlindboxRecords from './BlindboxRecords.vue'
import { useBlindbox } from '@/composables/workspace/useBlindbox'
import { useAppStore } from '@/stores/app'
import { checkinMoney } from '@/api/checkin'

const app = useAppStore()
const { status, history, loading, busy, error, message, confirming, confirmationPrice, opening, revealed, load, confirmBuy, buy, open } = useBlindbox()
const profit = computed(() => revealed.value?.reward === null || !revealed.value ? 0 : Number(revealed.value.reward) - Number(revealed.value.paid))
watch(error, value => {
  if (!value) return
  app.showError(value)
  error.value = ''
})
watch(message, value => {
  if (!value) return
  app.showSuccess(value)
  message.value = ''
})
</script>

<template>
  <section class="lottery-blindbox" aria-label="每日盲盒活动">
    <div class="lottery-blindbox-toolbar">
      <span class="lottery-muted">北京时间每日开奖，奖励自动存入余额</span>
      <AntButton :loading="loading" :disabled="busy" @click="load()"><template #icon><ReloadOutlined aria-hidden="true" /></template>刷新</AntButton>
    </div>
    <div v-if="status" class="lottery-blindbox-grid">
      <div class="lottery-blindbox-main">
        <BlindboxPool :status="status" :busy="busy" @buy="confirmBuy" />
        <BlindboxRecords v-if="history" :history="history" :loading="loading" :opening="opening" @page="load" @open="open" />
      </div>
      <BlindboxLeaderboard :status="status" />
    </div>
    <div v-else-if="loading" class="lottery-user-surface lottery-card-skeleton"><AntSkeleton active :paragraph="{ rows: 8 }" /></div>
    <AntEmpty v-else class="lottery-user-surface lottery-console-empty" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="暂时无法读取盲盒">
      <AntButton @click="load()">重新读取</AntButton>
    </AntEmpty>
    <AntModal :open="confirming" title="确认参与" :width="420" class="lottery-blindbox-modal" :closable="!busy" :mask-closable="!busy" :keyboard="!busy" @cancel="!busy && (confirming = false)">
      <p class="lottery-purchase-notice">支付 <strong>{{ checkinMoney(confirmationPrice) }}</strong> 余额购买 1 份盲盒。奖励可能低于购买金额，截止时按公示奖池随机分配。</p>
      <template #footer>
        <AntButton :disabled="busy" @click="confirming = false">取消</AntButton>
        <AntButton type="primary" :loading="busy" @click="buy">确认支付 {{ checkinMoney(confirmationPrice) }}</AntButton>
      </template>
    </AntModal>
    <AntModal :open="revealed !== null" title="盲盒已开启" :width="400" class="lottery-blindbox-modal" @cancel="revealed = null">
      <div v-if="revealed" class="lottery-blindbox-reveal">
        <GiftOutlined aria-hidden="true" />
        <p>{{ revealed.date }} · 第 {{ revealed.ordinal }} 份</p>
        <strong>{{ checkinMoney(revealed.reward || '0') }}</strong>
        <p>{{ profit > 0 ? `净赚 ${checkinMoney(profit.toFixed(2))}` : profit < 0 ? `本次亏损 ${checkinMoney((-profit).toFixed(2))}` : '本次保本' }} · 已自动到账</p>
      </div>
      <template #footer><AntButton type="primary" @click="revealed = null">收下好运</AntButton></template>
    </AntModal>
  </section>
</template>