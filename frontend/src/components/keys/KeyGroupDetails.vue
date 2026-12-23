<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpOutlined, CheckCircleFilled } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import GroupPriceChangeBadge from '@/components/common/GroupPriceChangeBadge.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { useChatModels } from '@/composables/workspace/chat/useChatModels'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import type { KeyGroupEntry } from '@/utils/keyGroupCatalog'
import { formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'

const props = defineProps<{
  entry: KeyGroupEntry
  term: string
  selected: boolean
  loading: boolean
  failed: boolean
  disabled?: boolean
  utcOffset?: string
}>()
const emit = defineEmits<{ choose: []; retry: [] }>()
const { t, locale } = useI18n()
const { menuVisible } = useMenuVisibility()
const chatModels = useChatModels()
const modelList = shallowRef<HTMLUListElement>()
const group = computed(() => props.entry.group)
const number = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 8 }))
const price = computed(() => new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', maximumFractionDigits: 6 }))
const peak = computed(() => formatPeakRateWindow(group.value, serverTimezoneLabel(props.utcOffset)))
const access = computed(() => {
  const g = group.value
  const notes: string[] = []
  if (g.bridge_required) notes.push(t('keys.groupCatalog.bridgeRequired'))
  if (g.claude_code_only) {
    notes.push(t(g.platform === 'anthropic' && g.allow_claude_desktop
      ? 'keys.groupCatalog.claudeCodeAndDesktop' : 'keys.groupCatalog.claudeCodeOnly'))
    if (g.fallback_group_id != null) notes.push(t('keys.groupCatalog.clientFallback'))
  }
  return notes.length ? notes.join(' · ') : t('keys.groupCatalog.externalAllowed')
})
const limits = computed(() => {
  const g = group.value
  const labels: string[] = []
  if (g.rpm_limit && g.rpm_limit > 0) labels.push(t('keys.groupCatalog.perMinute', { value: number.value.format(g.rpm_limit) }))
  for (const key of ['daily', 'weekly', 'monthly'] as const) {
    const amount = g[`${key}_limit_usd`]
    if (amount != null && amount > 0) labels.push(t('keys.groupCatalog.' + key) + ' ' + price.value.format(amount))
  }
  if (g.max_reasoning_effort) labels.push(t('keys.groupCatalog.reasoningCap', { value: g.max_reasoning_effort }))
  return labels.join(' · ') || t('keys.groupCatalog.noGroupLimits')
})
const models = computed(() => props.entry.models.map(name => ({
  name, match: !!props.term && name.toLowerCase().includes(props.term),
})).sort((a, b) => Number(b.match) - Number(a.match)))
watch([() => group.value.id, () => props.term], () => {
  if (modelList.value) modelList.value.scrollTop = 0
}, { flush: 'post' })
</script>

<template>
  <aside class="group-detail" :aria-label="t('keys.groupCatalog.details')">
    <div class="detail-status">
      <span v-if="selected" class="detail-selected"><CheckCircleFilled /> {{ t('keys.groupCatalog.selected') }}</span>
      <span v-else>{{ t('keys.groupCatalog.preview') }}</span>
      <AntButton v-if="!selected" type="link" size="small" :disabled="disabled" @click="emit('choose')">{{ t('keys.groupCatalog.choose') }}</AntButton>
      <span v-if="group.is_exclusive">{{ t('keys.groupCatalog.exclusive') }}</span>
      <span v-if="group.subscription_type === 'subscription'">{{ t('groups.subscription') }}</span>
    </div>
    <div class="detail-title">
      <PlatformBrandIcon :platform="group.platform" :size="23" />
      <h3>{{ group.name }}</h3>
    </div>
    <p v-if="group.description" class="detail-description">{{ group.description }}</p>
    <dl>
      <div>
        <dt>{{ t(entry.personalRate != null ? 'keys.groupCatalog.personalRate' : 'keys.groupCatalog.baseRate') }}</dt>
        <dd class="detail-rate">
          <strong>{{ number.format(entry.rate) }}<small>×</small></strong>
          <del v-if="entry.personalRate != null && entry.personalRate !== group.rate_multiplier"
            :title="t('keys.groupCatalog.standardRate')">{{ number.format(group.rate_multiplier) }}×</del>
          <GroupPriceChangeBadge :rate-multiplier="group.rate_multiplier" :user-rate-multiplier="entry.personalRate"
            :previous-rate-multiplier="group.previous_rate_multiplier" :rate-multiplier-changed-at="group.rate_multiplier_changed_at"
            :created-at="group.created_at" />
        </dd>
      </div>
      <div v-if="peak"><dt>{{ t('keys.groupCatalog.peak') }}</dt><dd>{{ peak }}</dd></div>
      <div v-if="group.image_rate_independent"><dt>{{ t('keys.groupCatalog.imageRate') }}</dt><dd>{{ number.format(group.image_rate_multiplier) }}×</dd></div>
      <div v-if="group.video_rate_independent"><dt>{{ t('keys.groupCatalog.videoRate') }}</dt><dd>{{ number.format(group.video_rate_multiplier) }}×</dd></div>
      <div><dt>{{ t('keys.groupCatalog.externalAccess') }}</dt><dd :class="{ restricted: group.bridge_required || group.claude_code_only }">{{ access }}</dd></div>
      <div><dt>{{ t('keys.groupCatalog.limits') }}</dt><dd>{{ limits }}</dd></div>
    </dl>
    <div class="detail-heading">
      <h4>{{ t('keys.groupCatalog.models') }} <span v-if="!loading && !failed">{{ models.length }}</span></h4>
      <RouterLink v-if="menuVisible('/model-square')" to="/model-square" target="_blank" rel="noopener">
        {{ t('keys.groupCatalog.square') }} <ArrowUpOutlined />
      </RouterLink>
    </div>
    <AntSkeleton v-if="loading" active :title="false" :paragraph="{ rows: 3 }" />
    <p v-else-if="failed" class="detail-muted">
      {{ t('keys.groupCatalog.modelsUnavailable') }}
      <AntButton type="link" size="small" @click="emit('retry')">{{ t('common.refresh') }}</AntButton>
    </p>
    <p v-else-if="!models.length" class="detail-muted">{{ t('keys.groupCatalog.noModels') }}</p>
    <ul v-else ref="modelList" class="model-list" tabindex="0" :aria-label="t('keys.groupCatalog.models')">
      <li v-for="model in models" :key="model.name" :class="{ 'is-match': model.match }">
        <RouterLink v-if="chatModels.has(`${group.id}:${model.name}`)" target="_blank" rel="noopener"
          :title="t('nav.tryChat')" :aria-label="t('nav.tryChat') + ' ' + model.name"
          :to="{ path: '/chat', query: { model: model.name, group: group.id } }">
          <code>{{ model.name }}</code>
        </RouterLink>
        <code v-else>{{ model.name }}</code>
      </li>
    </ul>
  </aside>
</template>

<style scoped>
.group-detail { display: flex; flex-direction: column; padding: 0 12px 12px 18px; border-inline-start: 1px solid var(--ikun-line); background: color-mix(in srgb, var(--ikun-nav-hover) 46%, transparent); overflow-wrap: anywhere; font-size: var(--ikun-text-caption); line-height: 1.6; font-variant-numeric: tabular-nums; }
.detail-status, .detail-title, .detail-heading, .detail-selected, .detail-rate { display: flex; align-items: center; gap: 8px; }
.detail-status { min-height: 42px; flex-wrap: wrap; color: var(--ikun-muted); }
.group-detail :deep(.ant-btn) { font-size: inherit; }
.detail-status :deep(.ant-btn) { padding: 0; }
.detail-selected { gap: 5px; color: var(--ikun-accent); }
.detail-title h3 { margin: 0; font-size: var(--ikun-text-sm); font-weight: 600; line-height: 1.4; }
.detail-description { color: var(--ikun-muted); white-space: pre-line; line-height: 1.7; margin: 7px 0 0; }
dl { display: grid; gap: 6px; margin: 10px 0; padding-block: 10px; border-block: 1px solid var(--ikun-line); }
dl > div { display: flex; gap: 10px; align-items: baseline; justify-content: space-between; }
dt, .detail-muted, del, h4 span { color: var(--ikun-muted); }
dt { flex: none; }
dd { margin: 0; text-align: end; }
.detail-rate { flex-wrap: wrap; justify-content: end; line-height: 1.3; }
.detail-rate strong { color: var(--ikun-accent); font-size: var(--ikun-text-base); font-weight: 600; }
.detail-rate small { margin-left: 2px; color: var(--ikun-muted); font-size: var(--ikun-text-caption); font-weight: 400; }
.restricted { color: #ad6800; }
:global(html.dark .group-detail .restricted) { color: #ffc069; }
.detail-heading { justify-content: space-between; margin-bottom: 8px; }
h4 { margin: 0; font-size: var(--ikun-text-xs); font-weight: 600; }
h4 span { margin-left: 4px; font-weight: 400; font-size: var(--ikun-text-caption); }
a { color: var(--ikun-accent); white-space: nowrap; }
a:hover { text-decoration: underline; }
a .anticon { transform: rotate(45deg); font-size: 11px; }
.model-list {
  display: flex; flex-wrap: wrap; align-content: flex-start; gap: 6px; margin: 0; padding: 0; list-style: none;
  flex: 1; min-height: 96px; contain: size; overflow-y: auto; overscroll-behavior-y: contain; scrollbar-width: thin;
}
.model-list:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; }
li { max-width: 100%; border-radius: 5px; background: var(--ikun-nav-hover); overflow-wrap: anywhere; }
li > a, li > code { display: block; padding: 3px 7px; color: inherit; white-space: normal; }
li a:hover, li a:focus-visible { color: var(--ikun-accent); text-decoration: underline; }
code { font-size: inherit; white-space: normal; }
.is-match code { color: var(--ikun-accent); font-weight: 600; }
@container key-picker (max-width: 640px) {
  .group-detail { padding-inline: 12px; border-inline-start: 0; border-top: 1px solid var(--ikun-line); }
  .model-list { contain: none; flex: none; min-height: 0; max-height: min(25dvh, 164px); }
}
</style>
