<script setup lang="ts">
import { onClickOutside } from '@vueuse/core'
import { computed, onBeforeUnmount, shallowRef, useId, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/composables/useClipboard'
import Icon from '@/components/icons/Icon.vue'
import type { CustomEndpoint } from '@/types'

const props = withDefaults(defineProps<{ apiBaseUrl: string; customEndpoints: CustomEndpoint[]; compact?: boolean }>(), { compact: false })
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const copiedEndpoint = shallowRef<string | null>(null)
const expanded = shallowRef(false)
const probes = shallowRef<Record<string, { state: 'loading' | 'ready' | 'unreachable'; latency?: number }>>({})
const probeControllers = new Map<string, AbortController>()
const endpointsId = useId()
const endpointsMenu = useTemplateRef<HTMLDivElement>('endpointsMenu')
const endpointsTrigger = useTemplateRef<HTMLButtonElement>('endpointsTrigger')
const endpoints = computed(() => props.apiBaseUrl
  ? [{ name: t('keys.endpoints.title'), endpoint: props.apiBaseUrl, description: '' }, ...props.customEndpoints]
  : props.customEndpoints)
const primaryEndpoint = computed(() => endpoints.value[0])
const extraCount = computed(() => endpoints.value.length - 1)

let copiedResetTimer: number | undefined
onClickOutside(endpointsMenu, () => { expanded.value = false })

async function copy(endpoint: string) {
  if (!await copyToClipboard(endpoint, t('keys.endpoints.copied'))) return
  copiedEndpoint.value = endpoint
  window.clearTimeout(copiedResetTimer)
  copiedResetTimer = window.setTimeout(() => { copiedEndpoint.value = null }, 1800)
}

function copyHint(endpoint: string) {
  return t(copiedEndpoint.value === endpoint ? 'keys.endpoints.copiedHint' : 'keys.endpoints.clickToCopy')
}

function probeLabel(endpoint: string) {
  const probe = probes.value[endpoint]
  if (probe?.state === 'loading') return t('keys.endpoints.speedTesting')
  if (probe?.state === 'ready') return t('keys.endpoints.latencyMs', { ms: probe.latency ?? 0 })
  if (probe?.state === 'unreachable') return t('keys.endpoints.unreachable')
  return t('keys.endpoints.speedTest')
}

async function probe(endpoint: string) {
  if (probes.value[endpoint]?.state === 'loading') return
  const controller = new AbortController()
  probeControllers.set(endpoint, controller)
  const timeout = window.setTimeout(() => controller.abort(), 8000)
  probes.value = { ...probes.value, [endpoint]: { state: 'loading' } }
  const startedAt = performance.now()
  try {
    await fetch(endpoint, {
      method: 'HEAD',
      mode: 'no-cors',
      cache: 'no-store',
      credentials: 'omit',
      signal: controller.signal,
    })
    probes.value = { ...probes.value, [endpoint]: { state: 'ready', latency: Math.round(performance.now() - startedAt) } }
  } catch {
    probes.value = { ...probes.value, [endpoint]: { state: 'unreachable' } }
  } finally {
    window.clearTimeout(timeout)
    if (probeControllers.get(endpoint) === controller) probeControllers.delete(endpoint)
  }
}

function closeEndpoints(event: KeyboardEvent) {
  if (!expanded.value) return
  event.stopPropagation()
  expanded.value = false
  endpointsTrigger.value?.focus()
}

onBeforeUnmount(() => {
  window.clearTimeout(copiedResetTimer)
  for (const controller of probeControllers.values()) controller.abort()
  probeControllers.clear()
})
</script>

<template>
  <div v-if="primaryEndpoint" ref="endpointsMenu" class="endpoint-bar" :class="{ 'has-extra-endpoints': extraCount > 0, 'is-compact': compact }" @keydown.esc="closeEndpoints">
    <button
      type="button" class="endpoint-copy endpoint-inline"
      :title="[primaryEndpoint.description, primaryEndpoint.endpoint, copyHint(primaryEndpoint.endpoint)].filter(Boolean).join(' · ')"
      :aria-label="primaryEndpoint.name + ': ' + primaryEndpoint.endpoint + ' · ' + copyHint(primaryEndpoint.endpoint)"
      @click="copy(primaryEndpoint.endpoint)"
    >
      <span class="endpoint-label">{{ primaryEndpoint.name }}</span>
      <code class="min-w-0 flex-1 truncate">{{ primaryEndpoint.endpoint }}</code>
      <Icon :name="copiedEndpoint === primaryEndpoint.endpoint ? 'check' : 'copy'" size="sm" class="shrink-0" />
    </button>
    <button type="button" class="endpoint-probe endpoint-inline" :class="'probe-' + (probes[primaryEndpoint.endpoint]?.state || 'idle')"
      :disabled="probes[primaryEndpoint.endpoint]?.state === 'loading'" :title="t('keys.endpoints.probeHint')"
      :aria-label="probeLabel(primaryEndpoint.endpoint) + ': ' + primaryEndpoint.name" @click="probe(primaryEndpoint.endpoint)">
      <span v-if="probes[primaryEndpoint.endpoint]?.state === 'loading'" class="endpoint-spinner" aria-hidden="true"></span>
      <Icon v-else name="bolt" size="sm" />
      <span>{{ probeLabel(primaryEndpoint.endpoint) }}</span>
    </button>
    <button
      ref="endpointsTrigger" type="button" class="endpoint-icon endpoint-more"
      :class="{ 'endpoint-more-single': !extraCount }"
      :aria-expanded="expanded" :aria-controls="expanded ? endpointsId : undefined"
      :title="t('keys.endpoints.list', { count: endpoints.length })"
      :aria-label="t('keys.endpoints.list', { count: endpoints.length })"
      @click="expanded = !expanded"
    >
      <span class="endpoint-compact-label">{{ t('keys.endpoints.title') }}</span>
      <span v-if="extraCount" class="endpoint-extra-count">+{{ extraCount }}</span>
      <Icon name="chevronDown" size="xs" />
    </button>
    <ul v-if="expanded" :id="endpointsId" class="endpoint-menu">
      <li v-for="(item, index) in endpoints" :key="index" class="flex items-start gap-1 p-2">
        <button
          type="button" class="endpoint-menu-copy"
          :title="copyHint(item.endpoint)" :aria-label="item.name + ': ' + item.endpoint + ' · ' + copyHint(item.endpoint)"
          @click="copy(item.endpoint)"
        >
          <span class="min-w-0 space-y-0.5">
            <span class="block font-semibold text-gray-900 dark:text-dark-100">{{ item.name }}</span>
            <code class="block [overflow-wrap:anywhere]">{{ item.endpoint }}</code>
            <span v-if="item.description" class="block [overflow-wrap:anywhere]">{{ item.description }}</span>
          </span>
          <Icon :name="copiedEndpoint === item.endpoint ? 'check' : 'copy'" size="sm" class="shrink-0" />
        </button>
        <button type="button" class="endpoint-probe endpoint-menu-probe rounded-md" :class="'probe-' + (probes[item.endpoint]?.state || 'idle')"
          :disabled="probes[item.endpoint]?.state === 'loading'" :title="t('keys.endpoints.probeHint')"
          :aria-label="probeLabel(item.endpoint) + ': ' + item.name" @click="probe(item.endpoint)">
          <span v-if="probes[item.endpoint]?.state === 'loading'" class="endpoint-spinner" aria-hidden="true"></span>
          <Icon v-else name="bolt" size="sm" />
          <span>{{ probeLabel(item.endpoint) }}</span>
        </button>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.endpoint-bar {
  @apply relative flex min-w-0 items-stretch rounded-[11px] border text-xs;
  min-height: 42px;
  color: var(--ikun-muted);
  background: var(--ikun-panel);
  border-color: var(--ikun-line);
}

.endpoint-copy,
.endpoint-menu-copy {
  @apply flex min-w-0 flex-1 items-center justify-between gap-2 rounded-lg px-2.5 text-left transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary-500;
}
.endpoint-copy:hover,
.endpoint-menu-copy:hover { color: var(--ikun-text); }
.endpoint-copy code { color: var(--ikun-text); font: 500 12px/1.4 ui-monospace, SFMono-Regular, Menlo, monospace; letter-spacing: -.01em; }
.endpoint-copy :deep(svg) { color: var(--ikun-muted); }
.endpoint-copy:hover :deep(svg) { color: var(--ikun-accent); }
.endpoint-copy .endpoint-label { color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 9%, transparent); }
.endpoint-menu-copy .endpoint-label { color: var(--ikun-text); }
.endpoint-menu-copy code { color: var(--ikun-muted); font: 500 12px/1.5 ui-monospace, SFMono-Regular, Menlo, monospace; }
.endpoint-menu-copy > span { display: block; }
.endpoint-bar :focus-visible { outline-color: var(--ikun-accent); }
.endpoint-bar .endpoint-label { border: 0; border-radius: 5px; padding: 3px 6px; }
.endpoint-bar .endpoint-copy { border-radius: 9px; }
.endpoint-bar.is-compact .endpoint-copy { border-inline-end: 0; }
.endpoint-bar.is-compact .endpoint-probe { border-inline-start: 0; }
.endpoint-menu {
  @apply absolute end-0 top-full z-30 mt-1 divide-y divide-gray-100 overflow-y-auto rounded-xl text-sm shadow-lg ring-1 ring-gray-900/10 dark:divide-dark-700 dark:ring-dark-600;
  width: min(23rem, 100cqw);
  max-height: min(20rem, 50vh);
  color: var(--ikun-text);
  background: var(--ikun-panel);
}

