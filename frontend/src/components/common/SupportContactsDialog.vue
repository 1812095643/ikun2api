<script setup lang="ts">
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { MessageOutlined, RightOutlined, TeamOutlined, UserOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntModal from 'ant-design-vue/es/modal'
import AntSpin from 'ant-design-vue/es/spin'
import { getSupportContacts, type SupportContact } from '@/api/supportContacts'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ open: boolean; zIndex?: number }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const app = useAppStore()
const route = useRoute()
const router = useRouter()
const { menuVisible } = useMenuVisibility()
const contacts = shallowRef<SupportContact[]>([])
const previewContact = shallowRef<SupportContact>()
const pending = shallowRef(false)
const failed = shallowRef(false)
let controller: AbortController | undefined

const legacyText = computed(() => app.contactInfo.trim())
const canOpenTickets = computed(() => route.name !== 'WorkspaceTickets' && menuVisible('/tickets'))
const displayedContacts = computed(() => previewContact.value ? [previewContact.value] : contacts.value)
const methods = [
  { key: 'group_qrs', title: 'supportContacts.community', icon: TeamOutlined },
  { key: 'support_qrs', title: 'supportContacts.personal', icon: UserOutlined },
] as const

async function loadLocalSample(): Promise<SupportContact> {
  const { default: QRCode } = await import('qrcode')
  const [group, personal] = await Promise.all([
    QRCode.toDataURL('DEMO: Support group', { scale: 8 }),
    QRCode.toDataURL('DEMO: Personal support', { scale: 8 }),
  ])
  return { name: '', text: '', group_qrs: [group], support_qrs: [personal] }
}

async function load() {
  controller?.abort()
  controller = new AbortController()
  const { signal } = controller
  pending.value = true
  failed.value = false
  previewContact.value = undefined
  try {
    const result = await getSupportContacts(signal)
    if (signal.aborted) return
    contacts.value = result
    // 示例只用于没有配置真实联系方式的本机开发预览。
    if (import.meta.env.DEV && !result.length && !legacyText.value &&
      ['localhost', '127.0.0.1', '[::1]'].includes(window.location.hostname)) {
      const sample = await loadLocalSample().catch(() => undefined)
      if (!signal.aborted) previewContact.value = sample
    }
  } catch {
    if (!signal.aborted) failed.value = true
  } finally {
    if (!signal.aborted) pending.value = false
  }
}

function openTickets() {
  emit('close')
  app.setMobileOpen(false)
  void router.push({ name: 'WorkspaceTickets' })
}

watch(() => props.open, open => {
  if (open) void load()
  else controller?.abort()
}, { immediate: true })
onScopeDispose(() => controller?.abort())
</script>

<template>
  <AntModal :open="open" :title="t('common.contactSupport')" :width="620" :z-index="zIndex" :footer="null"
    wrap-class-name="ikun-support-modal" centered destroy-on-close @cancel="emit('close')">
    <div class="support-contacts">
      <div v-if="canOpenTickets" class="support-ticket">
        <span class="support-ticket-icon" aria-hidden="true"><MessageOutlined /></span>
        <div class="support-ticket-copy">
          <h3>{{ t('supportContacts.ticketTitle') }}</h3>
          <p>{{ t('supportContacts.ticketHint') }}</p>
        </div>
        <AntButton type="primary" class="support-ticket-action" @click="openTickets">
          {{ t('supportContacts.ticketAction') }} <RightOutlined aria-hidden="true" />
        </AntButton>
      </div>
      <p v-if="legacyText" class="support-contact-note">{{ legacyText }}</p>
      <div v-if="pending" class="support-feedback" role="status">
        <AntSpin size="small" /> {{ t('common.loading') }}
      </div>
      <div v-else-if="failed" class="support-feedback" role="alert">
        {{ t('supportContacts.loadFailed') }}
        <AntButton size="small" @click="load">{{ t('common.refresh') }}</AntButton>
      </div>
      <p v-else-if="!displayedContacts.length && !legacyText" class="support-feedback">{{ t('supportContacts.empty') }}</p>
      <template v-else>
        <p v-if="previewContact" class="support-sample-label">{{ t('supportContacts.sampleLabel') }}</p>
        <section v-for="(contact, index) in displayedContacts" :key="index" class="support-contact">
          <h3 v-if="contact.name">{{ contact.name }}</h3>
          <p v-if="contact.text" class="support-contact-note">{{ contact.text }}</p>
          <div v-if="contact.group_qrs?.length || contact.support_qrs?.length" class="support-methods">
            <template v-for="method in methods" :key="method.key">
              <div v-if="contact[method.key]?.length" class="support-method">
                <div class="support-method-heading">
                  <component :is="method.icon" aria-hidden="true" />
                  <span>{{ t(method.title) }}</span>
                </div>
                <div class="support-code-grid">
                  <img v-for="(url, number) in contact[method.key]" :key="number" :src="url" loading="lazy" decoding="async"
                    :alt="t('supportContacts.codeAlt', { name: contact.name || t(method.title), type: t('supportContacts.' + method.key), number: number + 1 })" />
                </div>
              </div>
            </template>
          </div>
        </section>
      </template>
    </div>
  </AntModal>
