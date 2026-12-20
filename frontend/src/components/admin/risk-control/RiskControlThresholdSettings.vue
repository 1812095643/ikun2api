<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { DeleteOutlined, PlusOutlined, UndoOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntForm from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntTag from 'ant-design-vue/es/tag'
import { useRiskControlWorkspace } from './useRiskControl'

const { t } = useI18n()
const { configForm, engineLabel, riskThresholdRows, addCustomCategory, resetRiskThresholds, moderationCategoryLabel, formatThresholdPercent } = useRiskControlWorkspace()
const AntFormItem = AntForm.Item
const AntTextarea = AntInput.TextArea

function setThreshold(category: string, value: number | string | null) {
  if (value == null || value === '' || !Number.isFinite(Number(value))) return
  configForm.thresholds[category] = Number(value)
}
</script>

<template>
  <section class="audit-section">
    <div class="moderation-section-heading">
      <div class="audit-actions">
        <h3>{{ t('admin.riskControl.riskThresholds') }}</h3>
        <AntTag>{{ engineLabel(configForm.engine) }}</AntTag>
      </div>
      <AntButton @click="resetRiskThresholds">
        <template #icon><UndoOutlined /></template>{{ t('admin.riskControl.riskThresholdReset') }}
      </AntButton>
    </div>
    <AntAlert v-if="configForm.engine !== 'openai'" type="info" show-icon
      :message="t(configForm.engine === 'cloudflare' ? 'admin.riskControl.cloudflareThresholds' : 'admin.riskControl.typeSafeThresholds')"
      :data-test="configForm.engine === 'cloudflare' ? 'audit-cloudflare-threshold-notice' : undefined">
      <template #description><span data-test="audit-probe-notice">{{ t('admin.riskControl.probeDetectionHint') }}</span></template>
    </AntAlert>
    <p v-else class="audit-form-note">{{ t('admin.riskControl.riskThresholdsHint') }}</p>
    <div class="moderation-fields moderation-fields-threshold">
      <AntFormItem v-for="row in riskThresholdRows" :key="row.category" :label="moderationCategoryLabel(row.category)"
        :html-for="'risk-threshold-' + row.category" :extra="t('admin.riskControl.riskThresholdDefault', { value: formatThresholdPercent(row.defaultValue) })">
        <AntInputNumber :id="'risk-threshold-' + row.category" :data-test="'risk-threshold-' + row.category"
          :value="row.value" :min="0" :max="100" :step="0.1" addon-after="%" @update:value="setThreshold(row.category, $event)" />
      </AntFormItem>
    </div>
  </section>

  <section v-if="configForm.engine !== 'openai'" class="audit-section" data-test="custom-categories">
    <div class="moderation-section-heading">
      <h3>{{ t('admin.riskControl.customCategories') }}</h3>
      <AntButton data-test="add-custom-category" @click="addCustomCategory">
        <template #icon><PlusOutlined /></template>{{ t('admin.riskControl.addCustomCategory') }}
      </AntButton>
    </div>
    <p class="audit-form-note">{{ t('admin.riskControl.customCategoriesHint') }}</p>
    <div v-for="(category, index) in configForm.custom_categories" :key="category.id" class="moderation-category-row" data-test="custom-category">
      <div class="moderation-fields moderation-fields-category">
        <AntFormItem :label="t('admin.riskControl.customCategoryName')" :html-for="category.id + '-name'">
          <AntInput :id="category.id + '-name'" v-model:value="category.name" data-test="custom-category-name" />
        </AntFormItem>
        <AntFormItem :label="t('admin.riskControl.riskThresholdPercent')" :html-for="category.id + '-threshold'">
          <AntInputNumber :id="category.id + '-threshold'" :value="Number((category.threshold * 100).toFixed(4))"
            data-test="custom-category-threshold" :min="0" :max="100" :step="0.1" addon-after="%"
            @update:value="$event != null && $event !== '' && (category.threshold = Number($event) / 100)" />
        </AntFormItem>
      </div>
      <AntFormItem :label="t('admin.riskControl.customCategoryInstructions')" :html-for="category.id + '-instructions'">
        <AntTextarea :id="category.id + '-instructions'" v-model:value="category.instructions" data-test="custom-category-instructions"
          :auto-size="{ minRows: 2, maxRows: 6 }" :placeholder="t('admin.riskControl.customCategoryPlaceholder')" />
      </AntFormItem>
      <div class="moderation-section-heading">
        <AntCheckbox v-model:checked="category.enforce">{{ t('admin.riskControl.customCategoryEnforce') }}</AntCheckbox>
        <AntButton type="text" danger size="small" data-test="remove-custom-category" @click="configForm.custom_categories.splice(index, 1)">
          <template #icon><DeleteOutlined /></template>{{ t('common.delete') }}
        </AntButton>
      </div>
    </div>
  </section>
</template>
