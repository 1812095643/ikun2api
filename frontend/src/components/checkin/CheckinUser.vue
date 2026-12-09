<script setup lang="ts">
import { computed, shallowRef, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { CalendarOutlined, CheckCircleOutlined, RightOutlined } from '@ant-design/icons-vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import { checkinMoney } from '@/api/checkin'
import { useCheckin } from '@/composables/workspace/useCheckin'
import CheckinCalendar from './CheckinCalendar.vue'
import CheckinRecords from './CheckinRecords.vue'

const { t } = useI18n()
const { status, loading, busy, error, feedback, load, claim, changeMonth } = useCheckin()
const showRecords = shallowRef(false)
const recordsTrigger = useTemplateRef<HTMLButtonElement>('recordsTrigger')

function restoreRecordsFocus() {
  recordsTrigger.value?.focus({ preventScroll: true })
}

const reward = computed(() => {
  const data = status.value
  if (!data) return ''
  if (data.checked_in) return checkinMoney(data.today_amount)
  const settings = data.settings
  return settings.mode === 'fixed'
    ? checkinMoney(settings.fixed_amount)
    : `${checkinMoney(settings.random_min)} – ${checkinMoney(settings.random_max)}`
})
</script>

<template>
  <section class="dash-panel dash-checkin" aria-labelledby="checkin-title" :aria-busy="loading || busy">
    <div class="dash-panel-head">
      <h3 id="checkin-title" class="dash-community-title">
        <CalendarOutlined aria-hidden="true" />{{ t('dashboard.checkin.title') }}
      </h3>
      <button v-if="status" ref="recordsTrigger" type="button" class="dash-inline-action" aria-haspopup="dialog"
        :aria-expanded="showRecords" :aria-controls="showRecords ? 'dashboard-checkin-records' : undefined"
        @click="showRecords = true">
        {{ t('dashboard.checkin.records') }}
        <RightOutlined aria-hidden="true" />
      </button>
    </div>
    <p v-if="error && !showRecords" class="dash-checkin-notice" role="alert">{{ error }}</p>
    <div class="dash-checkin-content" :class="{ 'has-calendar': !!status }">
      <div class="dash-checkin-overview">
        <template v-if="status">
          <div v-if="status.settings.enabled || status.checked_in" class="dash-checkin-claim">
            <div>
              <div class="dash-panel-hint">{{ t(status.checked_in ? 'dashboard.checkin.received' : 'dashboard.checkin.reward') }}</div>
              <p class="dash-checkin-reward">{{ reward }}</p>
            </div>
            <div class="dash-checkin-actions">
              <button type="button" class="dash-button dash-button--primary checkin-claim"
                :disabled="busy || status.checked_in || !status.settings.enabled" :aria-busy="busy" @click="claim">
                <CheckCircleOutlined v-if="status.checked_in" aria-hidden="true" />
                {{ t(busy ? 'dashboard.checkin.claiming' : status.checked_in ? 'dashboard.checkin.done' : 'dashboard.checkin.claim') }}
              </button>
              <span class="dash-checkin-reset">{{ t('dashboard.checkin.reset') }}</span>
            </div>
          </div>
          <p v-else class="dash-panel-hint">{{ t('dashboard.checkin.closed') }}</p>
          <p v-if="feedback" class="dash-checkin-notice is-success" role="status">{{ feedback }}</p>
          <dl v-if="status.settings.enabled || status.summary.total_days > 0" class="dash-checkin-summary">
            <div><dt>{{ t('dashboard.checkin.totalDays') }}</dt><dd>{{ status.summary.total_days }}</dd></div>
            <div><dt>{{ t('dashboard.checkin.streak') }}</dt><dd>{{ status.summary.consecutive_days }}</dd></div>
            <div><dt>{{ t('dashboard.checkin.totalReward') }}</dt><dd>{{ checkinMoney(status.summary.total_amount) }}</dd></div>
          </dl>
        </template>
        <div v-else-if="loading" class="dash-empty"><LoadingSpinner /></div>
        <button v-else type="button" class="dash-button self-start" @click="load()">{{ t('common.refresh') }}</button>
        <slot name="extra" />
      </div>
      <CheckinCalendar v-if="status" class="dash-checkin-calendar" :month="status.month" :today="status.today"
        :items="status.month_items" :loading="loading" @month="changeMonth" />
    </div>
    <CheckinRecords v-if="status" :open="showRecords"
      :status="status" :loading="loading || busy" :error="error" @page="load" @refresh="load()"
      @close="showRecords = false" @closed="restoreRecordsFocus" />
  </section>
</template>
