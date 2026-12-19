<script setup lang="ts">
import { ref, watch, onMounted } from 'vue'
import { adminAPI } from '@/api/admin'
import type { UserAttributeDefinition, UserAttributeValuesMap } from '@/types'
import AntSelect from 'ant-design-vue/es/select'
import AntInput from 'ant-design-vue/es/input'
import AntSpin from 'ant-design-vue/es/spin'

interface Props {
  userId?: number
  modelValue: UserAttributeValuesMap
}

interface Emits {
  (e: 'update:modelValue', value: UserAttributeValuesMap): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const loading = ref(false)
const attributes = ref<UserAttributeDefinition[]>([])
const localValues = ref<UserAttributeValuesMap>({})
let requestVersion = 0

const loadAttributes = async () => {
  loading.value = true
  try {
    attributes.value = await adminAPI.userAttributes.listEnabledDefinitions()
  } catch (error) {
    console.error('Failed to load attributes:', error)
  } finally {
    loading.value = false
  }
}

const loadUserValues = async () => {
  if (!props.userId) return
  const version = ++requestVersion

  try {
    const values = await adminAPI.userAttributes.getUserAttributeValues(props.userId)
    if (version !== requestVersion) return
    const valuesMap: UserAttributeValuesMap = {}
    values.forEach(v => {
      valuesMap[v.attribute_id] = v.value
    })
    localValues.value = { ...valuesMap }
    emit('update:modelValue', localValues.value)
  } catch (error) {
    console.error('Failed to load user attribute values:', error)
  }
}

const emitChange = () => {
  emit('update:modelValue', { ...localValues.value })
}

function multiple(id: number): string[] {
  try {
    const values = JSON.parse(localValues.value[id] || '[]')
    return Array.isArray(values) ? values : []
  } catch { return [] }
}
watch(() => props.modelValue, (newVal) => {
  if (newVal && Object.keys(newVal).length > 0) {
    localValues.value = { ...newVal }
  }
}, { immediate: true })

watch(() => props.userId, (newUserId, _, onCleanup) => {
  onCleanup(() => { requestVersion++ })
  localValues.value = {}
  if (newUserId) {
    loadUserValues()
  }
}, { immediate: true })

onMounted(() => {
  loadAttributes()
})
</script>

<template>
  <AntSpin v-if="loading" />
  <div v-else-if="attributes.length" class="user-attributes">
    <label v-for="field in attributes" :key="field.id">
      <span>{{ field.name }}{{ field.required ? ' *' : '' }}</span>
      <AntInput.TextArea v-if="field.type === 'textarea'" v-model:value="localValues[field.id]" :placeholder="field.placeholder" :required="field.required" @input="emitChange" />
      <AntSelect v-else-if="field.type === 'multi_select'" mode="multiple" :value="multiple(field.id)" :options="field.options ?? []" :placeholder="field.placeholder" @change="v => { localValues[field.id] = JSON.stringify(v); emitChange() }" />
      <AntSelect v-else-if="field.type === 'select'" :allow-clear="!field.required" :options="field.options ?? []" :value="localValues[field.id] || undefined" :placeholder="field.placeholder" @change="v => { localValues[field.id] = String(v ?? ''); emitChange() }" />
      <AntInput v-else :type="field.type" :min="field.type === 'number' ? field.validation?.min : undefined" :max="field.type === 'number' ? field.validation?.max : undefined" :value="localValues[field.id]" :placeholder="field.placeholder" :required="field.required" step="any" @update:value="v => { localValues[field.id] = String(v ?? ''); emitChange() }" />
      <small v-if="field.description">{{ field.description }}</small>
    </label>
  </div>
</template>
<style scoped>
.user-attributes { display:grid; gap:16px; margin-top:20px; padding-top:18px; border-top:1px solid var(--ikun-line); }
.user-attributes label { display:grid; gap:6px; min-width:0; }
.user-attributes small { color:var(--ikun-muted); }
</style>
