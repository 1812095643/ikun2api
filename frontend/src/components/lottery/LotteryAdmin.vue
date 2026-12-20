<script setup lang="ts">
import { defineAsyncComponent, shallowRef } from 'vue'
import { EditOutlined, PlusOutlined, ReloadOutlined, ShareAltOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { lotteryDrawText, lotteryMoney, lotteryTime, statusNames, type LotteryActivity } from '@/api/lottery'
import { useLotteryAdmin } from '@/composables/workspace/useLotteryAdmin'
import LotteryAdminDetail from './LotteryAdminDetail.vue'
import LotteryEditor from './LotteryEditor.vue'
import LotteryHistory from './LotteryHistory.vue'

const LotteryRegistrationShareDialog = defineAsyncComponent(() => import('./LotteryRegistrationShareDialog.vue'))
const shareActivity = shallowRef<LotteryActivity | null>(null)
const section = shallowRef<'activities' | 'history'>('activities')
const {
  items, total, page, filter, loading, listError, detailLoading, detailId, busy, error, editorOpen, editing,
  selected, message, now, load, create, edit, detail, closeDetail, closeEditor, save, transition,
} = useLotteryAdmin()
const tabs = [
  { value: 'activities', label: '抽奖活动' },
  { value: 'history', label: '参与记录' },
]
const filters = [
  { value: '', label: '全部状态' },
  ...Object.entries(statusNames).map(([value, label]) => ({ value, label: value === 'open' ? '已发布' : label })),
]
const columns: Column[] = [
  { key: 'activity', label: '活动', class: 'reward-table-name' },
  { key: 'status', label: '状态', width: 96 },
  { key: 'entries', label: '报名人数', width: 100, class: 'reward-table-number' },
  { key: 'prize', label: '奖金', width: 125, class: 'reward-table-number' },
  { key: 'schedule', label: '开奖安排', width: 182 },
  { key: 'actions', label: '操作', width: 118 },
]

function statusText(item: LotteryActivity) {
  if (item.status !== 'open') return statusNames[item.status]
  if (Date.parse(item.spec.start_at) > now.value) return '待开始'
  if ((item.spec.draw_at && Date.parse(item.spec.draw_at) <= now.value) ||
      (item.spec.draw_mode !== 'time' && item.spec.capacity > 0 && item.entry_count >= item.spec.capacity)) return '待开奖'
  return statusNames.open
}

function statusColor(status: LotteryActivity['status']) {
  return { draft: 'default', open: 'processing', drawn: 'success', cancelled: 'default' }[status]
}

function changeFilter(value: unknown) {
  filter.value = String(value ?? '')
  changePage(1)
}

function changePage(next: number) {
  page.value = next
  void load()
}
</script>

<template>
  <section class="reward-admin lottery-admin-console">
    <div class="reward-surface">
      <header class="reward-toolbar">
        <AntSegmented v-model:value="section" class="ikun-page-switcher" :options="tabs" aria-label="抽奖管理视图" />
        <div class="reward-toolbar-actions">
          <template v-if="section === 'activities'">
            <AntSelect :value="filter" :options="filters" class="lottery-admin-status-filter" aria-label="活动状态" @change="changeFilter" />
            <AntButton :loading="loading" @click="load">
              <template #icon><ReloadOutlined aria-hidden="true" /></template>刷新
            </AntButton>
          </template>
          <AntButton type="primary" :disabled="busy || detailLoading" @click="create">
            <template #icon><PlusOutlined aria-hidden="true" /></template>发起抽奖
          </AntButton>
        </div>
      </header>
      <AntAlert v-if="message" class="reward-inline-alert" type="success" show-icon closable :message="message" @close="message = ''" />
      <AntAlert v-if="error && !editorOpen && !detailId" class="reward-inline-alert" type="error" show-icon :message="error" />

      <LotteryHistory v-if="section === 'history'" manage @detail="detail" />
      <template v-else>
        <AntAlert v-if="listError" class="reward-inline-alert" type="error" show-icon :message="listError" />
        <DataTable class="reward-table" :columns="columns" :data="items" :loading="loading" :fixed-width="780"
          :sticky-first-column="false" :sticky-actions-column="false" row-key="id">
          <template #cell-activity="{ row }">
            <AntButton type="link" class="reward-plain-link" @click="detail(row.id)">{{ row.spec.title }}</AntButton>
            <small class="reward-table-meta">#{{ row.id }}</small>
          </template>
          <template #cell-status="{ row }"><AntTag :color="statusColor(row.status)">{{ statusText(row) }}</AntTag></template>
          <template #cell-entries="{ row }">{{ row.entry_count.toLocaleString() }}<small v-if="row.spec.capacity" class="reward-inline-muted"> / {{ row.spec.capacity.toLocaleString() }}</small></template>
          <template #cell-prize="{ row }">
            <span class="reward-amount"><small>$</small>{{ lotteryMoney(row.prize_total) }}</span>
            <small class="reward-table-meta">{{ row.prize_count.toLocaleString() }} 个名额</small>
          </template>
          <template #cell-schedule="{ row }">
            <span>{{ lotteryDrawText(row.spec) }}</span>
            <small class="reward-table-meta">开始 {{ lotteryTime(row.spec.start_at) }}</small>
          </template>
          <template #cell-actions="{ row }">
            <div v-if="row.status === 'draft' || row.status === 'open'" class="reward-row-actions">
              <AntButton type="text" class="reward-row-action" :disabled="busy || detailLoading" @click="edit(row)">
                <template #icon><EditOutlined aria-hidden="true" /></template>{{ row.status === 'draft' ? '编辑' : '调整' }}
              </AntButton>
              <AntButton type="text" class="reward-row-action" :disabled="busy || detailLoading" @click="shareActivity = row">
                <template #icon><ShareAltOutlined aria-hidden="true" /></template>分享
              </AntButton>
            </div>
            <span v-else class="reward-inline-muted">—</span>
          </template>
          <template #empty>
            <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="listError ? '暂未读取到活动' : filter ? '没有符合此状态的活动' : '还没有抽奖活动'">
              <AntButton v-if="!listError && filter" type="link" size="small" @click="changeFilter('')">查看全部活动</AntButton>
            </AntEmpty>
          </template>
        </DataTable>
        <footer v-if="!listError && total" class="reward-table-footer">
          <span class="reward-note">共 {{ total.toLocaleString() }} 场<span class="reward-footer-timezone"> · 时间均为北京时间</span></span>
          <AntPagination v-if="total > 12" :current="page" :total="total" :page-size="12" :show-size-changer="false"
            :disabled="loading" size="small" show-less-items @change="changePage" />
        </footer>
      </template>
    </div>

    <LotteryEditor v-if="editorOpen" :activity="editing" :busy="busy" :error="error" @save="save" @close="closeEditor" />
    <BusinessDrawer :open="!!detailId && !editorOpen && !shareActivity" :title="selected?.spec.title || '活动详情'" :width="920"
      :busy="busy" class="reward-admin-drawer lottery-detail-drawer" @close="closeDetail">
      <AntAlert v-if="error" type="error" show-icon :message="error" class="reward-detail-alert">
        <template v-if="!selected && !detailLoading" #action><AntButton size="small" @click="detail(detailId!)">重试</AntButton></template>
      </AntAlert>
      <LotteryAdminDetail v-if="selected" :key="selected.id" :item="selected" :busy="busy" :loading="detailLoading"
        @edit="edit" @share="shareActivity = $event" @refresh="detail(selected!.id)"
        @publish="transition('publish')" @cancel="transition('cancel')" />
      <div v-else-if="detailLoading" class="reward-loader"><AntSpin tip="正在读取活动…" /></div>
    </BusinessDrawer>
    <LotteryRegistrationShareDialog v-if="shareActivity" :activity="shareActivity" @close="shareActivity = null" />
  </section>
</template>
