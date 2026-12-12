<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntSegmented from 'ant-design-vue/es/segmented'
import { ApiOutlined, DollarOutlined, KeyOutlined, SettingOutlined, TeamOutlined, UserAddOutlined } from '@ant-design/icons-vue'
defineProps<{ items: string[]; active: string }>()
const emit = defineEmits<{ select: [item: string] }>()
const { t } = useI18n()
const icons = { keys: KeyOutlined, members: TeamOutlined, invitations: UserAddOutlined, usage: ApiOutlined, wallet: DollarOutlined, settings: SettingOutlined }
function select(item: unknown) { if (typeof item === 'string') emit('select', item) }
</script>

<template>
  <div class="team-tabs-wrap" role="navigation" :aria-label="t('teams.title')">
    <AntSegmented :value="active" :options="items.map(item => ({ value: item, title: t('teams.ui.' + item) }))"
      class="ikun-page-switcher" @update:value="select">
      <template #label="{ value }">
        <span class="team-tab-label">
          <component :is="icons[value as keyof typeof icons]" v-if="icons[value as keyof typeof icons]" aria-hidden="true" />
          {{ t('teams.ui.' + value) }}
        </span>
      </template>
    </AntSegmented>
  </div>
</template>
