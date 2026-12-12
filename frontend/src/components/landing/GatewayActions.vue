<script setup lang="ts">
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import { ArrowRightOutlined } from '@ant-design/icons-vue'
import { openAuthGateway } from './openAuthGateway'

defineProps<{ canRegister: boolean; dashboardPath?: string }>()
const route = useRoute()
const { t } = useI18n()
</script>

<template>
  <div class="gateway-actions">
    <RouterLink v-if="dashboardPath" v-slot="{ href, navigate }" :to="dashboardPath" custom>
      <AntButton type="primary" :href="href" @click="navigate">
        {{ t('home.goToDashboard') }} <ArrowRightOutlined />
      </AntButton>
    </RouterLink>
    <template v-else>
      <RouterLink v-if="canRegister" v-slot="{ href, navigate }" :to="{ path: '/register', query: route.query }" custom>
        <AntButton type="primary" :href="href" @click="openAuthGateway($event, navigate)">
          {{ t('auth.page.registerAction') }} <ArrowRightOutlined />
        </AntButton>
      </RouterLink>
      <RouterLink v-slot="{ href, navigate }" :to="{ path: '/login', query: route.query }" custom>
        <AntButton :type="canRegister ? 'default' : 'primary'" :href="href" @click="openAuthGateway($event, navigate)">
          {{ t('home.login') }} <ArrowRightOutlined v-if="!canRegister" />
        </AntButton>
      </RouterLink>
    </template>
  </div>
</template>

<style scoped>
.gateway-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 14px;
  margin-block-start: 32px;
}
.gateway-actions .ant-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-width: 124px;
  height: 48px;
  padding-inline: 26px;
  border-radius: 24px;
  font-size: 16px;
  font-weight: 600;
}
.gateway-actions .ant-btn-primary { box-shadow: 0 5px 14px rgb(22 119 255 / 16%); }
.gateway-actions .ant-btn-default:not(:hover) { border-color: var(--auth-input-edge); background: var(--auth-card); color: var(--gateway-title); }
.gateway-actions :deep(.ant-btn .anticon) { display: flex; margin: 0; }
@media (max-width: 620px) {
  .gateway-actions { margin-block-start: 24px; gap: 12px; }
  .gateway-actions .ant-btn { min-width: 112px; height: 44px; padding-inline: 18px; font-size: 15px; }
}
</style>
