<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { ProfileOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import BlindboxRecords from './BlindboxRecords.vue'
import { blindboxAPI, type BlindboxEntryPage, type BlindboxRound, type BlindboxRoundPage } from '@/api/blindbox'
import { checkinMoney } from '@/api/checkin'
import { workspaceError } from '@/api/workspace'

const rounds = shallowRef<BlindboxRoundPage | null>(null)
const entries = shallowRef<BlindboxEntryPage | null>(null)
const selected = shallowRef<BlindboxRound | null>(null)
const page = shallowRef(1)
const entryPage = shallowRef(1)
const loading = shallowRef(false)
const detailLoading = shallowRef(false)
const error = shallowRef('')
const detailError = shallowRef('')
let revision = 0
let listRevision = 0

const columns: Column[] = [
  { key: 'date', label: '场次', class: 'reward-table-name' },
  { key: 'status', label: '状态', width: 100 },
  { key: 'count', label: '已购份数', width: 105, class: 'reward-table-number' },
  { key: 'total_paid', label: '奖池', width: 116, class: 'reward-table-number' },
  { key: 'total_awarded', label: '已发奖励', width: 116, class: 'reward-table-number' },
  { key: 'difference', label: '结算差额', width: 116, class: 'reward-table-number' },
  { key: 'actions', label: '操作', width: 90 },
]

async function load(nextPage = page.value) {
  const request = ++listRevision
  loading.value = true
  error.value = ''
  try {
    const result = await blindboxAPI.rounds(nextPage)
    if (request !== listRevision) return
    rounds.value = result
    page.value = result.page
    const latest = result.items.find(item => item.id === selected.value?.id)
    if (latest) selected.value = latest
  } catch (e) {
    if (request === listRevision) error.value = workspaceError(e)
  } finally {
    if (request === listRevision) loading.value = false
  }
}

async function readEntries(nextPage = entryPage.value) {
  const round = selected.value
  if (!round) return
  const request = ++revision
  entryPage.value = nextPage
  detailLoading.value = true
  detailError.value = ''
  try {
    const result = await blindboxAPI.entries(nextPage, true, round.id)
    if (request === revision) entries.value = result
  } catch (e) {
    if (request === revision) detailError.value = workspaceError(e)
  } finally {
    if (request === revision) detailLoading.value = false
  }
}

function open(round: BlindboxRound) {
  selected.value = round
  entries.value = null
  void readEntries(1)
}

function close() {
  revision++
  selected.value = null
  entries.value = null
  detailLoading.value = false
  detailError.value = ''
}

function roundDifference(round: BlindboxRound) {
  const cents = Math.round(Number(round.total_paid) * 100) - Math.round(Number(round.total_awarded) * 100)
  return (cents < 0 ? '−' : '') + checkinMoney((Math.abs(cents) / 100).toFixed(2))
}

function refreshDetail() {
  void load()
  void readEntries()
}

onMounted(() => { void load() })
onBeforeUnmount(() => { revision++; listRevision++ })
</script>

<template>
  <section aria-label="盲盒场次与账目">
    <header class="reward-table-toolbar">
      <span class="reward-note">共 {{ rounds ? rounds.total.toLocaleString() : '—' }} 场</span>
      <AntButton :loading="loading" @click="load()">
        <template #icon><ReloadOutlined aria-hidden="true" /></template>刷新
      </AntButton>
    </header>
    <AntAlert v-if="error" type="error" show-icon :message="error" class="reward-inline-alert" />
    <DataTable class="reward-table" :columns="columns" :data="rounds?.items ?? []" :loading="loading" :fixed-width="780"
      row-key="id" :sticky-first-column="false" :sticky-actions-column="false">
      <template #cell-date="{ row }">
        <AntButton type="link" class="reward-plain-link" @click="open(row)">{{ row.date }}</AntButton>
        <small class="reward-table-meta">#{{ row.id }} · {{ row.spec.draw_time }} 开奖</small>
      </template>
      <template #cell-status="{ row }">
        <AntTag :color="row.status === 'settled' ? 'success' : 'processing'">{{ row.status === 'settled' ? '已结算' : '参与中' }}</AntTag>
      </template>
      <template #cell-count="{ value }">{{ value.toLocaleString() }}</template>
      <template #cell-total_paid="{ value }">{{ checkinMoney(value) }}</template>
      <template #cell-total_awarded="{ value }">{{ checkinMoney(value) }}</template>
      <template #cell-difference="{ row }">
        <span :class="{ 'reward-inline-muted': row.status !== 'settled' }">{{ row.status === 'settled' ? roundDifference(row) : '待结算' }}</span>
      </template>
      <template #cell-actions="{ row }">
        <div class="reward-row-actions">
          <AntButton type="text" class="reward-row-action" @click="open(row)">
            <template #icon><ProfileOutlined aria-hidden="true" /></template>明细
          </AntButton>
        </div>
      </template>
      <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="error ? '暂未读取到场次' : '暂无盲盒场次'" /></template>
    </DataTable>
    <footer v-if="rounds?.total" class="reward-table-footer">
      <span class="reward-note">开奖时间使用北京时间</span>
      <AntPagination v-if="rounds.total > rounds.page_size" :total="rounds.total" :current="rounds.page" :page-size="rounds.page_size"
        :show-size-changer="false" :disabled="loading" size="small" show-less-items @change="load" />
    </footer>

    <BusinessDrawer :open="!!selected" :title="`${selected?.date ?? ''} · 盲盒明细`" :width="860"
      class="reward-admin-drawer blindbox-record-drawer" @close="close">
      <template v-if="selected">
        <header class="reward-table-toolbar blindbox-detail-tools">
          <div class="lottery-overview-bar">
            <AntTag :color="selected.status === 'settled' ? 'success' : 'processing'">{{ selected.status === 'settled' ? '已结算' : '参与中' }}</AntTag>
            <span>{{ selected.spec.draw_time }}（北京时间）开奖</span>
          </div>
          <AntButton :loading="loading || detailLoading" @click="refreshDetail">
            <template #icon><ReloadOutlined aria-hidden="true" /></template>刷新
          </AntButton>
        </header>
        <dl class="reward-facts blindbox-round-facts">
          <div><dt>参与份数</dt><dd>{{ selected.count.toLocaleString() }}</dd></div>
          <div><dt>奖池</dt><dd>{{ checkinMoney(selected.total_paid) }}</dd></div>
          <div><dt>已发奖励</dt><dd>{{ checkinMoney(selected.total_awarded) }}</dd></div>
          <div><dt>结算差额</dt><dd>{{ selected.status === 'settled' ? roundDifference(selected) : '待结算' }}</dd></div>
        </dl>
        <AntAlert v-if="detailError || error" class="reward-detail-alert" type="error" show-icon :message="detailError || error">
          <template #action><AntButton size="small" @click="refreshDetail">重试</AntButton></template>
        </AntAlert>
        <BlindboxRecords v-if="entries" :history="entries" :loading="detailLoading" admin @page="readEntries" />
        <div v-else-if="detailLoading" class="reward-loader"><AntSpin aria-label="正在读取参与记录" /></div>
      </template>
    </BusinessDrawer>
  </section>
</template>
