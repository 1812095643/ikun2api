<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AccountSettingRow from './AccountSettingRow.vue'
import { claude429Fields, readClaudeRateControls, type ClaudeRateControls } from './claudeRateControls'

const { t } = useI18n()
const controls = defineModel<ClaudeRateControls>({ required: true })
const quota = 'admin.accounts.quotaControl'

function patch(changes: Partial<ClaudeRateControls>) {
  controls.value = { ...controls.value, ...changes }
}

function numberInput(value: string | number) {
  return value === '' ? null : Number(value)
}
</script>

<template>
  <AccountSettingRow :model-value="controls.enabled" @update:model-value="patch({ enabled: $event })"
    :label="t(quota + '.rpmLimit.label')" :hint="t(quota + '.rpmLimit.hint')">
    <div v-if="controls.enabled" class="account-quota-fields">
      <div>
        <label class="input-label">{{ t(quota + '.rpmLimit.baseRpm') }}</label>
        <AntInput :value="controls.base ?? ''" @update:value="patch({ base: numberInput($event) })"
          type="number" min="1" max="1000" step="1" :aria-label="t(quota + '.rpmLimit.baseRpm')"
          :placeholder="controls.oauth ? '10' : t(quota + '.rpmLimit.baseRpmPlaceholder')" />
        <p class="input-hint">{{ t(quota + (controls.oauth ? '.claudeProtection.rpmHint' : '.rpmLimit.baseRpmHint')) }}</p>
      </div>
      <div>
        <label class="input-label">{{ t(quota + '.rpmLimit.strategy') }}</label>
        <div class="flex gap-2">
          <AntButton class="account-choice" :aria-pressed="controls.strategy === 'tiered'" :title="t(quota + '.rpmLimit.strategyTieredHint')" @click="patch({ strategy: 'tiered' })">{{ t(quota + '.rpmLimit.strategyTiered') }}</AntButton>
          <AntButton class="account-choice" :aria-pressed="controls.strategy === 'sticky_exempt'" :title="t(quota + '.rpmLimit.strategyStickyExemptHint')" @click="patch({ strategy: 'sticky_exempt' })">{{ t(quota + '.rpmLimit.strategyStickyExempt') }}</AntButton>
        </div>
      </div>
      <div v-if="controls.strategy === 'tiered'">
        <label class="input-label">{{ t(quota + '.rpmLimit.stickyBuffer') }}</label>
        <AntInput :value="controls.buffer ?? ''" @update:value="patch({ buffer: numberInput($event) })"
          type="number" min="1" step="1" :aria-label="t(quota + '.rpmLimit.stickyBuffer')"
          :placeholder="t(quota + (controls.oauth ? '.claudeProtection.auto' : '.rpmLimit.stickyBufferPlaceholder'))" />
        <p class="input-hint">{{ t(quota + (controls.oauth ? '.claudeProtection.bufferHint' : '.rpmLimit.stickyBufferHint')) }}</p>
      </div>
    </div>
  </AccountSettingRow>
  <AccountSettingRow v-if="controls.oauth" :label="t(quota + '.claudeProtection.title')" :hint="t(quota + '.claudeProtection.hint')">
    <template #action>
      <AntButton type="link" size="small" @click="controls = readClaudeRateControls(true)">{{ t(quota + '.claudeProtection.recommend') }}</AntButton>
    </template>
    <div class="account-quota-fields">
      <div v-for="field in claude429Fields" :key="field.key">
        <label class="input-label">{{ t(quota + '.claudeProtection.' + field.label) }}</label>
        <AntInput :value="controls[field.key] ?? ''" type="number" min="1" :max="field.max" step="1"
          :aria-label="t(quota + '.claudeProtection.' + field.label)" :placeholder="String(field.initial)"
          @update:value="patch({ [field.key]: numberInput($event) })"
          @blur="controls[field.key] == null && patch({ [field.key]: field.initial })" />
      </div>
    </div>
    <p class="input-hint">{{ t(quota + '.claudeProtection.summary', {
      window: controls.claude_429_window_minutes ?? 5,
      threshold: controls.claude_429_threshold ?? 2,
      cooldown: controls.claude_429_cooldown_minutes ?? 5
    }) }}</p>
  </AccountSettingRow>
</template>
