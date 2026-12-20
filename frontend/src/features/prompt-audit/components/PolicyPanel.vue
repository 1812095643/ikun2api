<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntRadio from 'ant-design-vue/es/radio'
import type { PromptAuditDraft, PromptAuditGroup } from '../types'
import { cloneData, SCANNER_CATALOG } from '../viewModel'

const props = defineProps<{ draft: PromptAuditDraft; groups: PromptAuditGroup[]; disabled?: boolean }>()
const emit = defineEmits<{ (event: 'update:draft', value: PromptAuditDraft): void }>()
const { t } = useI18n()
const groupSearch = ref('')
const AntRadioGroup = AntRadio.Group
const AntRadioButton = AntRadio.Button

const filteredGroups = computed(() => {
  const query = groupSearch.value.trim().toLowerCase()
  if (!query) return props.groups
  return props.groups.filter((group) => `${group.name} ${group.id} ${group.platform}`.toLowerCase().includes(query))
})
const knownGroupIds = computed(() => new Set(props.groups.map((group) => group.id)))
const missingGroupIds = computed(() => props.draft.group_ids.filter((id) => !knownGroupIds.value.has(id)))

function patch(value: Partial<PromptAuditDraft>) {
  emit('update:draft', { ...cloneData(props.draft), ...value })
}
function toggleGroup(id: number) {
  const selected = new Set(props.draft.group_ids)
  if (selected.has(id)) selected.delete(id)
  else selected.add(id)
  patch({ group_ids: [...selected].sort((a, b) => a - b) })
}
function toggleScanner(id: string) {
  const selected = new Set(props.draft.scanners)
  if (selected.has(id)) selected.delete(id)
  else selected.add(id)
  patch({ scanners: SCANNER_CATALOG.map((item) => item.id).filter((item) => selected.has(item)) })
}
function scannerLabel(id: string): string {
  return t(`admin.promptAudit.scanners.${id}`)
}
</script>

<template>
  <section class="audit-section">
    <h3>{{ t('admin.promptAudit.policy.title') }}</h3>
    <div class="audit-section">
      <div class="audit-actions">
        <span>{{ t('admin.promptAudit.policy.scope') }}</span>
        <AntRadioGroup :value="draft.all_groups ? 'all' : 'selected'" :disabled="disabled"
          @update:value="value => patch(value === 'all' ? { all_groups: true, group_ids: [] } : { all_groups: false })">
          <AntRadioButton value="all">{{ t('admin.promptAudit.policy.allGroups') }}</AntRadioButton>
          <AntRadioButton value="selected">{{ t('admin.promptAudit.policy.selectedGroups') }}</AntRadioButton>
        </AntRadioGroup>
      </div>
      <div v-if="!draft.all_groups" class="audit-section">
        <AntInput v-model:value="groupSearch" allow-clear :disabled="disabled"
          :placeholder="t('admin.promptAudit.policy.searchGroups')" :aria-label="t('admin.promptAudit.policy.searchGroups')" />
        <div class="audit-checkbox-list">
          <AntCheckbox v-for="group in filteredGroups" :key="group.id" :checked="draft.group_ids.includes(group.id)" :disabled="disabled" @change="toggleGroup(group.id)">
            <span class="audit-wrap">{{ group.name }}</span> <small class="audit-form-note">{{ group.platform }} · {{ group.status }}</small>
          </AntCheckbox>
          <p v-if="!filteredGroups.length" class="audit-form-note">{{ t('admin.promptAudit.policy.noGroups') }}</p>
        </div>
        <AntAlert v-if="missingGroupIds.length" type="warning" show-icon :message="t('admin.promptAudit.policy.missingGroups') + ': ' + missingGroupIds.join(', ')" />
        <small class="audit-form-note">{{ t('admin.promptAudit.policy.selectedCount', { count: draft.group_ids.length }) }}</small>
      </div>
    </div>
    <fieldset class="audit-section">
      <legend>{{ t('admin.promptAudit.policy.scanners') }}</legend>
      <div class="audit-checkbox-list">
        <AntCheckbox v-for="scanner in SCANNER_CATALOG" :key="scanner.id" :checked="draft.scanners.includes(scanner.id)"
          :disabled="disabled" :aria-label="scannerLabel(scanner.id)" @change="toggleScanner(scanner.id)">{{ scannerLabel(scanner.id) }}</AntCheckbox>
      </div>
    </fieldset>
    <div class="audit-fields">
      <label class="audit-field">
        <span>{{ t('admin.promptAudit.policy.workerCount') }}</span>
        <AntInput :value="draft.worker_count" type="number" :min="1" :max="32" :disabled="disabled"
          :aria-label="t('admin.promptAudit.policy.workerCount')" @update:value="patch({ worker_count: Number($event) })" />
      </label>
      <label class="audit-field">
        <span>{{ t('admin.promptAudit.policy.queueCapacity') }}</span>
        <AntInput :value="draft.queue_capacity" type="number" :min="1" :max="100000" :disabled="disabled"
          :aria-label="t('admin.promptAudit.policy.queueCapacity')" @update:value="patch({ queue_capacity: Number($event) })" />
      </label>
    </div>
    <p class="audit-form-note">{{ t('admin.promptAudit.policy.strategyHint') }}</p>
  </section>
</template>
