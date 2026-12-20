<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { CloseOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'

const props = withDefaults(defineProps<{ title: string; reference?: number; width?: string; busy?: boolean }>(), {
  width: 'min(100%, 620px)',
})
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

function close() {
  if (!props.busy) emit('close')
}
</script>

<template>
  <AntDrawer open :width="width" root-class-name="admin-invoice-drawer"
    :closable="false" :keyboard="!busy" :mask-closable="!busy" @close="close">
    <template #title>
      <div class="invoice-drawer-heading">
        <h2>{{ title }}</h2><span v-if="reference">#{{ reference }}</span>
      </div>
    </template>
    <template #extra>
      <AntButton type="text" shape="circle" class="invoice-drawer-close" :aria-label="t('common.close')"
        :title="t('common.close')" :disabled="busy" @click="close">
        <template #icon><CloseOutlined /></template>
      </AntButton>
    </template>
    <slot />
    <template v-if="$slots.footer" #footer><div class="invoice-drawer-footer"><slot name="footer" /></div></template>
  </AntDrawer>
</template>

<style scoped>
.invoice-drawer-heading { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 10px; }
.invoice-drawer-heading h2 { margin: 0; font: inherit; }
.invoice-drawer-heading span { color: var(--ikun-muted); font-variant-numeric: tabular-nums; }
.invoice-drawer-close, .invoice-drawer-close :deep(.anticon), .invoice-drawer-footer :deep(.anticon),
.invoice-drawer-footer :deep(.ant-btn) { display: inline-flex; align-items: center; justify-content: center; }
.invoice-drawer-footer { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 8px; }
@media (max-width: 640px) {
  :global(.admin-invoice-drawer .ant-drawer-body) { padding: 14px; }
}
</style>
