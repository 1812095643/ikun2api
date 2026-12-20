<script setup lang="ts">
import { shallowRef } from 'vue'
import AntSegmented from 'ant-design-vue/es/segmented'
import CheckinAdminSettings from './CheckinAdminSettings.vue'
import BlindboxAdminSettings from './BlindboxAdminSettings.vue'
import BlindboxAdminHistory from './BlindboxAdminHistory.vue'

const tabs = [
  { value: 'settings', label: '奖励规则' },
  { value: 'history', label: '盲盒场次' },
]
const active = shallowRef<'settings' | 'history'>('settings')
</script>

<template>
  <section class="reward-admin checkin-admin">
    <div class="reward-surface">
      <header class="reward-toolbar">
        <AntSegmented v-model:value="active" class="ikun-page-switcher" :options="tabs" aria-label="签到管理视图" />
      </header>
      <div v-show="active === 'settings'" class="checkin-rules-grid">
        <CheckinAdminSettings />
        <BlindboxAdminSettings />
      </div>
      <BlindboxAdminHistory v-if="active === 'history'" />
    </div>
  </section>
</template>