.endpoint-label {
  @apply shrink-0 truncate font-semibold;
  max-width: 8rem;
}

.endpoint-icon {
  @apply inline-flex shrink-0 items-center justify-center rounded-lg px-1.5 transition-colors focus-visible:outline focus-visible:-outline-offset-2;
  color: var(--ikun-muted);
}
.endpoint-icon:hover {
  color: var(--ikun-accent);
  background: color-mix(in srgb, var(--ikun-accent) 8%, transparent);
}

.endpoint-probe {
  @apply inline-flex shrink-0 items-center justify-center gap-1.5 rounded-e-[10px] border-s px-2.5 transition-colors focus-visible:outline focus-visible:-outline-offset-2 disabled:cursor-wait;
  border-color: var(--ikun-line);
  color: var(--ikun-muted);
  background: color-mix(in srgb, var(--ikun-panel) 75%, transparent);
  font-variant-numeric: tabular-nums;
}
.endpoint-probe:hover:not(:disabled) { color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 7%, transparent); }
.endpoint-probe.probe-ready { @apply text-emerald-700 dark:text-emerald-300; }
.endpoint-probe.probe-unreachable { @apply text-rose-600 dark:text-rose-300; }
.endpoint-spinner { width: 12px; height: 12px; border: 1.5px solid currentColor; border-right-color: transparent; border-radius: 50%; animation: endpoint-spin .7s linear infinite; }
@keyframes endpoint-spin { to { transform: rotate(360deg); } }
.endpoint-menu-probe { @apply min-h-8 px-2; border-inline-start: 0; background: transparent; }

.endpoint-more {
  @apply gap-1 border-s border-gray-200 pe-2 font-medium tabular-nums dark:border-dark-600;
}

.endpoint-menu-copy {
  @apply items-start px-2 py-1;
  border-radius: 8px;
}

.endpoint-compact-label,
.endpoint-more-single {
  display: none;
}

.endpoint-bar.is-compact { width: max-content; max-width: 100%; }
.endpoint-bar.is-compact .endpoint-inline,
.endpoint-bar.is-compact .endpoint-extra-count { display: none; }
.endpoint-bar.is-compact .endpoint-compact-label { display: inline; }
.endpoint-bar.is-compact .endpoint-more { @apply inline-flex gap-2 border-0 px-2.5 text-sm; }

@container key-toolbar (max-width: 720px) {
  .endpoint-bar.has-extra-endpoints .endpoint-inline { display: none; }
  .endpoint-bar.has-extra-endpoints .endpoint-compact-label,
  .endpoint-bar.has-extra-endpoints .endpoint-extra-count { display: inline; }
  .endpoint-bar.has-extra-endpoints .endpoint-more { @apply inline-flex gap-2 border-0 px-2.5 text-sm; }
}
</style>
