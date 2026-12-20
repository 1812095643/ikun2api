<script setup lang="ts">
import { computed, defineAsyncComponent, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { SettingOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntConfigProvider from 'ant-design-vue/es/config-provider'
import AntSegmented from 'ant-design-vue/es/segmented'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAppStore } from '@/stores/app'
import '@/styles/admin-audit.css'

const RiskControlView = defineAsyncComponent(() => import('./RiskControlView.vue'))
const PromptAuditView = defineAsyncComponent(() => import('@/features/prompt-audit/PromptAuditView.vue'))
const UserRequestAuditView = defineAsyncComponent(() => import('./UserRequestAuditView.vue'))
const AuditPolicyDrawer = defineAsyncComponent(() => import('@/components/admin/business/AuditPolicyDrawer.vue'))
const auditTheme = { token: { fontSize: 14, fontSizeSM: 12, fontSizeLG: 16 } }

const { t } = useI18n()
const app = useAppStore()
const route = useRoute()
const router = useRouter()
const riskAvailable = computed(() => !(app.publicSettingsLoaded && app.cachedPublicSettings?.risk_control_enabled === false))
const tabs = computed(() => [
  ...(riskAvailable.value ? [
    { value: 'moderation', label: t('nav.contentModeration') },
    { value: 'prompt', label: t('nav.promptAudit') },
  ] : []),
  { value: 'requests', label: t('admin.securityAudit.requests') },
  ...(riskAvailable.value ? [{ value: 'models', label: t('admin.securityAudit.models') }] : []),
])
const activeTab = computed(() => tabs.value.find(tab => tab.value === route.query.tab)?.value ?? tabs.value[0].value)
const policyOpen = computed(() => route.query.panel === 'policy')
const visited = reactive(new Set<string>())
watch(activeTab, tab => visited.add(tab), { immediate: true })

function selectTab(value: string | number) {
  if (value === activeTab.value || !tabs.value.some(tab => tab.value === value)) return
  void router.push({ name: 'AdminSecurityAudit', query: { tab: String(value) } })
}

function setPolicyOpen(open: boolean) {
  const query = { ...route.query }
  if (open) query.panel = 'policy'
  else delete query.panel
  void router.replace({ query, hash: route.hash })
}
</script>

<template>
  <AppLayout>
    <AntConfigProvider :theme="auditTheme">
      <div class="audit-workspace">
        <nav class="audit-surface audit-toolbar audit-workspace-tabs" :aria-label="t('nav.securityAudit')">
          <AntSegmented :value="activeTab" class="ikun-page-switcher audit-scroll-tabs" :options="tabs"
            :aria-label="t('nav.securityAudit')" @update:value="selectTab" />
          <AntButton class="audit-toolbar-end" aria-haspopup="dialog" @click="setPolicyOpen(true)">
            <template #icon><SettingOutlined aria-hidden="true" /></template>{{ t('admin.securityAudit.policy.entry') }}
          </AntButton>
        </nav>
        <AntAlert v-if="activeTab === 'models'" type="info" show-icon :message="t('admin.securityAudit.modelScope')" />
        <RiskControlView v-if="riskAvailable && (visited.has('moderation') || visited.has('models'))"
          v-show="activeTab === 'moderation' || activeTab === 'models'" :settings-mode="activeTab === 'models'" :active="activeTab === 'moderation' || activeTab === 'models'" />
        <PromptAuditView v-if="riskAvailable && (visited.has('prompt') || visited.has('models'))"
          v-show="activeTab === 'prompt' || activeTab === 'models'" :settings-mode="activeTab === 'models'" :active="activeTab === 'prompt' || activeTab === 'models'" />
        <UserRequestAuditView v-if="visited.has('requests')" v-show="activeTab === 'requests'" :active="activeTab === 'requests'" />
        <AuditPolicyDrawer v-if="policyOpen" @close="setPolicyOpen(false)" />
      </div>
    </AntConfigProvider>
  </AppLayout>
</template>
