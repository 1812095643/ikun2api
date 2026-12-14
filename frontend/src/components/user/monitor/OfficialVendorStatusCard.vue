<script setup lang="ts">
import { computed } from 'vue'
import { ExportOutlined, GlobalOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntTag from 'ant-design-vue/es/tag'
import { useI18n } from 'vue-i18n'
import type { VendorHealthStatus, VendorStatusItem } from '@/api/vendorStatusCatalog'
import ModelIcon from '@/components/common/ModelIcon.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { isKnownPlatform } from '@/constants/platformCatalog'
import { sanitizeUrl } from '@/utils/url'

const props = defineProps<{ vendor: VendorStatusItem; unconfirmed: boolean }>()
const { t, locale } = useI18n()

const platformAliases: Record<string, string> = {
  google_ai_studio: 'gemini', google_vertex_ai: 'gemini', google_gemini_app: 'gemini',
  xai: 'grok', moonshot: 'kimi',
}
const platform = computed(() => platformAliases[props.vendor.id] ?? props.vendor.id)
const modelIcons: Record<string, string> = {
  mistral: 'mistral', cohere: 'command', perplexity: 'perplexity', aliyun: 'qwen', baidu: 'ernie', openrouter: 'openrouter',
}
const statusColors: Partial<Record<VendorHealthStatus, string>> = {
  operational: 'success', degraded: 'warning', outage: 'error', maintenance: 'processing',
}
const officialPage = computed(() => officialUrl(props.vendor.url))
const incidentUrl = computed(() => officialUrl(props.vendor.incident_url))
const linkOnly = computed(() => props.vendor.probe_mode === 'link_only')
const cached = computed(() => !linkOnly.value && (props.vendor.stale || (props.unconfirmed && Boolean(props.vendor.checked_at))))
const statusColor = computed(() => !linkOnly.value && !cached.value ? statusColors[props.vendor.status] : undefined)
const attention = computed(() => {
  if (linkOnly.value || cached.value) return undefined
  if (props.vendor.status === 'outage') return 'error'
  if (props.vendor.status === 'degraded') return 'warning'
  if (props.vendor.status === 'maintenance') return 'info'
  return undefined
})
const incidentText = computed(() => props.vendor.incident_title || props.vendor.status_description)
const isChinese = computed(() => locale.value.startsWith('zh'))

function officialUrl(value?: string) {
  const safe = value && sanitizeUrl(value)
  if (!safe) return
  const url = new URL(safe)
  if (url.protocol === 'https:' && !url.username && !url.password) return url
}
</script>

<template>
  <AntCard size="small" class="vendor-status-card" :data-attention="attention">
    <header class="vendor-card-heading">
      <span class="vendor-card-logo" :data-vendor="vendor.id" aria-hidden="true">
        <PlatformBrandIcon v-if="isKnownPlatform(platform)" :platform="platform" :size="19" />
        <ModelIcon v-else-if="modelIcons[vendor.id]" :model="modelIcons[vendor.id]" size="19px" />
        <GlobalOutlined v-else />
      </span>
      <div class="vendor-card-name">
        <h4>{{ isChinese ? vendor.name_zh : vendor.name_en }}</h4>
        <span v-if="officialPage">{{ officialPage.hostname }}</span>
      </div>
      <AntTag :color="statusColor" class="vendor-card-tag">
        {{ t(linkOnly ? 'vendorStatus.directLink' : `vendorStatus.status.${vendor.status}`) }}
        <template v-if="cached"> · {{ t('vendorStatus.staleTag') }}</template>
      </AntTag>
    </header>
    <p class="vendor-card-description">{{ isChinese ? vendor.description_zh : vendor.description_en }}</p>
    <AntAlert v-if="attention && incidentText" class="vendor-card-incident" :type="attention" :message="incidentText" show-icon />
    <footer v-if="officialPage || (attention && incidentUrl)" class="vendor-card-actions">
      <AntButton v-if="attention && incidentUrl" size="small" :href="incidentUrl.href"
        target="_blank" rel="noopener noreferrer">{{ t('vendorStatus.viewIncident') }}</AntButton>
      <AntButton v-if="officialPage" size="small" :href="officialPage.href"
        target="_blank" rel="noopener noreferrer">
        <template #icon><ExportOutlined /></template>{{ t('vendorStatus.openOfficialPage') }}
      </AntButton>
    </footer>
  </AntCard>
</template>
