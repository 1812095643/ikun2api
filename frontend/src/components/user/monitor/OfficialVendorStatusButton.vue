<script setup lang="ts">
import { computed, inject } from 'vue'
import { GlobalOutlined, WarningOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { OFFICIAL_VENDOR_STATUS } from '@/composables/useOfficialVendorStatus'

const props = defineProps<{ notice?: boolean }>()
const { t } = useI18n()
const route = useRoute()
const status = inject(OFFICIAL_VENDOR_STATUS, null)
const onChannelStatus = computed(() => route.name === 'ChannelStatus')
const destination = computed(() => ({
  name: 'ChannelStatus',
  query: { ...(onChannelStatus.value ? route.query : {}), official_status: '1' },
  hash: onChannelStatus.value ? route.hash : undefined,
}))
const count = computed(() => status?.incidents.value.length ?? 0)
const hasOutage = computed(() => status?.incidents.value.some(vendor => vendor.status === 'outage'))
const noticeLabel = computed(() => t('vendorStatus.topbarNotice', count.value))
</script>

<template>
  <RouterLink v-if="!props.notice || count" :to="destination" :replace="onChannelStatus" custom v-slot="{ href, navigate }">
    <AntButton v-if="props.notice" :href="href" class="ikun-vendor-notice"
      :class="{ 'is-outage': hasOutage }" :title="noticeLabel" :aria-label="noticeLabel"
      aria-haspopup="dialog" @click="navigate">
      <template #icon><WarningOutlined /></template>
      <span class="ikun-vendor-notice-label" aria-hidden="true">{{ noticeLabel }}</span>
      <span class="ikun-vendor-notice-count" aria-hidden="true">{{ count }}</span>
    </AntButton>
    <AntButton v-else :href="href" aria-haspopup="dialog" data-tour="official-status" @click="navigate">
      <template #icon><GlobalOutlined /></template>{{ t('vendorStatus.buttonLabel') }}
    </AntButton>
  </RouterLink>
</template>
