<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRightOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntModal from 'ant-design-vue/es/modal'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useAppStore } from '@/stores/app'
import '@/styles/onboarding.css'

const props = defineProps<{ available: boolean }>()
const { t } = useI18n()
const app = useAppStore()
const { menuVisible } = useMenuVisibility()
const { welcomeOpen, steps, moving, start, stopTour } =
  useOnboardingTour({ available: () => props.available, autoStart: true })
const chapters = computed(() => steps.value.flatMap((item, index) =>
  item.chapter ? [{ path: item.path, label: item.label, index }] : []))
</script>

<template>
  <AntModal :open="welcomeOpen" :title="t('onboarding.user.title')" :width="536" centered
    wrap-class-name="ikun-onboarding-modal" :mask-closable="false" @cancel="stopTour">
    <p class="user-tour-intro">{{ t('onboarding.user.intro', { site: app.siteName }) }}</p>
    <nav v-if="chapters.length" class="user-tour-plan" :aria-label="t('onboarding.user.chapters')">
      <button v-for="(chapter, order) in chapters" :key="chapter.path" type="button"
        :disabled="moving" @click="start(chapter.index)">
        <small>{{ String(order + 1).padStart(2, '0') }}</small>
        <span>{{ chapter.label }}</span>
        <ArrowRightOutlined aria-hidden="true" />
      </button>
    </nav>
    <template #footer>
      <div class="user-tour-welcome-actions">
        <AntButton v-if="menuVisible('/tutorial')" type="link" class="ikun-tour-link" href="/tutorial/first-api" target="_blank" rel="noopener noreferrer">
          {{ t('onboarding.user.firstApi') }}
        </AntButton>
        <div class="user-tour-welcome-buttons">
          <AntButton @click="stopTour">{{ t('onboarding.user.skip') }}</AntButton>
          <AntButton type="primary" :loading="moving" @click="start()">{{ t('onboarding.user.start') }}</AntButton>
        </div>
      </div>
    </template>
  </AntModal>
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
  gap: 2px 12px;
  margin: 14px 0;
  max-height: 48dvh;
  overflow-y: auto;
  scrollbar-width: thin;
}

.user-tour-plan button {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px;
  text-align: start;
  border-radius: 6px;
  color: var(--ikun-text);
  font-size: var(--ikun-text-xs);
  overflow-wrap: anywhere;
}

.user-tour-plan small {
  color: var(--ikun-muted);
  font-size: var(--ikun-text-badge);
  font-variant-numeric: tabular-nums;
}

.user-tour-plan .anticon { margin-inline-start: auto; opacity: 0; }
.user-tour-plan button:is(:hover, :focus-visible) { color: var(--ikun-accent); background: var(--ikun-nav-hover); }
.user-tour-plan button:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: -2px; }
.user-tour-plan button:is(:hover, :focus-visible) .anticon { opacity: 1; }

.user-tour-welcome-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.user-tour-welcome-buttons { display: flex; gap: 8px; margin-inline-start: auto; }
.user-tour-welcome-buttons .ant-btn + .ant-btn { margin-inline-start: 0; }

@media (max-width: 540px) {
  .user-tour-plan { column-gap: 4px; max-height: 40dvh; }
  .user-tour-plan button { padding-inline: 4px; gap: 6px; }
  .user-tour-plan .anticon { display: none; }
}

@media (pointer: coarse) {
  .user-tour-plan button, .user-tour-welcome-actions .ant-btn { min-height: 40px; }
}
</style>
