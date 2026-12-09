<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSpin from 'ant-design-vue/es/spin'
import UniversalSubscriptionCard from './UniversalSubscriptionCard.vue'
import { useUniversalSubscriptions } from '@/composables/useUniversalSubscriptions'

const { t } = useI18n()
const { items, loading, error, total, page, refresh } = useUniversalSubscriptions()

function changePage(nextPage: number) {
  page.value = nextPage
  void refresh()
}

onMounted(refresh)
</script>

<template>
  <section class="billing-subscriptions" :aria-label="t('userSubscriptions.title')" :aria-busy="loading">
    <header class="billing-subscriptions-toolbar">
      <h2>{{ t('userSubscriptions.title') }}</h2>
      <AntButton :loading="loading" @click="refresh">
        <template #icon><ReloadOutlined /></template>
        {{ t('common.refresh') }}
      </AntButton>
    </header>
    <AntAlert v-if="error" type="error" show-icon :message="error" />
    <div v-if="loading && !items.length" class="billing-loading" role="status" :aria-label="t('common.loading')"><AntSpin /></div>
    <div v-else-if="!items.length && !error" class="billing-surface billing-empty">
      <AntEmpty :description="t('userSubscriptions.empty')" />
    </div>
    <template v-if="items.length">
      <div class="billing-subscriptions-grid">
        <UniversalSubscriptionCard v-for="item in items" :key="item.id" :subscription="item" />
      </div>
      <p class="billing-subscriptions-note">{{ t('userSubscriptions.resetPolicy') }}</p>
    </template>
    <AntPagination v-if="total > 30" class="billing-pagination" :current="page" :total="total" :page-size="30" :show-size-changer="false" :disabled="loading" @change="changePage" />
  </section>
</template>

<style scoped>
.billing-subscriptions { display: grid; gap: 14px; }
.billing-subscriptions-toolbar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; }
.billing-subscriptions-toolbar h2 { margin: 0; font-size: 16px; font-weight: 500; }
.billing-subscriptions-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 400px), 1fr)); gap: 12px; align-items: start; }
.billing-subscriptions-note { margin: 0; color: var(--ikun-muted); font-size: 12px; line-height: 1.6; }
.billing-pagination { justify-self: end; }
</style>
