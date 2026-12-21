<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { CloseOutlined } from '@ant-design/icons-vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import AssistantFlow from '@/setupAssistant/AssistantFlow.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const initial = computed(() => route.query.from === 'skill'
  ? route.query.client === 'magpie' ? 'magpie' : 'ccswitch'
  : undefined)
function close() {
  void router.replace(initial.value ? '/keys' : '/dashboard')
}
</script>

<template>
  <AppLayout>
    <main class="assistant-page">
      <header>
        <h1>{{ t('assistant.title') }}</h1>
        <button :aria-label="t('common.close')" @click="close"><CloseOutlined /></button>
      </header>
      <AssistantFlow :key="initial || 'home'" :initial="initial" @close="close" />
    </main>
  </AppLayout>
</template>
