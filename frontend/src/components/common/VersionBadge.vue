<script setup lang="ts">
import { computed, shallowRef, ref, onMounted, onBeforeUnmount, useId } from 'vue'
import { CloudDownloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSegmented from 'ant-design-vue/es/segmented'
import { onLayoutPageChange } from '@/components/layout/layoutShell'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { getRollbackVersions, getVersion, type RollbackVersionInfo } from '@/api/admin/system'
import { useClipboard } from '@/composables/useClipboard'
import { useSystemUpdate } from '@/composables/useSystemUpdate'
import Icon from '@/components/icons/Icon.vue'

const GITHUB_REPO = '1812095643/ikun2api'
const DOCKER_IMAGE = 'ghcr.io/1812095643/ikun2api'
const { t } = useI18n()
const props = defineProps<{ version?: string; collapsed?: boolean }>()
const authStore = useAuthStore()
const isAdmin = computed(() => authStore.isAdmin)
const system = useSystemUpdate({ autoRestart: false })
const { info, phase, error, busy, needRestart } = system
const dropdownOpen = shallowRef(false)
const panelId = useId()
const triggerRef = ref<HTMLButtonElement | null>(null)
const rootRef = ref<HTMLElement | null>(null)
const loading = computed(() => phase.value === 'checking')
const localVersion = shallowRef('')
const currentVersion = computed(() => localVersion.value || info.value?.current_version || props.version || '')
const latestVersion = computed(() => info.value?.latest_version || '')
const hasUpdate = computed(() => info.value?.has_update ?? false)
const entryLabel = computed(() => [
  t('version.entryTitle'),
  currentVersion.value ? 'v' + currentVersion.value : '',
  hasUpdate.value ? t('version.updateAvailable') : '',
].filter(Boolean).join(' · '))
const releaseInfo = computed(() => info.value?.release_info)
const releaseUrl = computed(() => releaseInfo.value?.html_url === '#' ? '' : releaseInfo.value?.html_url || '')
const isReleaseBuild = computed(() => info.value?.supports_self_update === true)
const successKind = shallowRef<'update' | 'rollback'>('update')
const workingLabel = computed(() => {
  if (phase.value === 'restarting') return t('version.restarting')
  if (phase.value === 'interrupting') return t('version.interrupting')
  if (phase.value === 'updating') return t(successKind.value === 'rollback' ? 'version.rollingBack' : 'version.updating')
  return ''
})
const rollbackPanelOpen = shallowRef(false)
const rollbackVersions = ref<RollbackVersionInfo[]>([])
const rollbackVersionsLoading = shallowRef(false)
const rollbackVersionsError = shallowRef('')
const selectedRollbackVersion = shallowRef('')
// 常驻侧边栏：换页时收起面板；版本检查原来每次换页都会请求，改为最多每分钟一次
let lastVersionCheck = Date.now()
onLayoutPageChange(() => {
  dropdownOpen.value = false
  rollbackPanelOpen.value = false
  if (isAdmin.value && Date.now() - lastVersionCheck > 60000) {
    lastVersionCheck = Date.now()
    void system.check(false)
  }
})
const { copied, copyToClipboard } = useClipboard()
const manualTab = shallowRef<'script' | 'docker'>('script')
const manualTabs = computed(() => [
  { value: 'script' as const, label: t('version.deployScript') },
  { value: 'docker' as const, label: t('version.deployDocker') },
])
const scriptRollbackCommand = computed(() => {
  if (!selectedRollbackVersion.value) return ''
  return `curl -fsSL https://raw.githubusercontent.com/${GITHUB_REPO}/main/deploy/switch-from-sub2api.py -o /tmp/ikun2api-switch.py && sudo python3 /tmp/ikun2api-switch.py --service ikun2api --version v${selectedRollbackVersion.value}`
})
const dockerRollbackCommand = computed(() => !selectedRollbackVersion.value ? '' : [
  `# ${t('version.dockerEditCompose')}`, `image: ${DOCKER_IMAGE}:${selectedRollbackVersion.value}`, '',
  `# ${t('version.dockerRecreate')}`, 'docker compose up -d',
].join('\n'))
const activeManualCommand = computed(() => manualTab.value === 'docker' ? dockerRollbackCommand.value : scriptRollbackCommand.value)

function toggleDropdown() { dropdownOpen.value = !dropdownOpen.value }
function closeDropdown() { dropdownOpen.value = false }
async function refreshVersion(force = true) {
  if (!isAdmin.value || busy.value) return
  selectedRollbackVersion.value = ''; rollbackVersionsError.value = ''; successKind.value = 'update'
  await system.check(force)
}
async function handleUpdate() {
  if (!isAdmin.value || busy.value || !isReleaseBuild.value) return
  successKind.value = 'update'
  await system.update()
}
async function toggleRollbackPanel() {
  if (!isAdmin.value || busy.value) return
  rollbackPanelOpen.value = !rollbackPanelOpen.value
  if (rollbackPanelOpen.value && isReleaseBuild.value && !rollbackVersions.value.length) await loadRollbackVersions()
}
async function loadRollbackVersions() {
  if (!isAdmin.value || rollbackVersionsLoading.value) return
  rollbackVersionsLoading.value = true; rollbackVersionsError.value = ''
  try { rollbackVersions.value = (await getRollbackVersions()).versions || [] }
  catch (e) {
    const err = e as { response?: { data?: { message?: string } }; message?: string }
    rollbackVersionsError.value = err.response?.data?.message || err.message || t('version.loadVersionsFailed')
  } finally { rollbackVersionsLoading.value = false }
}
function selectRollbackVersion(version: string) {
  if (busy.value) return
  error.value = ''
  selectedRollbackVersion.value = selectedRollbackVersion.value === version ? '' : version
}
function formatPublishedAt(value: string): string {
  if (!value) return ''
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '' : date.toLocaleDateString()
}
async function handleRollback() {
  if (!isAdmin.value || busy.value || !selectedRollbackVersion.value || !isReleaseBuild.value) return
  successKind.value = 'rollback'
  await system.rollback(selectedRollbackVersion.value)
  if (!error.value) rollbackPanelOpen.value = false
}
async function handleRestart() {
  if (!isAdmin.value || busy.value) return
  await system.restart()
}
function handleClickOutside(event: MouseEvent) {
  if (rootRef.value && !rootRef.value.contains(event.target as Node)) closeDropdown()
}
function handleEscape(event: KeyboardEvent) {
  if (event.key !== 'Escape' || !dropdownOpen.value) return
  closeDropdown()
  if (rootRef.value?.contains(document.activeElement)) triggerRef.value?.focus()
}
onMounted(() => {
  if (isAdmin.value) {
    void getVersion().then(result => { localVersion.value = result.version }).catch(() => {})
    void system.check(false)
  }
  document.addEventListener('click', handleClickOutside)
  document.addEventListener('keydown', handleEscape)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', handleClickOutside)
  document.removeEventListener('keydown', handleEscape)
})
</script>

<template>
  <div v-if="isAdmin" ref="rootRef" class="version-entry" :class="{ 'is-rail': collapsed }">
    <button
      ref="triggerRef"
      type="button"
      class="ikun-sidebar-pinned-link version-trigger"
      :class="{ 'has-update': hasUpdate }"
      :title="entryLabel"
      :aria-label="entryLabel"
      :aria-controls="dropdownOpen ? panelId : undefined"
      :aria-expanded="dropdownOpen"
      aria-haspopup="dialog"
      @click="toggleDropdown"
    >
      <CloudDownloadOutlined class="ikun-nav-icon" aria-hidden="true" />
      <span v-if="!collapsed" class="ikun-nav-label">{{ t('version.entryTitle') }}</span>
      <span v-if="!collapsed && currentVersion" class="version-trigger-build">v{{ currentVersion }}</span>
      <span v-if="hasUpdate" class="version-trigger-dot" aria-hidden="true">
        <span class="animate-ping motion-reduce:animate-none"></span>
      </span>
    </button>

    <Transition name="version-panel">
      <section v-if="dropdownOpen" :id="panelId" class="version-panel" role="dialog" :aria-label="t('version.entryTitle')">
        <header class="version-panel-header">
          <div class="version-current">
            <span>{{ t('version.currentVersion') }}</span>
            <span class="version-number">{{ currentVersion ? `v${currentVersion}` : '—' }}</span>
          </div>
          <AntButton type="text" size="small" :loading="loading" :disabled="busy && !loading"
            :title="t('version.refresh')" :aria-label="t('version.refresh')" @click="refreshVersion()">
            <template v-if="!loading" #icon><Icon name="refresh" size="sm" /></template>
          </AntButton>
        </header>

        <div class="version-panel-body">
          <p v-if="loading" class="version-meta" role="status">{{ t('common.loading') }}</p>
          <AntAlert v-else-if="workingLabel" type="info" show-icon :message="workingLabel" role="status" />
          <template v-else-if="needRestart">
            <AntAlert v-if="error" type="error" show-icon :message="error" />
            <AntAlert v-else type="success" show-icon :message="t(successKind === 'rollback' ? 'version.rollbackComplete' : 'version.updateComplete')"
              :description="t('version.restartRequired')" />
            <AntButton type="primary" size="small" block @click="handleRestart">{{ t('version.restartNow') }}</AntButton>
          </template>
          <template v-else>
            <AntAlert v-if="error || info?.warning" :type="error ? 'error' : 'warning'"
              :message="error || info?.warning" show-icon />
            <template v-if="hasUpdate">
              <p class="version-release-status">
                {{ t('version.latestVersion') }} <span class="version-number">v{{ latestVersion }}</span>
              </p>
              <div v-if="isReleaseBuild || releaseUrl" class="version-actions">
                <AntButton v-if="isReleaseBuild" type="primary" size="small" @click="handleUpdate">
                  {{ t(error && successKind === 'update' ? 'version.retry' : 'version.updateNow') }}
                </AntButton>
                <AntButton v-if="releaseUrl" type="link" size="small"
                  :href="releaseUrl" target="_blank" rel="noopener noreferrer">{{ t('version.viewChangelog') }}</AntButton>
              </div>
              <p v-if="!isReleaseBuild" class="version-meta">{{ t('version.sourceModeHint') }}</p>
            </template>
            <p v-else-if="info && !info.warning && !error" class="version-release-status is-current">
              <Icon name="check" size="sm" aria-hidden="true" />{{ t('version.upToDate') }}
            </p>
          </template>
        </div>

        <div v-if="!busy && !needRestart" class="version-rollback">
          <AntButton type="text" size="small" class="version-rollback-trigger" :aria-expanded="rollbackPanelOpen" @click="toggleRollbackPanel">
            <span><Icon name="clock" size="sm" aria-hidden="true" />{{ t('version.rollback') }}</span>
            <Icon :name="rollbackPanelOpen ? 'chevronUp' : 'chevronDown'" size="xs" aria-hidden="true" />
          </AntButton>

          <div v-if="rollbackPanelOpen" class="version-rollback-content">
            <p v-if="!isReleaseBuild" class="version-meta">{{ t('version.rollbackSourceHint') }}</p>
            <p v-else-if="rollbackVersionsLoading" class="version-meta" role="status">{{ t('common.loading') }}</p>
            <template v-else-if="rollbackVersionsError">
              <AntAlert type="error" :message="rollbackVersionsError" show-icon />
              <AntButton size="small" @click="loadRollbackVersions">{{ t('version.retry') }}</AntButton>
            </template>
            <p v-else-if="!rollbackVersions.length" class="version-meta">{{ t('version.noRollbackVersions') }}</p>
            <template v-else>
              <p class="version-meta">{{ t('version.rollbackSelectVersion') }}</p>
              <div class="version-options">
                <AntButton v-for="item in rollbackVersions" :key="item.version" type="text" size="small"
                  class="version-option" :aria-pressed="selectedRollbackVersion === item.version" @click="selectRollbackVersion(item.version)">
                  <span class="version-number">v{{ item.version }}</span>
                  <time v-if="item.published_at" :datetime="item.published_at">{{ formatPublishedAt(item.published_at) }}</time>
                </AntButton>
              </div>
              <template v-if="selectedRollbackVersion">
                <AntAlert type="warning" show-icon :message="t('version.rollbackWarning')" />
                <AntButton danger size="small" block @click="handleRollback">
                  {{ t('version.rollbackConfirm', { version: `v${selectedRollbackVersion}` }) }}
                </AntButton>
                <details class="version-manual">
                  <summary>{{ t('version.manualRollbackCommand') }}</summary>
                  <div class="version-manual-toolbar">
                    <AntSegmented v-model:value="manualTab" size="small" :options="manualTabs" />
                    <AntButton size="small" type="text" @click="copyToClipboard(activeManualCommand)">
                      <template #icon><Icon :name="copied ? 'check' : 'copy'" size="xs" /></template>
                      {{ t(copied ? 'version.copied' : 'version.copyCommand') }}
                    </AntButton>
                  </div>
                  <code>{{ activeManualCommand }}</code>
                </details>
              </template>
            </template>
          </div>
        </div>
      </section>
    </Transition>
  </div>
</template>

<style scoped>
.version-entry { position: relative; }
.version-trigger { position: relative; width: 100%; text-align: start; }
.version-trigger.has-update { color: var(--ikun-accent); }
.version-trigger-build {
  flex: none;
  max-width: 38%;
  margin-inline-start: auto;
  overflow: hidden;
  color: var(--ikun-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.version-trigger-dot, .version-trigger-dot > span { width: 6px; height: 6px; flex: none; border-radius: 50%; background: #d98d1b; }
.version-trigger-dot > span { display: block; }
.is-rail .version-trigger-dot { position: absolute; inset-block-start: 7px; inset-inline-end: 7px; }
.version-panel {
  position: absolute;
  z-index: 55;
  inset-block-end: calc(100% + 8px);
  inset-inline-start: 0;
  width: min(320px, calc(100vw - 32px));
  max-height: min(560px, calc(100dvh - 158px));
  overflow: auto;
  overscroll-behavior: contain;
  border-radius: var(--ikun-radius, 8px);
  background: var(--ikun-panel, #fff);
  color: var(--ikun-text, #171717);
  box-shadow: 0 0 0 1px var(--ikun-line), 0 4px 12px #0002, 0 12px 24px #0002;
}
.version-panel-header, .version-current, .version-release-status, .version-actions, .version-manual-toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
}
.version-panel-header { justify-content: space-between; padding: 10px 12px; border-block-end: 1px solid var(--ikun-line); }
.version-current { font-size: 13px; }
.version-number { font-variant-numeric: tabular-nums; }
.version-panel-header .version-number { font-size: 14px; }
.version-panel-body, .version-rollback-content { display: grid; gap: 8px; padding: 10px 12px; }
.version-meta, .version-release-status { margin: 0; font-size: 12px; overflow-wrap: anywhere; }
.version-meta, .version-option time { color: var(--ikun-muted); }
.version-release-status.is-current { color: var(--ikun-healthy, #34834b); }
:global(.dark .version-release-status.is-current) { color: #7bd791; }
.version-actions { flex-wrap: wrap; }
.version-rollback { padding: 5px 6px; border-block-start: 1px solid var(--ikun-line); }
.version-rollback-trigger.ant-btn, .version-option.ant-btn { display: flex; justify-content: space-between; align-items: center; width: 100%; min-height: 30px; }
.version-rollback-trigger.ant-btn > span { display: flex; gap: 6px; align-items: center; }
.version-rollback-content { padding: 6px; }
.version-options { display: grid; gap: 2px; }
.version-option.ant-btn[aria-pressed=true] { color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 12%, var(--ikun-panel)); }
.version-option time { font-size: 11px; }
.version-panel :deep(.ant-alert) { padding: 6px 8px; font-size: 12px; overflow-wrap: anywhere; }
.version-manual { font-size: 12px; }
.version-manual summary { cursor: pointer; color: var(--ikun-muted); }
.version-manual-toolbar { justify-content: space-between; margin-block: 6px; }
.version-manual code { display: block; padding: 7px; border-radius: 4px; background: var(--ikun-surface, #8881); white-space: pre-wrap; overflow-wrap: anywhere; }
.version-panel-enter-active, .version-panel-leave-active { transition: opacity .16s ease, transform .16s ease; }
.version-panel-enter-from, .version-panel-leave-to { opacity: 0; transform: translateY(4px); }
@media (prefers-reduced-motion: reduce) {
  .version-panel-enter-active, .version-panel-leave-active { transition: none; }
}
@media (max-width: 1023px) {
  .version-panel { width: 100%; }
}
</style>
