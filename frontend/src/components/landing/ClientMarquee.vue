<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import { PauseOutlined, CaretRightOutlined } from '@ant-design/icons-vue'
import claudeCode from '@/assets/icons/clients/claude-code.png'
import claudeDesktop from '@/assets/icons/clients/claude-desktop.png'
import codex from '@/assets/icons/clients/codex.png'
import gemini from '@/assets/icons/clients/gemini-cli.png'
import vscode from '@/assets/icons/clients/vscode.png'
import openclaw from '@/assets/icons/clients/openclaw.png'
import cherry from '@/assets/icons/clients/cherry.png'
import lobechat from '@/assets/icons/clients/lobechat.png'
import immersive from '@/assets/icons/clients/immersive.png'
import ccswitch from '@/assets/icons/clients/ccswitch.png'
import antigravity from '@/assets/icons/providers/antigravity.svg'
import opencode from '@/assets/icons/providers/opencode.svg'
import opencodeDark from '@/assets/icons/providers/opencode-dark.svg'
import grok from '@/assets/icons/providers/grok.png'

const { t } = useI18n()
const paused = ref(false)
type Client = { name: string; guide: string; icon: string; darkIcon?: string }
const clients = computed<Client[][]>(() => [
  [
    { name: 'Claude Code', icon: claudeCode, guide: 'claude' },
    { name: 'Codex', icon: codex, guide: 'codex' },
    { name: 'Gemini CLI', icon: gemini, guide: 'gemini-cli' },
    { name: 'OpenCode', icon: opencode, darkIcon: opencodeDark, guide: 'opencode' },
    { name: 'Antigravity CLI', icon: antigravity, guide: 'antigravity' },
    { name: 'Grok Build', icon: grok, guide: 'grok-build' },
  ],
  [
    { name: 'VS Code', icon: vscode, guide: 'codex' },
    { name: 'OpenClaw', icon: openclaw, guide: 'openclaw' },
    { name: 'Cherry Studio', icon: cherry, guide: 'cherry' },
    { name: 'LobeChat', icon: lobechat, guide: 'lobechat' },
    { name: t('home.prism.steps.immersiveTranslate'), icon: immersive, guide: 'immersive' },
    { name: 'CC Switch', icon: ccswitch, guide: 'ccswitch' },
    { name: 'Claude Desktop', icon: claudeDesktop, guide: 'desktop' },
  ],
])

function revealGuide(event: FocusEvent) {
  const link = event.currentTarget as HTMLAnchorElement
  if (link.matches(':focus-visible')) link.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'instant' })
}
</script>

<template>
  <section class="client-marquee" :class="{ 'is-paused': paused }" :aria-label="t('home.gateway.clients')">
    <AntButton type="text" size="small" shape="circle" class="client-toggle"
      :aria-label="t(paused ? 'home.gateway.resume' : 'home.gateway.pause')"
      :title="t(paused ? 'home.gateway.resume' : 'home.gateway.pause')" @click="paused = !paused">
      <template #icon><CaretRightOutlined v-if="paused" /><PauseOutlined v-else /></template>
    </AntButton>
    <div v-for="(row, index) in clients" :key="index" class="client-lane">
      <div class="client-track" :class="{ reverse: index === 1 }">
        <!-- 两组等宽，末尾间距算在组内，循环接缝与普通间距一致。副本只响应指针。 -->
        <div v-for="copy in 2" :key="copy" class="client-group" :aria-hidden="copy === 2 || undefined">
          <a v-for="client in row" :key="client.name" :href="'/tutorial/' + client.guide" target="_blank" rel="noopener noreferrer"
            :tabindex="copy === 2 ? -1 : undefined" :aria-label="t('home.gateway.openGuide', { name: client.name })"
            @focus="revealGuide">
            <img :src="client.icon" :class="{ 'has-dark': client.darkIcon, 'codex-icon': client.icon === codex }" width="18" height="18" alt="" />
            <img v-if="client.darkIcon" :src="client.darkIcon" class="dark-icon" width="18" height="18" alt="" />
            {{ client.name }}
          </a>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.client-marquee { position: relative; margin-block-start: 32px; color: var(--gateway-ink); }
.client-toggle.ant-btn {
  position: absolute;
  z-index: 1;
  inset-inline-end: 0;
  top: 50%;
  transform: translateY(-50%);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  background: var(--auth-card);
  color: var(--gateway-muted);
  font-size: 12px;
}
.client-lane {
  overflow: clip;
  mask-image: linear-gradient(90deg, transparent, #000 10%, #000 90%, transparent);
  padding-block: 5px;
}
.client-track, .client-group { display: flex; width: max-content; }
.client-track { animation: client-scroll 34s linear infinite; }
.client-track.reverse { animation-direction: reverse; animation-duration: 39s; animation-delay: -12s; }
.client-group { gap: 10px; padding-inline: 5px; }
.client-group a {
  scroll-margin-inline: 5px;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 38px;
  padding-inline: 15px;
  background: var(--gateway-tile);
  border: 1px solid var(--gateway-edge);
  border-radius: 20px;
  font-size: 14px;
  font-weight: 500;
  color: var(--gateway-title);
  white-space: nowrap;
  transition: background-color .16s, color .16s, border-color .16s;
}
.client-group a:is(:hover, :focus-visible) {
  color: var(--auth-accent);
  border-color: var(--auth-accent);
  background: var(--auth-card);
}
.client-group img { display: block; width: 18px; height: 18px; object-fit: contain; flex: none; }
.client-group .codex-icon { border-radius: 5px; background: #171717; padding: 2px; }
.client-group .dark-icon, html.dark .client-group .has-dark { display: none; }
html.dark .client-group .dark-icon { display: block; }
@keyframes client-scroll { to { transform: translateX(-50%); } }
.is-paused .client-track { animation-play-state: paused; }
@media (hover: hover) {
  .client-marquee:not(:hover, :focus-within, .is-paused) .client-toggle { opacity: 0; pointer-events: none; }
  .client-lane:hover .client-track { animation-play-state: paused; }
}
@media (hover: none) {
  .client-marquee { padding-inline: 30px; }
  .is-paused .client-lane { mask-image: none; overflow-x: auto; scrollbar-width: none; }
  .is-paused .client-track { animation: none; }
  .is-paused .client-group[aria-hidden] { display: none; }
}
/* 键盘聚焦时先移除位移和副本，避免焦点进入遮罩区域。 */
.client-lane:has(:focus-visible) { mask-image: none; overflow-x: auto; scrollbar-width: none; }
.client-lane:has(:focus-visible) .client-track { animation: none; }
.client-lane:has(:focus-visible) .client-group[aria-hidden] { display: none; }
@media (max-width: 820px), (max-height: 740px) {
  .client-marquee { margin-block-start: 20px; }
}
@media (prefers-reduced-motion: reduce) {
  .client-marquee { padding-inline: 0; }
  .client-toggle.ant-btn, .client-group[aria-hidden] { display: none; }
  .client-lane { mask-image: none; overflow-x: auto; scrollbar-width: thin; }
  .client-track { animation: none; }
}
</style>
