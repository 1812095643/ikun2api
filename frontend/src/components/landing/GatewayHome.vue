<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiOutlined, DownOutlined, LineChartOutlined, TeamOutlined, UpOutlined } from '@ant-design/icons-vue'
import AuthMasthead from '@/components/auth/AuthMasthead.vue'
import AuthSiteFooter from '@/components/auth/AuthSiteFooter.vue'
import GatewayActions from './GatewayActions.vue'
import GatewayFlight from './GatewayFlight.vue'
import { withAuthPreviewSettings } from '@/components/auth/authPreview'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useAppStore } from '@/stores/app'
import ClientMarquee from './ClientMarquee.vue'
import '@/styles/auth-page.css'

defineProps<{ siteName: string; isDark: boolean; dashboardPath?: string }>()
defineEmits<{ theme: [] }>()

const { t } = useI18n()
const app = useAppStore()
const { menuVisible } = useMenuVisibility()
const canRegister = computed(() => {
  const settings = app.cachedPublicSettings
  return !!settings && !settings.backend_mode_enabled && withAuthPreviewSettings(settings).registration_enabled === true
})

const story = useTemplateRef<HTMLElement>('story')
const current = ref(0)
const benefits = [
  { key: 'choice', icon: ApiOutlined },
  { key: 'clarity', icon: LineChartOutlined },
  { key: 'together', icon: TeamOutlined },
]
const journey = [
  { label: 'values', title: 'mission', text: 'story', note: 'signature' },
  { label: 'learn', title: 'learnTitle', text: 'learnText', note: 'learnNote' },
  { label: 'crew', title: 'crewTitle', text: 'crewText', note: 'crewNote' },
]
const chapters = computed(() => [t('auth.page.homeLink'), ...journey.map(step => t('home.gateway.' + step.label)), t('home.gateway.benefits')])

