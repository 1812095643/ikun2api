<script setup lang="ts">
import { computed, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiOutlined, AppstoreOutlined, HistoryOutlined, KeyOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntModal from 'ant-design-vue/es/modal'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useAppStore } from '@/stores/app'
import UserTourPanel from './UserTourPanel.vue'
import '@/styles/onboarding.css'

const props = defineProps<{ available: boolean }>()
const { t } = useI18n()
const app = useAppStore()
const { menuVisible } = useMenuVisibility()
const showTutorial = computed(() => menuVisible('/tutorial'))
const { welcomeOpen, steps, step, stepIndex, moving, dockOutlet, targetAction, openTarget, stopTour, start, previous, nextStep } =
  useOnboardingTour({ available: () => props.available, autoStart: true })
const icons = { models: AppstoreOutlined, create: KeyOutlined, connect: ApiOutlined, usage: HistoryOutlined }
const panel = useTemplateRef<InstanceType<typeof UserTourPanel>>('panel')
watch(() => step.value?.id, (current, previousStep) => {
  if (current && previousStep) panel.value?.focusHeading()
}, { flush: 'post' })
</script>

<template>
  <AntModal :open="welcomeOpen" :title="t('onboarding.user.title')" :width="500" centered
    wrap-class-name="ikun-onboarding-modal" :mask-closable="false" @cancel="stopTour"
    :after-close="() => panel?.focusHeading()">
    <p class="user-tour-intro">{{ t('onboarding.user.intro', { site: app.siteName }) }}</p>
    <ol class="user-tour-plan">
      <li v-for="item in steps" :key="item.id">
        <component :is="icons[item.id]" aria-hidden="true" />
        <span>{{ t(`onboarding.user.${item.id}.label`) }}</span>
      </li>
    </ol>
    <template #footer>
      <div class="user-tour-welcome-actions">
        <AntButton v-if="showTutorial" type="link" class="ikun-tour-link" href="/tutorial/first-api" target="_blank" rel="noopener noreferrer">
          {{ t('onboarding.user.tutorial') }}
        </AntButton>
        <div class="user-tour-welcome-buttons">
          <AntButton @click="stopTour">{{ t('onboarding.user.skip') }}</AntButton>
          <AntButton type="primary" :loading="moving" @click="start">{{ t('onboarding.user.start') }}</AntButton>
        </div>
      </div>
    </template>
  </AntModal>

  <Teleport v-if="step" :to="dockOutlet ?? 'body'">
    <UserTourPanel ref="panel" :step="step" :icon="icons[step.id]" :index="stepIndex" :total="steps.length"
      :busy="moving" :embedded="Boolean(dockOutlet)" :target-action="targetAction" :show-tutorial="showTutorial"
      @close="stopTour" @previous="previous" @next="nextStep()" @open-target="openTarget" />
  </Teleport>
</template>

<style scoped>
.user-tour-intro {
  margin: 0;
  color: var(--ikun-muted);
  line-height: 1.65;
  overflow-wrap: anywhere;
}

.user-tour-plan {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1px;
  margin: 16px 0 4px;
  padding: 0;
  overflow: hidden;
  border: 1px solid var(--ikun-line);
  border-radius: 6px;
  background: var(--ikun-line);
  list-style: none;
}

.user-tour-plan li {
  display: flex;
  align-items: center;
  gap: 9px;
  min-height: 42px;
  padding: 9px 12px;
  background: var(--ikun-canvas);
  color: var(--ikun-text);
  font-size: 13px;
}

.user-tour-plan .anticon { flex: none; color: var(--ikun-accent); font-size: 15px; }

.user-tour-welcome-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.user-tour-welcome-buttons { display: flex; gap: 8px; margin-inline-start: auto; }
.user-tour-welcome-buttons .ant-btn + .ant-btn { margin-inline-start: 0; }

@media (pointer: coarse) {
  .user-tour-welcome-actions .ant-btn { min-height: 40px; }
}
</style>
