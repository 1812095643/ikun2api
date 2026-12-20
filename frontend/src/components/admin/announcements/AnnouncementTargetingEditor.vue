<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { DeleteOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import { adminAPI } from '@/api/admin'
import type { AdminGroup, AnnouncementCondition as Condition, AnnouncementOperator, AnnouncementTargeting } from '@/types'

const targeting = defineModel<AnnouncementTargeting>({ required: true })
const { t } = useI18n()
const MAX_RULES = 50
const groups = computed(() => targeting.value.any_of ?? [])
const custom = computed(() => groups.value.length > 0)
const needsPackages = computed(() => groups.value.some(group => group.all_of?.some(condition => condition.type === 'subscription')))
const packageGroups = ref<AdminGroup[]>()
const packagesLoading = ref(false)
const packagesUnavailable = ref(false)
const choices = computed(() => [
  { value: 'all', label: t('admin.announcements.form.targetingAll') },
  { value: 'custom', label: t('admin.announcements.form.targetingCustom') },
])
const types = computed(() => [
  { value: 'subscription', label: t('admin.announcements.form.conditionSubscription') },
  { value: 'balance', label: t('admin.announcements.form.conditionBalance') },
])
const operators = (['gte', 'gt', 'lte', 'lt', 'eq'] as const)
const operatorOptions = computed(() => operators.map(value => ({
  value, label: t('admin.announcements.operators.' + value),
})))
const packageOptions = computed(() => {
  const labels = new Map(packageGroups.value?.map(group => [group.id, group.name]))
  for (const group of groups.value) {
    for (const condition of group.all_of ?? []) {
      for (const id of condition.group_ids ?? []) {
        if (!labels.has(id)) labels.set(id, t('admin.announcements.form.packageReference', { id }))
      }
    }
  }
  return Array.from(labels, ([value, label]) => ({ value, label }))
})

async function loadPackages() {
  if (packagesLoading.value || packageGroups.value) return
  packagesLoading.value = true
  packagesUnavailable.value = false
  try {
    const available = await adminAPI.groups.getAll()
    packageGroups.value = (available ?? []).filter(group => group.subscription_type === 'subscription')
  } catch {
    packagesUnavailable.value = true
  } finally {
    packagesLoading.value = false
  }
}
watch(needsPackages, value => { if (value) void loadPackages() }, { immediate: true })

const subscription = (): Condition => ({ type: 'subscription', operator: 'in', group_ids: [] })
let savedRules: AnnouncementTargeting['any_of']

function setMode(value: string | number) {
  if (value === 'all' && custom.value) {
    savedRules = groups.value
    targeting.value = { any_of: [] }
  } else if (value === 'custom' && !custom.value) {
    targeting.value = { any_of: savedRules ?? [{ all_of: [subscription()] }] }
  }
}

function updateGroup(index: number, next: Condition[]) {
  targeting.value = { any_of: groups.value.map((group, i) => i === index ? { all_of: next } : group) }
}

function setCondition(groupIndex: number, conditionIndex: number, condition: Condition) {
  const conditions = groups.value[groupIndex]?.all_of ?? []
  updateGroup(groupIndex, conditions.map((current, i) => i === conditionIndex ? condition : current))
}

function setType(groupIndex: number, conditionIndex: number, type: string) {
  setCondition(groupIndex, conditionIndex, type === 'balance'
    ? { type: 'balance', operator: 'gte', value: 0 }
    : subscription())
}

function setPackages(groupIndex: number, conditionIndex: number, ids: unknown) {
  if (Array.isArray(ids)) {
    setCondition(groupIndex, conditionIndex, { ...subscription(), group_ids: ids.filter((id): id is number => typeof id === 'number') })
  }
}

function setOperator(groupIndex: number, conditionIndex: number, condition: Condition, value: AnnouncementOperator) {
  setCondition(groupIndex, conditionIndex, { ...condition, operator: value })
}

function setBalance(groupIndex: number, conditionIndex: number, condition: Condition, value: number | string | null) {
  const parsed = value == null || value === '' ? NaN : Number(value)
  setCondition(groupIndex, conditionIndex, { ...condition, value: Number.isFinite(parsed) ? parsed : undefined })
}

function addGroup() {
  if (groups.value.length < MAX_RULES) targeting.value = { any_of: [...groups.value, { all_of: [subscription()] }] }
}

function removeGroup(index: number) {
  // 切换到全部用户必须显式操作，删除最后一组不能扩大投放范围。
  if (groups.value.length > 1) targeting.value = { any_of: groups.value.filter((_, i) => i !== index) }
}

function addCondition(index: number, conditions: Condition[] = []) {
  if (conditions.length < MAX_RULES) updateGroup(index, [...conditions, subscription()])
}

function removeCondition(groupIndex: number, conditionIndex: number, conditions: Condition[]) {
  if (conditions.length > 1) updateGroup(groupIndex, conditions.filter((_, i) => i !== conditionIndex))
}
</script>

<template>
  <div class="announcement-targeting">
    <div class="announcement-section-heading">
      <h3 id="announcement-targeting-label">{{ t('admin.announcements.form.targetingMode') }}</h3>
      <AntSegmented size="small" :value="custom ? 'custom' : 'all'" :options="choices"
        aria-labelledby="announcement-targeting-label" @change="setMode" />
    </div>
    <div v-if="custom" class="announcement-target-rules">
      <p class="announcement-caption">{{ t('admin.announcements.form.targetingLogic') }}</p>
      <AntAlert v-if="needsPackages && packagesUnavailable" type="warning" show-icon
        :message="t('admin.announcements.form.packagesUnavailable')">
        <template #action><AntButton size="small" type="link" @click="loadPackages">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
      <div v-for="(group, groupIndex) in groups" :key="groupIndex" class="announcement-rule">
        <div class="announcement-rule-heading">
          <span>{{ t('admin.announcements.form.ruleGroup', { index: groupIndex + 1 }) }}</span>
          <AntButton v-if="groups.length > 1" type="text" size="small" danger @click="removeGroup(groupIndex)">
            {{ t('admin.announcements.form.removeGroup') }}
          </AntButton>
        </div>
        <div v-for="(condition, index) in group.all_of" :key="index" class="announcement-condition">
          <AntSelect :value="condition.type" :options="types" :aria-label="t('admin.announcements.form.conditionType')"
            @update:value="value => setType(groupIndex, index, String(value))" />
          <AntSelect v-if="condition.type === 'subscription'" mode="multiple" option-filter-prop="label"
            :value="condition.group_ids ?? []" :options="packageOptions" :loading="packagesLoading" :max-tag-count="2"
            :placeholder="t('admin.announcements.form.selectPackages')" :aria-label="t('admin.announcements.form.selectPackages')"
            @update:value="value => setPackages(groupIndex, index, value)" />
          <div v-else class="announcement-balance-condition">
            <AntSelect :value="condition.operator" :options="operatorOptions" :aria-label="t('admin.announcements.form.operator')"
              @update:value="value => setOperator(groupIndex, index, condition, value as AnnouncementOperator)" />
            <AntInputNumber :value="condition.value" :controls="false"
              :placeholder="t('admin.announcements.form.balanceValue')" :aria-label="t('admin.announcements.form.balanceValue')"
              @update:value="value => setBalance(groupIndex, index, condition, value)" />
          </div>
          <AntButton v-if="(group.all_of?.length ?? 0) > 1" type="text" danger class="announcement-condition-remove"
            :title="t('admin.announcements.form.removeCondition')" :aria-label="t('admin.announcements.form.removeCondition')"
            @click="removeCondition(groupIndex, index, group.all_of ?? [])">
            <template #icon><DeleteOutlined aria-hidden="true" /></template>
          </AntButton>
        </div>
        <AntButton size="small" type="dashed" :disabled="(group.all_of?.length ?? 0) >= MAX_RULES" @click="addCondition(groupIndex, group.all_of)">
          <template #icon><PlusOutlined aria-hidden="true" /></template>{{ t('admin.announcements.form.addAndCondition') }}
        </AntButton>
      </div>
      <AntButton size="small" :disabled="groups.length >= MAX_RULES" @click="addGroup">
        <template #icon><PlusOutlined aria-hidden="true" /></template>{{ t('admin.announcements.form.addOrGroup') }}
      </AntButton>
    </div>
  </div>
</template>