</template>

<style scoped>
:global(.ikun-support-modal) {
  --support-inset: clamp(12px, 4vw, 20px);
}
:global(.ikun-support-modal .ant-modal) {
  max-width: calc(100vw - 24px);
}
:global(.ikun-support-modal .ant-modal-content) {
  overflow: hidden;
  padding: 0;
  border: 1px solid var(--ikun-card-border);
  border-radius: 12px;
  background: var(--ikun-panel);
  color: var(--ikun-text);
}
:global(.ikun-support-modal .ant-modal-header) {
  margin: 0;
  padding: 15px 54px 15px var(--support-inset);
  border-block-end: 1px solid var(--ikun-line);
  background: var(--ikun-panel);
}
.support-contacts {
  display: grid;
  gap: 14px;
  max-height: calc(100dvh - 82px);
  padding: var(--support-inset);
  overflow: auto;
  overscroll-behavior: contain;
}
.support-ticket {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border: 1px solid var(--ikun-card-border);
  border-radius: var(--ikun-radius);
  background: color-mix(in srgb, var(--ikun-accent) 4%, var(--ikun-panel));
}
.support-ticket-icon {
  display: grid;
  inline-size: 38px;
  block-size: 38px;
  place-items: center;
  border-radius: var(--ikun-radius);
  background: color-mix(in srgb, var(--ikun-accent) 11%, var(--ikun-panel));
  color: var(--ikun-accent);
  font-size: 17px;
}
.support-ticket-copy h3, .support-contact h3 { margin: 0; font-size: 14px; font-weight: 600; overflow-wrap: anywhere; }
.support-ticket-copy p { margin: 3px 0 0; color: var(--ikun-muted); font-size: 12px; }
.support-ticket-action { display: inline-flex; align-items: center; justify-content: center; gap: 5px; }
.support-ticket-action :deep(.anticon) { margin: 0; font-size: 11px; }
.support-contact { display: grid; gap: 8px; }
.support-contact + .support-contact { border-block-start: 1px solid var(--ikun-line); padding-block-start: 14px; }
.support-contact-note { margin: 0; color: var(--ikun-muted); white-space: pre-wrap; overflow-wrap: anywhere; }
.support-feedback {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  margin: 0;
  color: var(--ikun-muted);
  font-size: 13px;
}
.support-feedback[role='status'] { justify-content: center; padding-block: 6px; }
.support-sample-label { margin: 2px 0 -6px; color: var(--ikun-muted); font-size: 12px; }
.support-methods { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 142px), 1fr)); gap: 10px; }
.support-method {
  display: grid;
  align-content: start;
  gap: 11px;
  min-width: 0;
  padding: clamp(8px, 2vw, 14px);
  border: 1px solid var(--ikun-card-border);
  border-radius: var(--ikun-radius);
  background: color-mix(in srgb, var(--ikun-canvas) 55%, var(--ikun-panel));
}
.support-method-heading { display: flex; align-items: center; gap: 7px; font-weight: 600; font-size: 13px; }
.support-method-heading :deep(.anticon) { color: var(--ikun-accent); flex: none; }
.support-code-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 112px), 1fr));
  justify-items: center;
  gap: 8px;
}
.support-code-grid img {
  display: block;
  width: min(100%, 156px);
  aspect-ratio: 1;
  border-radius: 6px;
  background: #fff;
  object-fit: contain;
}
@media (max-width: 440px) {
  .support-ticket { grid-template-columns: auto minmax(0, 1fr); gap: 8px 10px; }
  .support-ticket-action { grid-column: 2; justify-self: start; }
}
</style>
