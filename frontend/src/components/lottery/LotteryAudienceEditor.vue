<script setup lang="ts">
import { computed } from 'vue'
import { DeleteOutlined, DownOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntInput from 'ant-design-vue/es/input'
import AntMenu from 'ant-design-vue/es/menu'
import AntSelect from 'ant-design-vue/es/select'
import { conditionNames, type ConditionKind, type LotteryCondition } from '@/api/lottery'

defineProps<{ dateLocked?: boolean; disabled?: boolean }>()
const conditions = defineModel<LotteryCondition[]>('conditions', { required: true })
const match = defineModel<'all' | 'any'>('match', { required: true })
const date = defineModel<string>('date', { required: true })
const kinds = Object.entries(conditionNames).map(([value, label]) => ({ value: value as ConditionKind, label }))
const matchOptions = [
  { value: 'all', label: '满足全部条件' },
  { value: 'any', label: '满足任一条件' },
]
const needsDate = computed(() => conditions.value.some(condition => condition.kind.endsWith('_today')))

function newCondition(kind: ConditionKind): LotteryCondition {
  return { kind, value: kind.includes('registered') ? date.value : kind === 'user_ids' ? '' : '0' }
}

function add(key: unknown) {
  const kind = kinds.find(option => option.value === key)?.value
  if (kind && conditions.value.length < 10) conditions.value = [...conditions.value, newCondition(kind)]
}

function changeKind(index: number, kind: unknown) {
  const option = kinds.find(item => item.value === kind)
  if (option) conditions.value = conditions.value.map((condition, i) => i === index ? newCondition(option.value) : condition)
}

function changeValue(index: number, value: string) {
  conditions.value = conditions.value.map((condition, i) => i === index ? { ...condition, value } : condition)
}
</script>

<template>
  <section class="reward-form-section lottery-audience-editor">
    <header class="reward-section-heading">
      <h3>参与条件</h3>
      <div class="lottery-audience-tools">
        <AntButton v-if="conditions.length" type="text" size="small" :disabled="disabled" @click="conditions = []">改为不限</AntButton>
        <AntDropdown :trigger="['click']" :disabled="disabled || conditions.length >= 10">
          <AntButton size="small" :disabled="disabled || conditions.length >= 10">
            <template #icon><PlusOutlined aria-hidden="true" /></template>添加条件 <DownOutlined aria-hidden="true" />
          </AntButton>
          <template #overlay>
            <AntMenu :items="kinds.map(({ value, label }) => ({ key: value, label }))" @click="add($event.key)" />
          </template>
        </AntDropdown>
      </div>
    </header>
    <p v-if="!conditions.length" class="reward-note">不限条件，所有正常用户均可报名。</p>
    <template v-else>
      <div v-if="conditions.length > 1 || needsDate" class="reward-field-grid">
        <label v-if="conditions.length > 1" class="reward-field" for="lottery-match">条件关系
          <AntSelect id="lottery-match" v-model:value="match" :options="matchOptions" aria-label="条件关系" :disabled="disabled" />
        </label>
        <label v-if="needsDate" class="reward-field" for="lottery-business-date">统计日期（北京时间）
          <AntInput id="lottery-business-date" v-model:value="date" type="date" :disabled="dateLocked || disabled" required />
        </label>
      </div>
      <div class="lottery-condition-list">
        <div v-for="(condition, index) in conditions" :key="index" class="lottery-condition-row">
          <AntSelect :value="condition.kind" :options="kinds" :aria-label="`第 ${index + 1} 个条件类型`"
            :disabled="disabled" @change="changeKind(index, $event)" />
          <AntInput :value="condition.value" :type="condition.kind.includes('registered') ? 'date' : condition.kind === 'user_ids' ? 'text' : 'number'"
            :aria-label="`第 ${index + 1} 个条件值`" :placeholder="condition.kind === 'user_ids' ? '逗号分隔用户编号，如 12,34,56' : undefined"
            min="0" max="100000000" step="0.00000001" required :disabled="disabled" @update:value="changeValue(index, $event)" />
          <AntButton type="text" danger :disabled="disabled" :aria-label="`删除条件 ${index + 1}`"
            @click="conditions = conditions.filter((_, current) => current !== index)">
            <template #icon><DeleteOutlined aria-hidden="true" /></template>
          </AntButton>
        </div>
      </div>
    </template>
    <slot name="preview" />
  </section>
</template>
