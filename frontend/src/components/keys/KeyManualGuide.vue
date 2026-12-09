<script setup lang="ts">
import { computed, h } from 'vue'
import { useI18n } from 'vue-i18n'
import AntSteps from 'ant-design-vue/es/steps'
import { ExportOutlined } from '@ant-design/icons-vue'

const props = defineProps<{ client: string; request?: boolean }>()
const { t } = useI18n()
const clients: Record<string, { name: string; docs: string; command: string }> = {
  claude: { name: 'Claude Code', docs: 'https://docs.anthropic.com/en/docs/claude-code', command: 'claude' },
  codex: { name: 'Codex CLI', docs: 'https://developers.openai.com/codex/', command: 'codex' },
  'codex-ws': { name: 'Codex CLI', docs: 'https://developers.openai.com/codex/', command: 'codex' },
  gemini: { name: 'Gemini CLI', docs: 'https://github.com/google-gemini/gemini-cli', command: 'gemini' },
  opencode: { name: 'OpenCode', docs: 'https://opencode.ai/docs/', command: 'opencode' },
  grok: { name: 'Grok CLI', docs: 'https://docs.x.ai/', command: 'grok' },
}
const client = computed(() => clients[props.client])
const items = computed(() => [
  { key: 'install', title: t(props.request ? 'keys.access.prepareRequest' : 'keys.access.installClient'),
    description: h('div', [
      h('p', t(props.request ? 'keys.access.requestStepInstall' : 'keys.access.cliStepInstall', { app: client.value?.name ?? '' })),
      client.value && h('a', { href: client.value.docs, target: '_blank', rel: 'noopener noreferrer' },
        [t('keys.access.officialGuide', { app: client.value.name }), h(ExportOutlined, { 'aria-hidden': 'true' })]),
    ]) },
  { key: 'configure', title: t('keys.access.applyConfiguration'),
    description: t(props.request ? 'keys.access.requestStepConfigure' : 'keys.access.cliStepConfigure') },
  { key: 'verify', title: t('keys.access.verifyConnection'), description: h('div', [
    h('p', t('keys.access.cliStepVerify')),
    client.value && h('p', { class: 'keys-guide-launch' }, [t('keys.access.launchClient'), h('code', client.value.command)]),
  ]) },
])
</script>

<template>
  <AntSteps class="keys-manual-guide" direction="vertical" size="small" :current="-1" :items="items" />
</template>

<style scoped>
.keys-manual-guide { margin-block: 14px 18px; }
.keys-manual-guide :deep(.ant-steps-item-title) { color: var(--ikun-text) !important; font-size: 13px; font-weight: 500; }
.keys-manual-guide :deep(.ant-steps-item-description) { padding-block-end: 14px; color: var(--ikun-muted) !important; font-size: 12px; line-height: 1.8; }
.keys-manual-guide :deep(.ant-steps-item-icon) { background: var(--ikun-nav-hover); border-color: var(--ikun-line); }
.keys-manual-guide :deep(.ant-steps-item-tail::after) { background: var(--ikun-line) !important; }
.keys-manual-guide p { margin: 0; }
.keys-manual-guide a { display: inline-flex; align-items: center; gap: 5px; color: var(--ikun-accent); }
.keys-manual-guide a:hover { text-decoration: underline; }
.keys-guide-launch { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-block-start: 4px !important; }
.keys-guide-launch code { padding: 0 6px; border: 1px solid var(--ikun-line); border-radius: 4px; background: var(--ikun-nav-hover); color: var(--ikun-text); }
</style>
