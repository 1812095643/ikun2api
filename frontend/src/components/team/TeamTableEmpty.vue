<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'

defineProps<{ description: string; failed?: boolean; loading?: boolean }>()
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>

<template>
  <AntEmpty class="team-empty" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
    :description="loading ? t('common.loading') : failed ? t('teams.ui.loadRetry') : description">
    <AntButton v-if="failed && !loading" size="small" @click="emit('retry')">{{ t('common.refresh') }}</AntButton>
    <slot v-else-if="!loading" />
  </AntEmpty>
</template>