function goTo(index: number, focus = true) {
  const section = story.value?.children[index] as HTMLElement | undefined
  if (!section) return
  if (focus) section.focus({ preventScroll: true })
  section.scrollIntoView({ block: 'start', behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
}

// 单格滚轮可能达不到原生吸附阈值；仅在章节边界接管大步垂直滚动。
function stepWheel(event: WheelEvent) {
  const el = story.value
  const delta = event.deltaY
  if (!el || !event.cancelable || event.ctrlKey || event.shiftKey || event.metaKey ||
    Math.abs(delta) <= Math.abs(event.deltaX) || (event.deltaMode === 0 && Math.abs(delta) < 72)) return
  const next = current.value + Math.sign(delta)
  if (!el.children[next]) return
  const page = el.children[current.value].getBoundingClientRect()
  const frame = el.getBoundingClientRect()
  const boundary = delta > 0 ? page.bottom - frame.bottom : page.top - frame.top
  if (Math.abs(boundary) > 1) return
  event.preventDefault()
  goTo(next, false)
}

function updateChapter() {
  const el = story.value
  if (!el) return
  const center = el.getBoundingClientRect().top + el.clientHeight / 2
  const index = Array.from(el.children).findIndex(section => section.getBoundingClientRect().bottom > center)
  if (index >= 0) current.value = index
}

function returnHome(event: MouseEvent) {
  if ((event.target as Element).closest('a[aria-current="page"]')) goTo(0)
}
</script>

<template>
  <div class="ikun-auth-page gateway-home">
    <AuthMasthead :dark="isDark" @toggle-theme="$emit('theme')" @click="returnHome">
      <template #links><RouterLink to="/pricing-guide">{{ t('auth.page.pricingGuide') }}</RouterLink></template>
    </AuthMasthead>
    <nav class="gateway-chapters" :aria-label="t('home.gateway.chapters')">
      <button v-for="(label, index) in chapters" :key="index" type="button" :aria-label="label" :title="label"
        :aria-current="index === current ? 'step' : undefined" @click="goTo(index)" />
    </nav>
    <main ref="story" class="gateway-story" :data-chapter="current" tabindex="0" @scroll.passive="updateChapter" @wheel="stepWheel">
      <section class="gateway-page gateway-main" tabindex="-1" :aria-label="chapters[0]">
        <div class="gateway-content">
          <h1>{{ siteName }}</h1>
          <p class="gateway-subtitle">
            {{ app.cachedPublicSettings?.site_subtitle?.trim() || t('auth.page.apiAccess') }}
          </p>

          <GatewayActions :can-register="canRegister" :dashboard-path="dashboardPath" />

          <ClientMarquee v-if="menuVisible('/tutorial')" />
        </div>
        <button type="button" class="gateway-next" @click="goTo(1)">
          {{ t('home.gateway.why') }} <DownOutlined aria-hidden="true" />
        </button>
      </section>
      <section v-for="(chapter, index) in journey" :key="chapter.title"
        class="gateway-page gateway-values" tabindex="-1" :aria-label="chapters[index + 1]">
        <div class="gateway-vision">
          <div class="gateway-flight-slot" aria-hidden="true"></div>
          <div class="gateway-vision-copy">
            <h2>{{ t('home.gateway.' + chapter.title) }}</h2>
            <p>{{ t('home.gateway.' + chapter.text) }}</p>
            <p class="gateway-signature">{{ t('home.gateway.' + chapter.note, { site: siteName }) }}</p>
          </div>
        </div>
        <button type="button" class="gateway-next" @click="goTo(index + 2)">
          {{ index === journey.length - 1 ? t('home.gateway.offer') : chapters[index + 2] }} <DownOutlined aria-hidden="true" />
        </button>
      </section>
      <section class="gateway-page gateway-benefits" tabindex="-1" :aria-label="chapters[chapters.length - 1]">
        <div class="gateway-benefits-inner">
          <h2>{{ t('home.gateway.offer') }}</h2>
          <div class="gateway-principles">
            <article v-for="item in benefits" :key="item.key">
              <component :is="item.icon" aria-hidden="true" />
              <h3>{{ t('home.gateway.' + item.key) }}</h3>
              <p>{{ t('home.gateway.' + item.key + 'Text') }}</p>
            </article>
          </div>
          <GatewayActions :can-register="canRegister" :dashboard-path="dashboardPath" />
          <nav v-if="menuVisible('/tutorial')" class="gateway-start-steps" :aria-label="t('home.gateway.start')">
            <RouterLink to="/tutorial/keys">{{ t('auth.page.createKeyStep') }}</RouterLink>
            <span aria-hidden="true">→</span>
            <RouterLink to="/tutorial/import">{{ t('auth.page.importStep') }}</RouterLink>
            <span aria-hidden="true">→</span>
            <RouterLink to="/tutorial/first-api">{{ t('auth.page.messageStep') }}</RouterLink>
          </nav>
          <button type="button" class="gateway-top" @click="goTo(0)">
            <UpOutlined aria-hidden="true" /> {{ t('home.gateway.start') }}
          </button>
        </div>
        <AuthSiteFooter />
      </section>
    </main>
    <GatewayFlight v-if="story" :story="story" />
  </div>
</template>

<style scoped>
.gateway-home {
  --gateway-title: #182235;
  --gateway-ink: #425066;
  --gateway-muted: #57637a;
  --gateway-tile: rgb(255 255 255 / 74%);
  --gateway-edge: rgb(65 83 122 / 10%);
  --gateway-base: #edf3ff;
  --gateway-sky: rgb(107 168 255 / 19%);
  --gateway-blush: rgb(255 150 198 / 17%);
  position: relative;
  height: 100dvh;
  overflow: clip;
  background: var(--gateway-base);
}
html.dark .gateway-home {
  --gateway-title: #f4f6fa;
  --gateway-ink: #ced4dc;
  --gateway-muted: #adb5c2;
  --gateway-tile: #242b39;
  --gateway-edge: rgb(204 215 239 / 11%);
  --gateway-base: #191e29;
  --gateway-sky: rgb(90 159 255 / 15%);
  --gateway-blush: rgb(244 137 191 / 11%);
}
.gateway-home, .gateway-values {
  box-shadow:
    inset 10vmin -7vmin 24vmin -9vmin var(--gateway-sky),
    inset -10vmin 7vmin 24vmin -9vmin var(--gateway-blush);
}
.gateway-home::before, .gateway-main::after {
  content: '';
  position: absolute;
  z-index: -1;
  inset: 0;
  pointer-events: none;
}
.gateway-home::before {
  background: url('../../assets/landing/gateway-grid.png') center / 176px 176px repeat;
  opacity: .12;
}
.gateway-main::after {
  background: url('../../assets/landing/gateway-providers.webp') center / min(100%, max(1160px, 184svh)) auto no-repeat;
}
html.dark .gateway-home::before { opacity: .11; }
html.dark .gateway-main::after { filter: brightness(.84); }
.gateway-home :deep(.auth-masthead-links [aria-current='page']) { color: var(--auth-accent); }
.gateway-home :deep(.auth-masthead), .gateway-home :deep(.auth-site-footer) { --auth-nav-ink: var(--gateway-ink); }
.gateway-home :deep(.auth-masthead) { flex: none; }
.gateway-story {
  position: relative;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  scroll-snap-type: y mandatory;
  scrollbar-width: none;
}
.gateway-story::-webkit-scrollbar { display: none; }
.gateway-story :deep(.gateway-page) {
  position: relative;
  isolation: isolate;
  min-height: 100%;
  scroll-snap-align: start;
  scroll-snap-stop: always;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  place-items: center;
  box-sizing: border-box;
}
.gateway-home .gateway-story:focus-visible, .gateway-story :deep(.gateway-page:focus) { outline: none; }
.gateway-chapters {
  position: absolute;
  z-index: 2;
  inset-inline-end: 12px;
  top: 55%;
  transform: translateY(-50%);
  display: grid;
}
.gateway-chapters button, .gateway-next {
  display: flex;
  align-items: center;
  justify-content: center;
  border: 0;
  background: transparent;
  cursor: pointer;
}
.gateway-chapters button { width: 30px; height: 28px; }
.gateway-chapters button::before {
  content: '';
  width: 7px;
  height: 7px;
  border-radius: 6px;
  background: var(--gateway-muted);
  opacity: .42;
  transition: height .2s;
}
.gateway-chapters button:hover::before, .gateway-chapters button[aria-current]::before { opacity: 1; background: var(--auth-accent); }
.gateway-chapters button[aria-current]::before { height: 21px; }
.gateway-main { padding: 44px 20px max(92px, 13svh); }
.gateway-next {
  position: absolute;
  bottom: 14px;
  min-height: 42px;
  padding: 6px 18px;
  gap: 10px;
  color: var(--gateway-ink);
  font-size: 14px;
}
.gateway-next:hover { color: var(--auth-accent); }
.gateway-next .anticon { font-size: 12px; }
@media (max-width: 820px) { .gateway-chapters { display: none; } }
@media (prefers-reduced-motion: reduce) {
  .gateway-story { scroll-snap-type: y proximity; }
  .gateway-chapters button::before { transition: none; }
}
.gateway-content {
  width: min(74vw, 820px);
  min-width: 0;
  text-align: center;
}
h1 {
  margin: 0;
  font-size: 64px;
  font-weight: 750;
  line-height: 1.2;
  color: var(--gateway-title);
  overflow-wrap: anywhere;
  text-wrap: balance;
}
.gateway-subtitle {
  overflow-wrap: anywhere;
  margin: 16px 0 0;
  font-size: 22px;
  font-weight: 500;
  line-height: 1.5;
  color: var(--gateway-ink);
  text-wrap: balance;
}
.gateway-values, .gateway-benefits {
  padding: 48px 54px 96px;
  text-align: center;
  color: var(--gateway-title);
}
.gateway-values { background: color-mix(in srgb, var(--auth-card) 44%, var(--gateway-base)); }
.gateway-values:nth-child(3) { background-color: color-mix(in srgb, #f8c380 5%, var(--auth-card)); }
.gateway-values:nth-child(4) { background-color: color-mix(in srgb, #46b9b3 7%, var(--auth-card)); }
.gateway-vision { width: min(100%, 1120px); }
.gateway-flight-slot {
  width: 100%;
  aspect-ratio: 1224 / 355;
  max-height: 35svh;
  margin: 0 auto 12px;
}
.gateway-page h2, .gateway-page h3 { margin: 0; color: var(--gateway-title); font-weight: 650; text-wrap: balance; }
.gateway-page h2 { font-size: 46px; line-height: 1.32; }
.gateway-vision p {
  max-width: 32em;
  margin: 24px auto 0;
  font-size: 18px;
  line-height: 1.95;
  text-wrap: balance;
  overflow-wrap: anywhere;
  color: var(--gateway-ink);
}
.gateway-vision .gateway-signature { margin-top: 14px; color: var(--gateway-muted); font-size: 15px; }
.gateway-benefits-inner { width: min(100%, 1000px); }
.gateway-principles {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  margin: 64px auto;
  text-align: start;
}
.gateway-principles article { padding: 4px 32px; }
.gateway-principles article + article { border-inline-start: 1px solid var(--gateway-edge); }
.gateway-principles .anticon { font-size: 32px; color: var(--auth-accent); }
.gateway-principles article:nth-child(2) .anticon { color: var(--auth-success); }
.gateway-principles article:nth-child(3) .anticon { color: var(--auth-warning); }
.gateway-principles h3 { font-size: 21px; margin: 18px 0 10px; }
.gateway-principles p { margin: 0; font-size: 16px; line-height: 1.85; color: var(--gateway-ink); }
.gateway-benefits :deep(.auth-site-footer) { position: absolute; inset: auto 0 0; }
.gateway-start-steps {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  align-items: center;
  gap: 0 clamp(6px, 1vw, 14px);
  margin-top: 12px;
  font-size: 13px;
  color: var(--gateway-muted);
}
.gateway-start-steps a { padding-block: 8px; color: inherit; }
.gateway-start-steps a:hover { color: var(--auth-accent); }
.gateway-top {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin-top: 15px;
  border: none;
  background: none;
  color: var(--gateway-muted);
  cursor: pointer;
  font-size: 14px;
  min-height: 40px;
}
.gateway-top:hover { color: var(--auth-accent); }
@media (max-width: 900px) {
  .gateway-values, .gateway-benefits { padding-inline: 32px; }
  .gateway-page h2 { font-size: 36px; }
  .gateway-principles article { padding-inline: 20px; }
}
@media (max-width: 740px) {
  .gateway-values, .gateway-benefits { padding: 32px 24px 88px; }
  .gateway-page h2 { font-size: 29px; }
  .gateway-vision p { font-size: 16px; line-height: 1.85; }
  .gateway-vision { overflow: hidden; }
  .gateway-flight-slot { width: 155%; max-width: none; margin-inline-start: -27.5%; }
  .gateway-principles { grid-template-columns: 1fr; max-width: 480px; margin: 30px auto 16px; gap: 24px; }
  .gateway-principles article { display: grid; grid-template-columns: 32px 1fr; padding: 0; gap: 4px 12px; }
  .gateway-principles article + article { border-inline-start: none; }
  .gateway-principles .anticon { font-size: 24px; grid-row: span 2; align-self: start; margin-top: 3px; }
  .gateway-principles h3 { font-size: 18px; margin: 0; }
  .gateway-principles p { font-size: 14px; line-height: 1.7; }
}
.gateway-story:not([data-chapter='0']) :deep(.client-track) { animation-play-state: paused; }
.gateway-home :deep(:focus-visible) { outline: 2px solid var(--auth-focus); outline-offset: 2px; }
@media (max-width: 1080px) { h1 { font-size: 48px; } }
@media (min-aspect-ratio: 5/6) and (min-width: 821px), (orientation: landscape) {
  h1 { max-width: min(52vw, 100%); margin-inline: auto; }
}
@media (max-aspect-ratio: 5/6), (max-width: 820px) and (orientation: portrait) {
  .gateway-main::after {
    background-image: url('../../assets/landing/gateway-providers-mobile.webp');
    background-size: auto 100%;
  }
  .gateway-content { width: min(100%, 820px); }
  .gateway-main { padding-block: max(90px, 13svh) max(120px, 17svh); }
}
@media (max-width: 820px), (max-aspect-ratio: 6/5) {
  .gateway-home :deep(.auth-masthead-links [aria-current='page']) { display: none; }
  h1 { font-size: 48px; }
}
@media (max-width: 620px) {
  .gateway-main { padding-inline: 12px; }
  h1 { font-size: 38px; }
  .gateway-subtitle { margin-top: 12px; font-size: 18px; }
}
@media (max-width: 360px) { h1 { font-size: 32px; } }
@media (max-height: 620px) and (orientation: landscape) { .gateway-main { padding-block: 24px 70px; } }
</style>
