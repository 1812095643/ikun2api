<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntDivider from 'ant-design-vue/es/divider'

const { t } = useI18n()
</script>

<template>
  <section class="auth-alternatives" :aria-label="t('auth.page.alternatives')">
    <AntDivider>{{ t('auth.page.alternatives') }}</AntDivider>
    <div class="auth-provider-grid"><slot /></div>
  </section>
</template>
