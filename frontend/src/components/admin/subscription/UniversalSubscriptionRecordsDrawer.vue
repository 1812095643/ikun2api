<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import { Textarea as TextArea } from 'ant-design-vue/es/input'
import AntList, { ListItem } from 'ant-design-vue/es/list'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import AntTimeline, { TimelineItem } from 'ant-design-vue/es/timeline'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { useAppStore } from '@/stores/app'
import { universalSubscriptionsAPI, universalError, subscriptionMoney, subscriptionTime, type UniversalHold, type UniversalRecords, type UniversalSubscription } from '@/api/universalSubscriptions'

const props = defineProps<{ row: UniversalSubscription }>()
const emit = defineEmits<{ close: []; changed: [] }>()
const { t, te } = useI18n()
const tr = (key: string) => t('admin.subscriptions.workspace.' + key)
const app = useAppStore()
const records = shallowRef<UniversalRecords>()
const loading = shallowRef(false)
const error = shallowRef('')
const selectedHold = shallowRef<UniversalHold>()
const reason = shallowRef('')
const busy = shallowRef(false)
const releaseError = shallowRef('')

function eventLabel(action: string) {
  const key = 'admin.subscriptions.workspace.event.' + action
  return te(key) ? t(key) : action
}

async function refresh() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    records.value = await universalSubscriptionsAPI.records(props.row.id)
  } catch (err) {
    error.value = universalError(err, tr('recordsUnavailable'))
  } finally {
    loading.value = false
  }
}

function chooseHold(hold?: UniversalHold) {
  selectedHold.value = hold
  reason.value = ''
  releaseError.value = ''
}

async function release() {
  if (!selectedHold.value || !reason.value.trim() || busy.value) return
  busy.value = true
  releaseError.value = ''
  try {
    await universalSubscriptionsAPI.resolveHold(selectedHold.value.id, reason.value.trim())
    chooseHold()
    app.showSuccess(tr('released'))
    await refresh()
    emit('changed')
  } catch (err) {
    releaseError.value = universalError(err, tr('tryAgain'))
  } finally {
    busy.value = false
  }
}

onMounted(refresh)
</script>

<template>
  <BusinessDrawer open :title="tr('executionRecords')" :busy="busy" :width="620" @close="emit('close')">
    <div class="subscription-records">
      <div>
        <span class="subscription-primary">{{ row.name }}</span>
        <span class="subscription-meta">{{ row.user_email || row.user_name || '#' + row.user_id }} · #{{ row.id }}</span>
      </div>
      <AntSpin :spinning="loading">
        <AntAlert v-if="error" type="error" show-icon :message="error">
          <template #action><AntButton size="small" @click="refresh">{{ t('common.refresh') }}</AntButton></template>
        </AntAlert>
        <div v-else-if="records" class="subscription-records">
          <section v-if="records.holds.length" class="subscription-records-section">
            <h3 class="subscription-form-title">{{ tr('holds') }}</h3>
            <AntList size="small" :data-source="records.holds">
              <template #renderItem="{ item }">
                <ListItem>
                  <div>
                    <div class="subscription-inline">
                      <span class="subscription-number">{{ subscriptionMoney(item.amount) }} <small class="subscription-meta">USD</small></span>
                      <AntTag :color="item.state === 'unknown' ? 'warning' : 'processing'">{{ tr(item.state === 'unknown' ? 'holdUnknown' : 'holdReserved') }}</AntTag>
                    </div>
                    <span class="subscription-meta">Key #{{ item.api_key_id }} · {{ subscriptionTime(item.created_at) }}</span>
                  </div>
                  <AntButton v-if="item.state === 'unknown'" type="link" size="small" :disabled="busy" @click="chooseHold(item)">{{ tr('verifyHold') }}</AntButton>
                </ListItem>
              </template>
            </AntList>
            <form v-if="selectedHold" id="subscription-release-hold" class="subscription-records-section" @submit.prevent="release">
              <AntAlert type="warning" show-icon :message="t('admin.subscriptions.workspace.releaseHint', { key: selectedHold.api_key_id, amount: subscriptionMoney(selectedHold.amount) })" />
              <label class="subscription-field" for="hold-reason"><span>{{ tr('holdReason') }}</span>
                <TextArea id="hold-reason" v-model:value="reason" :rows="2" :maxlength="4000" :disabled="busy" />
              </label>
              <AntAlert v-if="releaseError" type="error" show-icon :message="releaseError" />
              <div class="subscription-inline">
                <AntButton :disabled="busy" @click="chooseHold()">{{ t('common.cancel') }}</AntButton>
                <AntButton type="primary" html-type="submit" :loading="busy" :disabled="!reason.trim()">{{ tr('releaseHold') }}</AntButton>
              </div>
            </form>
          </section>

          <section class="subscription-records-section">
            <h3 class="subscription-form-title">{{ tr('history') }}</h3>
            <AntTimeline v-if="records.events.length">
              <TimelineItem v-for="event in records.events" :key="event.id">
                <div class="subscription-inline"><span>{{ eventLabel(event.action) }}</span><time class="subscription-meta">{{ subscriptionTime(event.created_at) }}</time></div>
                <p v-if="event.reason" class="subscription-meta">{{ event.reason }}</p>
              </TimelineItem>
            </AntTimeline>
            <AntEmpty v-else :description="tr('noRecords')" />
          </section>
        </div>
      </AntSpin>
    </div>
  </BusinessDrawer>
</template>
