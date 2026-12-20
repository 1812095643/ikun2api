<script setup lang="ts">
import { CloseOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ open: boolean; title: string; width: number; busy?: boolean; protectDraft?: boolean }>()
const emit = defineEmits<{ close: []; closed: [] }>()
const { t } = useI18n()

function close() {
  if (!props.busy) emit('close')
}
</script>

<template>
  <AntDrawer :open="open" :width="'min(100%, ' + width + 'px)'" root-class-name="admin-announcement-drawer"
    :closable="false" :keyboard="!busy" :mask-closable="!busy && !protectDraft" @close="close"
    @after-open-change="value => { if (!value) emit('closed') }">
    <template #title><h2 class="announcement-drawer-title">{{ title }}</h2></template>
    <template #extra>
      <AntButton class="announcement-drawer-close" type="text" shape="circle" :disabled="busy"
        :aria-label="t('common.close')" @click="close">
        <template #icon><CloseOutlined aria-hidden="true" /></template>
      </AntButton>
    </template>
    <slot />
    <template v-if="$slots.footer" #footer><slot name="footer" /></template>
  </AntDrawer>
</template>
