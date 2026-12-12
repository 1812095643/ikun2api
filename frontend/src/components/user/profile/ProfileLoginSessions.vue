<script setup lang="ts">
import { computed, onUnmounted, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { LaptopOutlined, LogoutOutlined, MobileOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntModal from 'ant-design-vue/es/modal'
import AntSpin from 'ant-design-vue/es/spin'
import { listLoginSessions, revokeLoginSession, revokeOtherLoginSessions, type LoginSessions } from '@/api/user'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { formatDateTimeToMinute, formatRelativeTime } from '@/utils/format'

const props = defineProps<{ active: boolean }>()
const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const router = useRouter()
const data = shallowRef<LoginSessions | null>(null)
const loading = shallowRef(false)
const loadFailed = shallowRef(false)
const pending = shallowRef(false)
const target = shallowRef<{ id: string; current: boolean; device: string } | 'others' | null>(null)
let request: AbortController | undefined

const methods: Record<string, string> = {
  password: 'profile.sessions.password',
  passkey: 'profile.passkey.title',
  email: 'profile.authBindings.providers.email',
  linuxdo: 'profile.authBindings.providers.linuxdo',
  dingtalk: 'profile.authBindings.providers.dingtalk',
  wechat: 'profile.authBindings.providers.wechat',
  oidc: 'profile.sessions.oidc',
  github: 'GitHub',
  google: 'Google',
}

function deviceInfo(agent: string) {
  const browser = [
    [/Edg(?:e|A|iOS)?\//i, 'Edge'],
    [/MicroMessenger\//i, t('profile.authBindings.providers.wechat')],
    [/OP(?:R|iOS)\//i, 'Opera'],
    [/Firefox\/|FxiOS\//i, 'Firefox'],
    [/SamsungBrowser\//i, 'Samsung Internet'],
    [/Chrome\/|CriOS\//i, 'Chrome'],
    [/Safari\//i, 'Safari'],
  ].find(([pattern]) => (pattern as RegExp).test(agent))?.[1]
  const system = [
    [/Android/i, 'Android'],
    [/iPad/i, 'iPadOS'],
    [/iPhone|iPod/i, 'iOS'],
    [/Windows/i, 'Windows'],
    [/CrOS/i, 'ChromeOS'],
    [/Macintosh|Mac OS X/i, 'macOS'],
    [/Linux/i, 'Linux'],
  ].find(([pattern]) => (pattern as RegExp).test(agent))?.[1]
  return {
    name: [browser, system].filter(Boolean).join(' · ') || t('profile.sessions.unknownDevice'),
    mobile: /Android|iPhone|iPod|iPad|Mobile/i.test(agent),
  }
}

const rows = computed(() => {
  const sessions = data.value
  if (!sessions) return []
  return [...sessions.sessions].sort((a, b) =>
    Number(b.id === sessions.current_id) - Number(a.id === sessions.current_id) || b.last_active_at - a.last_active_at
  ).map(session => ({
    ...session,
    current: session.id === sessions.current_id,
    device: deviceInfo(session.user_agent),
    methodLabel: session.method === 'github' || session.method === 'google'
      ? methods[session.method]
      : t(methods[session.method] ?? 'common.unknown'),
    activeAt: new Date(session.last_active_at * 1000),
    expiresAt: new Date(session.expires_at * 1000),
  }))
})
const hasOthers = computed(() => !!data.value?.current_id && rows.value.some(row => !row.current))
const actionText = computed(() => {
  if (target.value === 'others') return t('profile.sessions.revokeOthers')
  if (target.value?.current) return t('nav.logout')
  return t('profile.sessions.revoke')
})

function cancelLoad() {
  request?.abort()
  request = undefined
  loading.value = false
}

async function load() {
  cancelLoad()
  const next = new AbortController()
  request = next
  loading.value = true
  loadFailed.value = false
  try {
    const result = await listLoginSessions(next.signal)
    if (request === next) data.value = result
  } catch {
    if (request === next) loadFailed.value = true
  } finally {
    if (request === next) {
      request = undefined
      loading.value = false
    }
  }
}

watch(() => props.active, (active) => {
  if (active) void load()
  else cancelLoad()
}, { immediate: true })
onUnmounted(cancelLoad)

async function confirm() {
  const selected = target.value
  if (!selected || pending.value) return
  pending.value = true
  cancelLoad()
  try {
    if (selected === 'others') {
      await revokeOtherLoginSessions()
    } else {
      await revokeLoginSession(selected.id)
    }
    target.value = null
    if (selected !== 'others' && selected.current) {
      await authStore.logout()
      await router.replace('/login')
      return
    }
    appStore.showSuccess(t('profile.sessions.revoked'))
    if (props.active) await load()
  } catch {
    appStore.showError(t('profile.sessions.revokeFailed'))
    if (props.active) await load()
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <section class="profile-surface profile-sessions" aria-labelledby="profile-sessions-title">
    <header class="profile-section-head">
      <div>
        <h2 id="profile-sessions-title" class="profile-section-title">{{ t('profile.sessions.title') }}</h2>
        <p class="profile-section-description">{{ t('profile.sessions.description') }}</p>
      </div>
      <div class="session-actions">
        <AntButton
          class="profile-control"
          size="small"
          :loading="loading"
          :disabled="pending"
          @click="load"
        >
          <template #icon><ReloadOutlined /></template>
          {{ t('common.refresh') }}
        </AntButton>
        <AntButton class="profile-control" size="small" :disabled="!hasOthers || loading || pending" @click="target = 'others'">
          <template #icon><LogoutOutlined /></template>
          {{ t('profile.sessions.revokeOthers') }}
        </AntButton>
      </div>
    </header>

    <div class="session-body" :aria-busy="loading">
      <AntAlert v-if="loadFailed" type="warning" show-icon :message="t('profile.sessions.loadFailed')" />
      <div v-else-if="loading && !data" class="session-state"><AntSpin /></div>
      <AntEmpty v-else-if="!rows.length" :description="t('profile.sessions.empty')" />
      <ul v-else class="session-list">
        <li v-for="session in rows" :key="session.id" class="session-row" :data-current="session.current || undefined">
          <div class="session-icon" aria-hidden="true">
            <MobileOutlined v-if="session.device.mobile" />
            <LaptopOutlined v-else />
          </div>
          <div class="session-main">
            <div class="session-name">
              <strong>{{ session.device.name }}</strong>
              <span v-if="session.current" class="session-current">{{ t('profile.sessions.current') }}</span>
            </div>
            <div class="session-meta">
              <span>IP {{ session.ip || '—' }}</span>
              <span>{{ t('profile.sessions.method', { method: session.methodLabel }) }}</span>
            </div>
            <div class="session-meta">
              <time :datetime="session.activeAt.toISOString()" :title="formatDateTimeToMinute(session.activeAt, locale)">
                {{ t('profile.sessions.lastActive', { time: formatRelativeTime(session.activeAt) }) }}
              </time>
              <time :datetime="session.expiresAt.toISOString()">
                {{ t('profile.sessions.expires', { time: formatDateTimeToMinute(session.expiresAt, locale) }) }}
              </time>
            </div>
          </div>
          <AntButton
            class="profile-control session-revoke"
            size="small"
            :type="session.current ? 'default' : 'text'"
            :disabled="loading || pending"
            :aria-label="session.current ? t('nav.logout') : t('profile.sessions.revokeDevice', { device: session.device.name })"
            @click="target = { id: session.id, current: session.current, device: session.device.name }"
          >
            {{ session.current ? t('nav.logout') : t('profile.sessions.revoke') }}
          </AntButton>
        </li>
      </ul>
    </div>

    <AntModal
      :open="target !== null"
      :title="actionText"
      :ok-text="actionText"
      :cancel-text="t('common.cancel')"
      :ok-button-props="{ danger: true }"
      :confirm-loading="pending"
      :mask-closable="!pending"
      :keyboard="!pending"
      :closable="!pending"
      centered
      :width="420"
      @ok="confirm"
      @cancel="!pending && (target = null)"
    >
      <p v-if="target === 'others'">{{ t('profile.sessions.confirmOthers') }}</p>
      <p v-else-if="target?.current">{{ t('profile.sessions.confirmCurrent') }}</p>
      <p v-else-if="target">{{ t('profile.sessions.confirmDevice', { device: target.device }) }}</p>
    </AntModal>
  </section>
</template>

<style scoped>
.session-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.session-body {
  padding: 0 var(--profile-pad) 4px;
}

.session-state {
  display: grid;
  min-height: 92px;
  place-items: center;
}

.session-body > :is(.ant-alert, .ant-empty) {
  margin-bottom: 14px;
}

.session-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.session-row {
  display: grid;
  grid-template-columns: 40px minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 13px 0;
}

.session-row + .session-row {
  border-top: 1px solid var(--ikun-line);
}

.session-icon {
  display: grid;
  width: 40px;
  height: 40px;
  place-items: center;
  border-radius: 12px;
  background: var(--ikun-nav-hover);
  color: var(--ikun-text);
  font-size: 18px;
}

[data-current] .session-icon {
  color: var(--ikun-accent);
  background: color-mix(in srgb, var(--ikun-accent) 9%, var(--ikun-panel));
}

.session-main {
  display: grid;
  gap: 3px;
  min-width: 0;
  color: var(--ikun-text);
  overflow-wrap: anywhere;
}

.session-name,
.session-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 3px 8px;
}

.session-name strong {
  font-size: 14px;
  font-weight: 600;
}

.session-current {
  padding: 1px 7px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--ikun-accent) 9%, var(--ikun-panel));
  color: var(--ikun-accent);
  font-size: 11px;
  font-weight: 600;
}

.session-meta {
  color: var(--ikun-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.session-meta > :nth-child(2)::before {
  margin-inline-end: 8px;
  content: "·";
}

@container (max-width: 420px) {
  .session-row {
    grid-template-columns: 34px minmax(0, 1fr);
    row-gap: 5px;
  }
  .session-icon {
    width: 34px;
    height: 34px;
  }
  .session-revoke {
    grid-column: 2;
    justify-self: start;
  }
}
</style>
