<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { CloseOutlined, InboxOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntForm from 'ant-design-vue/es/form'
import AntImage from 'ant-design-vue/es/image'
import AntInput from 'ant-design-vue/es/input'
import AntProgress from 'ant-design-vue/es/progress'
import AntTag from 'ant-design-vue/es/tag'
import { UploadDragger } from 'ant-design-vue/es/upload'
import type { FileType } from 'ant-design-vue/es/upload/interface'
import { useRiskControlWorkspace } from './useRiskControl'

const { t } = useI18n()
const {
  configForm, apiKeyTesting, moderationTestPrompt, moderationTestImages, moderationTestResult, moderationScoreRows,
  moderationImageReading, addModerationTestFiles, handleModerationImagePaste, removeModerationTestImage,
  clearModerationTestInput, moderationCategoryLabel, engineLabel, percent, saving,
} = useRiskControlWorkspace()
const AntFormItem = AntForm.Item
const AntTextarea = AntInput.TextArea

function collectFiles(file: FileType, files: FileType[]) {
  if (files[0] === file) void addModerationTestFiles(files)
  // 这里只在浏览器内预览，点击试跑时才沿用原有测试接口发送。
  return false
}

function scorePercent(value: number) {
  return Number.isFinite(value) ? Math.min(100, Math.max(0, Number((value * 100).toFixed(1)))) : 0
}
</script>

<template>
  <div class="moderation-trial" @paste="handleModerationImagePaste">
    <div class="moderation-fields moderation-fields-trial">
      <AntFormItem :label="t('admin.riskControl.trialPrompt')" html-for="moderation-trial-prompt">
        <AntTextarea id="moderation-trial-prompt" v-model:value="moderationTestPrompt" :auto-size="{ minRows: 3, maxRows: 6 }"
          :placeholder="t('admin.riskControl.auditTestPromptPlaceholder')" />
      </AntFormItem>
      <AntFormItem :label="t('admin.riskControl.auditTestImages')">
        <UploadDragger :file-list="[]" :show-upload-list="false" :before-upload="collectFiles" multiple accept="image/*"
          :disabled="saving || apiKeyTesting || moderationImageReading" class="moderation-test-upload">
          <InboxOutlined aria-hidden="true" />
          <span>{{ t('admin.riskControl.addAuditTestImage') }}</span>
        </UploadDragger>
      </AntFormItem>
    </div>
    <div class="moderation-section-heading">
      <p class="audit-form-note">{{ t(configForm.engine === 'cloudflare' ? 'admin.riskControl.cloudflareImagesHint' : 'admin.riskControl.auditTestImagesHint') }}</p>
      <AntButton v-if="moderationTestPrompt || moderationTestImages.length || moderationTestResult" type="text" size="small" @click="clearModerationTestInput">
        {{ t('admin.riskControl.clearAuditTest') }}
      </AntButton>
    </div>
    <p class="audit-form-note">{{ t('admin.riskControl.trialImagePrivacy') }}</p>
    <div v-if="moderationTestImages.length" class="audit-actions" data-test="moderation-trial-images">
      <div v-for="(image, index) in moderationTestImages" :key="index" class="moderation-image">
        <AntImage :src="image" :alt="t('admin.riskControl.auditTestImages') + ' ' + (index + 1)" :width="48" :height="48" :preview="false" />
        <AntButton size="small" type="text" :aria-label="t('common.remove') + ' ' + (index + 1)" @click="removeModerationTestImage(index)">
          <template #icon><CloseOutlined /></template>
        </AntButton>
      </div>
    </div>
    <section v-if="moderationTestResult" class="audit-section" data-test="moderation-trial-result">
      <div class="moderation-section-heading">
        <h3>{{ t('admin.riskControl.auditTestResult') }}</h3>
        <AntTag :color="moderationTestResult.flagged ? 'error' : 'success'">
          {{ t(moderationTestResult.flagged ? 'admin.riskControl.auditTestFlagged' : 'admin.riskControl.auditTestPassed') }}
        </AntTag>
      </div>
      <p class="audit-form-note">
        {{ t('admin.riskControl.auditTestHighest', { category: moderationCategoryLabel(moderationTestResult.highest_category, moderationTestResult.engine_meta?.category_names), score: percent(moderationTestResult.highest_score) }) }}
      </p>
      <p v-if="moderationTestResult.engine_meta" class="audit-form-note audit-wrap" data-test="audit-test-engine-meta">
        {{ engineLabel(moderationTestResult.engine_meta.engine) }} · {{ moderationTestResult.engine_meta.model }} · {{ moderationTestResult.engine_meta.rules_version }}
        <template v-if="moderationTestResult.engine_meta.audited_images !== undefined"> · {{ t('admin.riskControl.auditedImages', { count: moderationTestResult.engine_meta.audited_images }) }}</template>
        <template v-if="moderationTestResult.engine_meta.skipped_images"> · {{ t('admin.riskControl.skippedImages', { count: moderationTestResult.engine_meta.skipped_images }) }}</template>
      </p>
      <div class="moderation-score">
        <span>{{ t('admin.riskControl.auditTestComposite') }}</span>
        <AntProgress :percent="scorePercent(moderationTestResult.composite_score)" size="small" :status="moderationTestResult.flagged ? 'exception' : 'normal'" />
      </div>
      <div v-if="moderationScoreRows.length" class="moderation-score-list">
        <div v-for="score in moderationScoreRows" :key="score.category" class="moderation-score">
          <span class="audit-wrap">{{ moderationCategoryLabel(score.category, moderationTestResult.engine_meta?.category_names) }}</span>
          <AntProgress :percent="scorePercent(score.score)" size="small" :show-info="false" :status="score.hit ? 'exception' : 'normal'" />
          <span class="audit-form-note audit-numeric">{{ percent(score.score) }} / {{ percent(score.threshold) }}</span>
        </div>
      </div>
    </section>
  </div>
</template>
