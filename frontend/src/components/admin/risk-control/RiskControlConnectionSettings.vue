<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntForm from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import { useRiskControlWorkspace } from './useRiskControl'

const { t } = useI18n()
const {
  configForm, activeEngineDraft, savedEngine, engineOptions, engineDefaults, engineLabel,
  modeOptions, modeDescription, proxyOptions, switchEngine,
} = useRiskControlWorkspace()
const AntFormItem = AntForm.Item
</script>

<template>
  <section class="audit-section moderation-mode">
    <div class="moderation-fields moderation-fields-two">
      <AntFormItem :label="t('admin.riskControl.enabled')" html-for="moderation-enabled" :extra="t('admin.riskControl.enabledHint')">
        <AntSwitch id="moderation-enabled" v-model:checked="configForm.enabled" :aria-label="t('admin.riskControl.enabled')" />
      </AntFormItem>
      <AntFormItem :label="t('admin.riskControl.mode')" html-for="moderation-mode" :extra="modeDescription(configForm.mode)">
        <AntSelect id="moderation-mode" v-model:value="configForm.mode" :options="modeOptions" />
      </AntFormItem>
    </div>
  </section>

  <section class="audit-section">
    <div class="moderation-section-heading">
      <h3>{{ t('admin.riskControl.modelConnection') }}</h3>
      <div class="audit-actions">
        <AntTag :color="activeEngineDraft !== savedEngine ? 'warning' : 'default'">
          {{ t(activeEngineDraft !== savedEngine ? 'admin.securityAudit.engineWillRun' : 'admin.riskControl.activeEngine', { engine: engineLabel(activeEngineDraft) }) }}
        </AntTag>
        <AntButton v-if="activeEngineDraft !== configForm.engine" size="small" @click="activeEngineDraft = configForm.engine">
          {{ t('admin.securityAudit.useEngine') }}
        </AntButton>
      </div>
    </div>
    <div class="moderation-fields moderation-fields-two">
      <AntFormItem :label="t('admin.securityAudit.editingEngine')" html-for="moderation-engine-editor">
        <AntSelect id="moderation-engine-editor" data-test="audit-engine-select" :value="configForm.engine" :options="engineOptions" @update:value="switchEngine" />
      </AntFormItem>
      <AntFormItem :label="t('admin.riskControl.model')" html-for="moderation-model">
        <AntInput id="moderation-model" v-model:value.trim="configForm.model" data-test="audit-model"
          :readonly="configForm.engine === 'cloudflare'" :placeholder="engineDefaults[configForm.engine].model" />
      </AntFormItem>
      <AntFormItem :label="t('admin.riskControl.baseUrl')" html-for="moderation-base-url">
        <AntInput id="moderation-base-url" v-model:value.trim="configForm.base_url" data-test="audit-base-url" type="url"
          :placeholder="engineDefaults[configForm.engine].base_url" />
      </AntFormItem>
      <AntFormItem :label="t('admin.riskControl.proxy')" html-for="moderation-proxy" :extra="t('admin.riskControl.proxyHint')">
        <AntSelect id="moderation-proxy" show-search option-filter-prop="label"
          :value="configForm.proxy_id ?? 0" :options="proxyOptions" @change="configForm.proxy_id = Number($event) || null" />
      </AntFormItem>
      <template v-if="configForm.engine === 'cloudflare'">
        <AntFormItem :label="t('admin.riskControl.cloudflareAccountId')" html-for="audit-cloudflare-account-id" :extra="t('admin.riskControl.cloudflareAccountHint')">
          <AntInput id="audit-cloudflare-account-id" v-model:value.trim="configForm.cloudflare_account_id" data-test="audit-cloudflare-account-id" autocomplete="off" />
        </AntFormItem>
        <AntFormItem :label="t('admin.riskControl.cloudflareGatewayId')" html-for="audit-cloudflare-gateway-id" :extra="t('admin.riskControl.cloudflareGatewayHint')">
          <AntInput id="audit-cloudflare-gateway-id" v-model:value.trim="configForm.cloudflare_gateway_id" data-test="audit-cloudflare-gateway-id" autocomplete="off" />
        </AntFormItem>
      </template>
    </div>
    <div class="moderation-fields moderation-fields-three">
      <AntFormItem :label="t('admin.riskControl.timeoutMs')" html-for="moderation-timeout">
        <AntInputNumber id="moderation-timeout" v-model:value="configForm.timeout_ms" :min="500" :max="30000" :step="100" :precision="0" />
      </AntFormItem>
      <AntFormItem :label="t('admin.riskControl.retryCount')" html-for="moderation-retries">
        <AntInputNumber id="moderation-retries" v-model:value="configForm.retry_count" :min="0" :max="5" :precision="0" />
      </AntFormItem>
      <AntFormItem :label="t('admin.riskControl.sampleRate')" html-for="moderation-sample-rate">
        <AntInputNumber id="moderation-sample-rate" v-model:value="configForm.sample_rate" :min="0" :max="100" :precision="0" addon-after="%" />
      </AntFormItem>
    </div>
    <AntAlert v-if="configForm.engine === 'typesafe'" type="info" show-icon :message="t('admin.riskControl.typeSafeNotice')" />
    <AntAlert v-else-if="configForm.engine === 'cloudflare'" type="info" show-icon data-test="audit-cloudflare-notice" :message="t('admin.riskControl.cloudflareNotice')" />
  </section>
</template>
