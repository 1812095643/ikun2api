<script setup lang="ts">
import { ref, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { UserAttributeDefinition, UserAttributeType, UserAttributeOption } from '@/types'
import { createStableObjectKeyResolver } from '@/utils/stableObjectKey'

import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntTag from 'ant-design-vue/es/tag'
import AntSelect from 'ant-design-vue/es/select'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSpin from 'ant-design-vue/es/spin'
import { DeleteOutlined, EditOutlined, PlusOutlined } from '@ant-design/icons-vue'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import UserConfirm from '@/components/admin/user/UserConfirm.vue'

const { t } = useI18n()
const appStore = useAppStore()

interface Props {
  show: boolean
}

interface Emits {
  (e: 'close'): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const attributeTypes: UserAttributeType[] = ['text', 'textarea', 'number', 'email', 'url', 'date', 'select', 'multi_select']

const loading = ref(false)
const saving = ref(false)
const attributes = ref<UserAttributeDefinition[]>([])
const showEditModal = ref(false)
const showDeleteDialog = ref(false)
const editingAttribute = ref<UserAttributeDefinition | null>(null)
const deletingAttribute = ref<UserAttributeDefinition | null>(null)
const getOptionKey = createStableObjectKeyResolver<UserAttributeOption>('user-attr-option')

const form = reactive({
  key: '',
  name: '',
  type: 'text' as UserAttributeType,
  description: '',
  placeholder: '',
  required: false,
  enabled: true,
  options: [] as UserAttributeOption[]
})

const loadAttributes = async () => {
  loading.value = true
  try {
    attributes.value = await adminAPI.userAttributes.listDefinitions()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.users.attributes.failedToLoad'))
  } finally {
    loading.value = false
  }
}

const openCreateModal = () => {
  editingAttribute.value = null
  form.key = ''
  form.name = ''
  form.type = 'text'
  form.description = ''
  form.placeholder = ''
  form.required = false
  form.enabled = true
  form.options = []
  showEditModal.value = true
}

const openEditModal = (attr: UserAttributeDefinition) => {
  editingAttribute.value = attr
  form.key = attr.key
  form.name = attr.name
  form.type = attr.type
  form.description = attr.description || ''
  form.placeholder = attr.placeholder || ''
  form.required = attr.required
  form.enabled = attr.enabled
  form.options = attr.options ? attr.options.map((opt) => ({ ...opt })) : []
  showEditModal.value = true
}

const closeEditModal = () => {
  showEditModal.value = false
  editingAttribute.value = null
}

const addOption = () => {
  form.options.push({ value: '', label: '' })
}

const removeOption = (index: number) => {
  form.options.splice(index, 1)
}

const handleSave = async () => {
  if (!form.key.trim()) {
    appStore.showError(t('admin.users.attributes.keyRequired'))
    return
  }
  if (!form.name.trim()) {
    appStore.showError(t('admin.users.attributes.nameRequired'))
    return
  }
  if ((form.type === 'select' || form.type === 'multi_select') && form.options.length === 0) {
    appStore.showError(t('admin.users.attributes.optionsRequired'))
    return
  }
  saving.value = true
  try {
    const data = {
      key: form.key,
      name: form.name,
      type: form.type,
      description: form.description,
      placeholder: form.placeholder,
      required: form.required,
      enabled: form.enabled,
      options: (form.type === 'select' || form.type === 'multi_select') ? form.options : undefined
    }

    if (editingAttribute.value) {
      await adminAPI.userAttributes.updateDefinition(editingAttribute.value.id, data)
      appStore.showSuccess(t('admin.users.attributes.updated'))
    } else {
      await adminAPI.userAttributes.createDefinition(data)
      appStore.showSuccess(t('admin.users.attributes.created'))
    }

    closeEditModal()
    loadAttributes()
  } catch (error: any) {
    const msg = editingAttribute.value
      ? t('admin.users.attributes.failedToUpdate')
      : t('admin.users.attributes.failedToCreate')
    appStore.showError(error.response?.data?.detail || msg)
  } finally {
    saving.value = false
  }
}

const confirmDelete = (attr: UserAttributeDefinition) => {
  deletingAttribute.value = attr
  showDeleteDialog.value = true
}

const handleDelete = async () => {
  if (!deletingAttribute.value || saving.value) return
  saving.value = true

  try {
    await adminAPI.userAttributes.deleteDefinition(deletingAttribute.value.id)
    appStore.showSuccess(t('admin.users.attributes.deleted'))
    showDeleteDialog.value = false
    deletingAttribute.value = null
    loadAttributes()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.users.attributes.failedToDelete'))
  } finally { saving.value = false }
}

watch(() => props.show, open => {
  showEditModal.value = false
  showDeleteDialog.value = false
  if (open) void loadAttributes()
}, { immediate: true })
</script>
<template>
  <BusinessDrawer :open="show" :busy="saving" :width="640" :title="t('admin.users.attributes.title')" @close="showEditModal ? closeEditModal() : emit('close')">
    <form v-if="showEditModal" id="attribute-form" class="attribute-grid" @submit.prevent="handleSave">
      <h3>{{ t(editingAttribute ? 'admin.users.attributes.editAttribute' : 'admin.users.attributes.addAttribute') }}</h3>
      <label>{{ t('admin.users.attributes.name') }}<AntInput v-model:value="form.name" required :placeholder="t('admin.users.attributes.nameHint')" /></label>
      <label>{{ t('admin.users.attributes.key') }}<AntInput v-model:value="form.key" :disabled="!!editingAttribute" required :placeholder="t('admin.users.attributes.keyHint')" /></label>
      <label class="full">{{ t('admin.users.attributes.type') }}<AntSelect v-model:value="form.type" :options="attributeTypes.map(type => ({value:type, label:t(`admin.users.attributes.types.${type}`)}))" /></label>
      <div v-if="form.type === 'select' || form.type === 'multi_select'" class="full options">
        <div class="row">{{ t('admin.users.attributes.options') }}<AntButton @click="addOption"><template #icon><PlusOutlined /></template>{{ t('admin.users.attributes.addOption') }}</AntButton></div>
        <div v-for="(option,index) in form.options" :key="getOptionKey(option)" class="row">
          <AntInput v-model:value="option.value" required :placeholder="t('admin.users.attributes.optionValue')" />
          <AntInput v-model:value="option.label" required :placeholder="t('admin.users.attributes.optionLabel')" />
          <AntButton danger type="text" :aria-label="t('common.delete')" @click="removeOption(index)"><template #icon><DeleteOutlined /></template></AntButton>
        </div>
      </div>
      <label class="full">{{ t('admin.users.attributes.fieldDescription') }}<AntInput v-model:value="form.description" :placeholder="t('admin.users.attributes.fieldDescriptionHint')" /></label>
      <label class="full">{{ t('admin.users.attributes.placeholder') }}<AntInput v-model:value="form.placeholder" :placeholder="t('admin.users.attributes.placeholderHint')" /></label>
      <div class="full"><AntCheckbox v-model:checked="form.required">{{ t('admin.users.attributes.required') }}</AntCheckbox><AntCheckbox v-model:checked="form.enabled">{{ t('admin.users.attributes.enabled') }}</AntCheckbox></div>
    </form>
    <template v-else>
      <div class="row"><span>{{ t('admin.users.attributes.description') }}</span><AntButton type="primary" @click="openCreateModal"><template #icon><PlusOutlined /></template>{{ t('admin.users.attributes.addAttribute') }}</AntButton></div>
      <AntSpin v-if="loading" />
      <AntEmpty v-else-if="!attributes.length" :description="t('admin.users.attributes.noAttributes')" />
      <div v-for="attr in attributes" :key="attr.id" class="row attr">
        <div>{{ attr.name }} <AntTag>{{ t(`admin.users.attributes.types.${attr.type}`) }}</AntTag><AntTag v-if="attr.required" color="orange">{{ t('admin.users.attributes.required') }}</AntTag><AntTag v-if="!attr.enabled">{{ t('common.disabled') }}</AntTag><small>{{ attr.key }} {{ attr.description }}</small></div>
        <div class="row"><AntButton type="text" :title="t('common.edit')" @click="openEditModal(attr)"><template #icon><EditOutlined /></template></AntButton><AntButton danger type="text" :title="t('common.delete')" @click="confirmDelete(attr)"><template #icon><DeleteOutlined /></template></AntButton></div>
      </div>
    </template>
    <template #footer>
      <template v-if="showEditModal"><AntButton :disabled="saving" @click="closeEditModal">{{ t('common.cancel') }}</AntButton><AntButton html-type="submit" form="attribute-form" type="primary" :loading="saving">{{ t('common.save') }}</AntButton></template>
      <AntButton v-else @click="emit('close')">{{ t('common.close') }}</AntButton>
    </template>
  </BusinessDrawer>
  <UserConfirm :show="showDeleteDialog" :busy="saving" :title="t('admin.users.attributes.deleteAttribute')" :message="t('admin.users.attributes.deleteConfirm',{name:deletingAttribute?.name})" :confirm-text="t('common.delete')" danger @confirm="handleDelete" @cancel="showDeleteDialog = false" />
</template>
<style scoped>
.attribute-grid { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:18px 12px; }
.attribute-grid .full,h3 { grid-column:1/-1; }
.attribute-grid label,.options { display:grid; min-width:0; gap:6px; }
.row { display:flex; align-items:center; justify-content:space-between; gap:8px; overflow-wrap:anywhere; }
.attr { border-bottom:1px solid var(--ikun-line); padding:16px 0; }
small { display:block; color:var(--ikun-muted); margin-top:4px; }
@media (max-width:480px) { .attribute-grid { grid-template-columns:minmax(0,1fr); } }
</style>
