<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { PlusOutlined, SaveOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'

const props = defineProps<{
  open: boolean
  mode: 'create' | 'edit'
  submitting: boolean
  confirmationOpen: boolean
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

function close() {
  if (!props.submitting && !props.confirmationOpen) emit('close')
}
</script>

<template>
  <AntDrawer
    :open="open"
    :title="t(mode === 'edit' ? 'admin.groups.editGroup' : 'admin.groups.createGroup')"
    width="min(100%, 740px)"
    root-class-name="group-editor-drawer"
    destroy-on-close
    :keyboard="!submitting && !confirmationOpen"
    :mask-closable="false"
    :closable="!submitting"
    :body-style="{ padding: '0 20px' }"
    :footer-style="{ padding: '12px 20px max(12px, env(safe-area-inset-bottom))' }"
    @close="close"
  >
    <slot />
    <template #footer>
      <div class="group-drawer-footer">
        <slot name="notice" />
        <AntButton :disabled="submitting" @click="close">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" html-type="submit" :form="`${mode}-group-form`" :loading="submitting" data-tour="group-form-submit">
          <template #icon>
            <SaveOutlined v-if="mode === 'edit'" aria-hidden="true" />
            <PlusOutlined v-else aria-hidden="true" />
          </template>
          {{ t(mode === 'edit' ? 'common.save' : 'common.create') }}
        </AntButton>
      </div>
    </template>
  </AntDrawer>
</template>

<style scoped>
:global(.group-editor-drawer .ant-drawer-content-wrapper) { max-width: 100%; }
:global(.group-editor-drawer .ant-drawer-header) { padding: 15px 20px; }
:global(.group-editor-drawer .ant-drawer-header-title) { flex-direction: row-reverse; gap: 12px; min-width: 0; }
:global(.group-editor-drawer .ant-drawer-close) { margin: 0; }
:global(.group-editor-drawer .ant-drawer-title) { font-size: 16px; font-weight: 500; }
:global(.group-editor-drawer .ant-drawer-body) { min-width: 0; overscroll-behavior: contain; }
.group-drawer-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  flex-wrap: wrap;
}
.group-drawer-footer .ant-btn { min-width: 80px; }
</style>
