<script setup lang="ts">
import { EditOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import type { TeamDetail } from '@/types/teams'

defineProps<{ team: TeamDetail; owner: boolean }>()
const emit = defineEmits<{ edit: []; dissolve: [] }>()
const { t } = useI18n()
</script>

<template>
  <div class="team-section-stack">
    <section class="team-surface team-settings">
      <div class="team-setting-line">
        <div class="team-identity-text">
          <h3>{{ t('teams.settings.profileTitle') }}</h3>
          <span class="team-primary-text">{{ team.name }}</span>
          <span v-if="team.description" class="team-caption">{{ team.description }}</span>
        </div>
        <AntButton @click="emit('edit')"><template #icon><EditOutlined /></template>{{ t('common.edit') }}</AntButton>
      </div>
      <dl class="team-setting-facts">
        <div><dt>{{ t('teams.fields.maxMembers') }}</dt><dd class="team-number">{{ team.member_count }} / {{ team.max_members }}</dd></div>
        <div><dt>{{ t('teams.fields.maxApiKeys') }}</dt><dd class="team-number">{{ team.max_api_keys }}</dd></div>
        <div>
          <dt>{{ t('teams.fields.allowMemberKeyCreation') }}</dt>
          <dd><AntTag class="team-tag" :color="team.allow_member_key_creation ? 'success' : 'default'">{{ t(team.allow_member_key_creation ? 'keys.status.active' : 'keys.status.inactive') }}</AntTag></dd>
        </div>
      </dl>
    </section>
    <section v-if="owner" class="team-surface team-settings">
      <div class="team-setting-line">
        <div class="team-identity-text">
          <h3>{{ t('teams.ui.dissolve') }}</h3>
          <span class="team-caption">{{ t('teams.settings.dissolveDescription') }}</span>
        </div>
        <AntButton danger @click="emit('dissolve')">{{ t('teams.ui.dissolve') }}</AntButton>
      </div>
    </section>
  </div>
</template>
