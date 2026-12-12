<script setup lang="ts">
import { computed, useId, useTemplateRef, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRightOutlined, CloseOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import type { UserTourStep } from './userSteps'

const props = defineProps<{
  step: UserTourStep
  icon: Component
  index: number
  total: number
  busy: boolean
  embedded: boolean
  targetAction: boolean
  showTutorial: boolean
}>()
const emit = defineEmits<{ close: []; previous: []; next: []; openTarget: [] }>()
const { t } = useI18n()
const headingId = useId()
const heading = useTemplateRef<HTMLHeadingElement>('heading')
const last = computed(() => props.index === props.total - 1)
const description = computed(() =>
  t(`onboarding.user.${props.step.id}.${props.embedded ? 'inDrawer' : 'description'}`)
)
const nextLabel = computed(() => last.value ? t('onboarding.finishTour') : t(`onboarding.user.${props.step.id}.next`))
const nextType = computed(() => props.embedded && props.step.id === 'create' ? 'default' : 'primary')

defineExpose({ focusHeading: () => heading.value?.focus({ preventScroll: true }) })
</script>

<template>
  <aside class="ikun-tour-dock" :class="{ 'is-embedded': embedded }" :aria-labelledby="headingId"
    @keydown.esc.stop.prevent="emit('close')">
    <div class="tour-dock-heading">
      <div class="tour-dock-title">
        <component :is="icon" aria-hidden="true" />
        <h2 :id="headingId" ref="heading" tabindex="-1">{{ t(`onboarding.user.${step.id}.title`) }}</h2>
      </div>
      <span class="tour-dock-count">{{ t('onboarding.user.progress', { current: index + 1, total }) }}</span>
      <AntButton type="text" size="small" class="tour-dock-close"
        :title="t('onboarding.user.exit')" :aria-label="t('onboarding.user.exit')" @click="emit('close')">
        <template #icon><CloseOutlined aria-hidden="true" /></template>
      </AntButton>
    </div>
    <p>{{ description }}</p>
    <div class="tour-dock-actions">
      <AntButton v-if="targetAction" type="link" size="small" class="ikun-tour-link"
        :disabled="busy" @click="emit('next')">{{ nextLabel }}</AntButton>
      <AntButton v-else-if="step.id === 'connect' && showTutorial" type="link" size="small" class="ikun-tour-link"
        href="/tutorial/import" target="_blank" rel="noopener noreferrer">
        {{ t('onboarding.user.connect.tutorial') }}
      </AntButton>
      <div class="tour-dock-navigation">
        <AntButton v-if="index > 0" size="small" :disabled="busy" @click="emit('previous')">{{ t('common.back') }}</AntButton>
        <AntButton v-if="targetAction" type="primary" size="small" :loading="busy" @click="emit('openTarget')">
          {{ t(`onboarding.user.${step.id}.open`) }} <ArrowRightOutlined aria-hidden="true" />
        </AntButton>
        <AntButton v-else :type="nextType" size="small" :loading="busy" @click="emit('next')">
          {{ nextLabel }} <ArrowRightOutlined v-if="!last && !busy" aria-hidden="true" />
        </AntButton>
      </div>
    </div>
  </aside>
</template>

<style scoped>
.ikun-tour-dock {
  position: fixed;
  z-index: 60;
  inset-inline-end: clamp(12px, 3vw, 32px);
  inset-block-end: max(12px, env(safe-area-inset-bottom));
  width: min(390px, calc(100vw - 24px));
  padding: 12px 14px;
  border-radius: var(--ikun-radius);
  background: var(--ikun-panel);
  box-shadow: 0 0 0 1px var(--ikun-card-border), 0 12px 34px rgb(0 0 0 / .14), var(--ikun-card-shadow);
  color: var(--ikun-text);
  font-family: var(--ikun-font-ui);
  text-align: start;
}

.ikun-tour-dock.is-embedded {
  position: static;
  width: 100%;
  margin-block: 2px 8px;
  padding: 8px 10px;
  background: var(--ikun-canvas);
  box-shadow: none;
}

.tour-dock-heading, .tour-dock-title, .tour-dock-actions, .tour-dock-navigation {
  display: flex;
  align-items: center;
}

.tour-dock-heading { gap: 8px; }
.tour-dock-title { flex: 1; gap: 8px; min-width: 0; }
.tour-dock-title .anticon { flex: none; color: var(--ikun-accent); font-size: 16px; }
.tour-dock-title h2 { margin: 0; font-size: 16px; font-weight: 650; line-height: 1.3; overflow-wrap: anywhere; }
.tour-dock-title h2:focus { outline: none; }
.tour-dock-count { flex: none; color: var(--ikun-muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.ikun-tour-dock .tour-dock-close.ant-btn {
  flex: none;
  display: inline-grid;
  place-items: center;
  border-color: transparent;
  background: transparent;
  box-shadow: none;
  color: var(--ikun-muted);
}
.ikun-tour-dock .tour-dock-close.ant-btn:is(:hover, :focus-visible) {
  background: var(--ikun-nav-hover);
  color: var(--ikun-text);
}
.ikun-tour-dock p { margin: 7px 0 10px; color: var(--ikun-muted); font-size: 13px; line-height: 1.55; }
.tour-dock-actions { flex-wrap: wrap; justify-content: space-between; gap: 6px; }
.tour-dock-navigation { margin-inline-start: auto; flex-wrap: wrap; justify-content: end; gap: 6px; }
.tour-dock-navigation .ant-btn { display: inline-flex; align-items: center; gap: 5px; }
.tour-dock-navigation .anticon { margin-inline-start: 0; }

@media (pointer: coarse) {
  .ikun-tour-dock .ant-btn { min-height: 36px; }
  .tour-dock-close.ant-btn { min-width: 36px; }
}
</style>
