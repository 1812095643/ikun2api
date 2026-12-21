<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RocketOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import { loadProfile } from './profile'

defineEmits<{ open: [] }>()
const { t } = useI18n()
const available = ref(false)
onMounted(async () => {
  available.value = !!(await loadProfile().catch(() => null))
})
</script>

<template>
  <AntButton v-if="available" class="setup-entry" data-test="setup-assistant" @click="$emit('open')">
    <template #icon><RocketOutlined aria-hidden="true" /></template>
    {{ t('assistant.title') }}
  </AntButton>
</template>

<style scoped>
.setup-entry { color: var(--ikun-accent); border-color: color-mix(in srgb, var(--ikun-accent) 50%, var(--ikun-line)); }
</style>
