<script setup lang="ts">
import { computed } from 'vue'
import { LinkOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTable from 'ant-design-vue/es/table'
import type { ColumnsType } from 'ant-design-vue/es/table/interface'
import { useI18n } from 'vue-i18n'
import promoAPI from '@/api/admin/promo'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import { useClipboard } from '@/composables/useClipboard'
import type { PromoCode, PromoCodeUsage } from '@/types'
import { formatCurrency, formatDateTimeToMinute } from '@/utils/format'
import CodeDrawer from './CodeDrawer.vue'
import CodeText from './CodeText.vue'
import { promoRegisterLink, promoUsage } from './codePresentation'
import { useCodeList } from './useCodeList'

const props = defineProps<{ open: boolean; code: PromoCode }>()
const emit = defineEmits<{ close: []; closed: [] }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const { rows, page, total, size, loading, failed, load, changePage, changeSize } = useCodeList<PromoCodeUsage>(
  'used_at', (page, size, _, signal) => promoAPI.getUsages(props.code.id, page, size, { signal })
)
const columns = computed<ColumnsType<PromoCodeUsage>>(() => [
  { key: 'user', title: t('admin.redeem.columns.usedBy') },
  { key: 'bonus', title: t('admin.codes.registrationBonus'), width: 98, align: 'right' },
])
</script>

<template>
  <CodeDrawer :open="open" :title="t('admin.promo.usageRecords')" :width="620" dismissible
    @close="emit('close')" @closed="emit('closed')">
    <div class="code-panel-flow">
      <div class="code-detail">
        <CodeText :value="code.code" />
        <dl class="code-detail-grid">
          <div><dt>{{ t('admin.codes.registrationBonus') }}</dt><dd>{{ formatCurrency(code.bonus_amount) }}</dd></div>
          <div><dt>{{ t('admin.codes.useCount') }}</dt><dd>{{ promoUsage(code) }}</dd></div>
        </dl>
      </div>
      <AntAlert v-if="failed" type="warning" show-icon :message="t('admin.promo.failedToLoadUsages')">
        <template #action><AntButton type="link" size="small" @click="load">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <div v-else class="code-drawer-table">
        <AntTable class="code-table" row-key="id" size="small" :columns="columns" :data-source="rows"
          :loading="loading" :pagination="false" table-layout="fixed">
          <template #bodyCell="{ column, record: row }">
            <div v-if="column.key === 'user'" class="code-value">
              <span>{{ row.user?.email || t('admin.promo.userPrefix', { id: row.user_id }) }}</span>
              <time class="code-date code-caption" :datetime="row.used_at">{{ formatDateTimeToMinute(row.used_at, locale) }}</time>
            </div>
            <span v-else class="code-money">{{ formatCurrency(row.bonus_amount) }}</span>
          </template>
          <template #emptyText>
            <AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.promo.noUsages')" />
            <span v-else aria-hidden="true" />
          </template>
        </AntTable>
        <UsagePagination :page="page" :page-size="size" :total="total" :loading="loading"
          @update:page="changePage" @update:page-size="changeSize" />
      </div>
    </div>
    <template #footer>
      <AntButton @click="copyToClipboard(promoRegisterLink(code), t('admin.promo.registerLinkCopied'))">
        <template #icon><LinkOutlined aria-hidden="true" /></template>{{ t('admin.promo.copyRegisterLink') }}
      </AntButton>
    </template>
  </CodeDrawer>
</template>
