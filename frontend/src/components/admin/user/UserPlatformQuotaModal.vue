<script setup lang="ts">
import { ref, reactive, watch, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import { platformQuotaPlatforms } from '@/api/admin/users'
import type { AdminUser, PlatformQuotaItem, PlatformQuotaPlatform, PlatformQuotaWindow } from '@/types'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import UserConfirm from './UserConfirm.vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSpin from 'ant-design-vue/es/spin'
import AntTable from 'ant-design-vue/es/table'


const props = defineProps<{ show: boolean; user: AdminUser | null }>()
const emit = defineEmits(['close', 'success'])

const { t } = useI18n()
const appStore = useAppStore()

interface QuotaRow {
  platform: PlatformQuotaPlatform
  daily_limit_usd: number | null
  weekly_limit_usd: number | null
  monthly_limit_usd: number | null
  daily_usage_usd: number
  weekly_usage_usd: number
  monthly_usage_usd: number
}

const hasActiveSubscription = computed(() =>
  props.user?.subscriptions?.some((s) => s.status === 'active') ?? false
)

const loading = ref(false)
const submitting = ref(false)
const resetting = reactive<Record<string, boolean>>({})
const quotas = ref<QuotaRow[]>([])
// 已保存且至少配置了一档限额的平台。只有这些平台在后端有配额记录，重置用量窗口才有对象。
const savedConfigured = ref<Set<PlatformQuotaPlatform>>(new Set())

function configuredPlatforms(items: PlatformQuotaItem[]): Set<PlatformQuotaPlatform> {
  const out = new Set<PlatformQuotaPlatform>()
  for (const it of items) {
    if (it.daily_limit_usd != null || it.weekly_limit_usd != null || it.monthly_limit_usd != null) {
      out.add(it.platform)
    }
  }
  return out
}

function emptyRow(p: PlatformQuotaPlatform): QuotaRow {
  return {
    platform: p,
    daily_limit_usd: null,
    weekly_limit_usd: null,
    monthly_limit_usd: null,
    daily_usage_usd: 0,
    weekly_usage_usd: 0,
    monthly_usage_usd: 0,
  }
}

function normalize(items: PlatformQuotaItem[]): QuotaRow[] {
  const byPlatform = new Map<string, PlatformQuotaItem>()
  for (const it of items) byPlatform.set(it.platform, it)
  const platforms = platformQuotaPlatforms()
  const rows = platforms.map((p) => {
    const it = byPlatform.get(p)
    if (!it) return emptyRow(p)
    return {
      platform: p,
      daily_limit_usd: it.daily_limit_usd ?? null,
      weekly_limit_usd: it.weekly_limit_usd ?? null,
      monthly_limit_usd: it.monthly_limit_usd ?? null,
      daily_usage_usd: it.daily_usage_usd ?? 0,
      weekly_usage_usd: it.weekly_usage_usd ?? 0,
      monthly_usage_usd: it.monthly_usage_usd ?? 0,
    }
  })
  // 稳健性护栏：保留响应中前端未收录（后端新加）的平台行。整体替换语义下丢弃
  // 这些行，管理员不做任何修改直接保存也会软删其配额（限额 fail-open）。
  // platform 在前端收录前以服务端返回值透传（服务端返回即其白名单成员）。
  for (const it of items) {
    // PUT /admin/users/:id/platform-quotas 是整体替换语义：列表缺平台 = 保存即静默删行。
    if (platforms.includes(it.platform)) continue
    rows.push({
      platform: it.platform as PlatformQuotaPlatform,
      daily_limit_usd: it.daily_limit_usd ?? null,
      weekly_limit_usd: it.weekly_limit_usd ?? null,
      monthly_limit_usd: it.monthly_limit_usd ?? null,
      daily_usage_usd: it.daily_usage_usd ?? 0,
      weekly_usage_usd: it.weekly_usage_usd ?? 0,
      monthly_usage_usd: it.monthly_usage_usd ?? 0,
    })
  }
  return rows
}

const periods = ['daily', 'weekly', 'monthly'] as const
const columns = computed(() => ['platform', ...periods].map(key => ({
  key, dataIndex: key, title: t(`admin.users.platformQuota.columns.${key}`), width: key === 'platform' ? 175 : 174
})))
const failed = ref(false)
const busy = computed(() => submitting.value || Object.values(resetting).some(Boolean))
const confirmation = ref<{ message:string; platform?:PlatformQuotaPlatform; period?:PlatformQuotaWindow }>()
let version = 0
async function load() {
  if (!props.user) return
  const current = ++version
  loading.value = true
  failed.value = false
  quotas.value = []
  try {
    const data = await adminAPI.users.getPlatformQuotas(props.user.id)
    if (current !== version) return
    quotas.value = normalize(data.platform_quotas || [])
    savedConfigured.value = configuredPlatforms(data.platform_quotas || [])
  } catch {
    if (current === version) failed.value = true
  } finally {
    if (current === version) loading.value = false
  }
}
watch([() => props.show, () => props.user?.id], ([open]) => {
  version++
  confirmation.value = undefined
  if (open) void load()
}, { immediate:true })
function askReset(platform: PlatformQuotaPlatform, period: PlatformQuotaWindow) {
  const label = t(`admin.users.platformQuota.window${period.charAt(0).toUpperCase() + period.slice(1)}`)
  confirmation.value = { platform, period, message: t('admin.users.platformQuota.reset.confirm', { platform, window:label }) }
}
function confirmAction() {
  const action = confirmation.value
  confirmation.value = undefined
  if (!action || busy.value) return
  if (action.platform && action.period) {
    void onReset(action.platform, action.period)
    return
  }
  for (const row of quotas.value) {
    for (const period of periods) row[`${period}_limit_usd`] = null
  }
}

async function onSave() {
  if (!props.user || busy.value || failed.value || loading.value || !quotas.value.length) return
  // 拒绝非法数值，避免 normalizeLimit 将其静默转换为 null（无限额）。
  const invalid: string[] = []
  for (const row of quotas.value) {
    for (const win of ['daily', 'weekly', 'monthly'] as const) {
      const v = row[`${win}_limit_usd` as const]
      if (typeof v === 'number' && (!Number.isFinite(v) || v < 0)) {
        invalid.push(`${row.platform}.${win}`)
      }
    }
  }
  if (invalid.length > 0) {
    appStore.showError(t('admin.users.platformQuota.invalidNumber', { fields: invalid.join(', ') }))
    return
  }

  submitting.value = true
  try {
    const payload = quotas.value.map((r) => ({
      platform: r.platform,
      daily_limit_usd: normalizeLimit(r.daily_limit_usd),
      weekly_limit_usd: normalizeLimit(r.weekly_limit_usd),
      monthly_limit_usd: normalizeLimit(r.monthly_limit_usd),
    }))
    await adminAPI.users.updatePlatformQuotas(props.user.id, payload)
    appStore.showSuccess(t('admin.users.platformQuota.updateSuccess'))
    emit('success')
    emit('close')
  } catch (e: any) {
    appStore.showError(e?.response?.data?.message || t('admin.users.platformQuota.updateFailed'))
  } finally {
    submitting.value = false
  }
}

// 仅在合法输入下返回数字：null/undefined/NaN/±Inf/负数 → null（视为"无限额"）。
// 调用方在保存前拦截非法数值（见 onSave）。
function normalizeLimit(v: number | null | undefined): number | null {
  if (v === null || v === undefined) return null
  if (typeof v === 'number' && Number.isFinite(v) && v >= 0) return v
  return null
}

async function onReset(platform: PlatformQuotaPlatform, quotaWindow: PlatformQuotaWindow) {
  if (!props.user || busy.value || !savedConfigured.value.has(platform)) return
  const current = version
  const windowLabel = t(`admin.users.platformQuota.window${quotaWindow.charAt(0).toUpperCase() + quotaWindow.slice(1)}`)
  const key = `${platform}.${quotaWindow}`
  resetting[key] = true
  try {
    const data = await adminAPI.users.resetPlatformQuotaWindow(props.user.id, platform, quotaWindow)
    if (current !== version) return
    // 重置只影响用量，不能用服务端的旧限额覆盖同一抽屉里尚未保存的编辑。
    const usage = normalize(data.platform_quotas || []).find(row => row.platform === platform)
    const draft = quotas.value.find(row => row.platform === platform)
    if (draft && usage) draft[`${quotaWindow}_usage_usd`] = usage[`${quotaWindow}_usage_usd`]
    emit('success')
    savedConfigured.value = configuredPlatforms(data.platform_quotas || [])
    appStore.showSuccess(t('admin.users.platformQuota.reset.success', { platform, window: windowLabel }))
  } catch (e: any) {
    appStore.showError(e?.response?.data?.message || t('admin.users.platformQuota.reset.failed'))
  } finally {
    resetting[key] = false
  }
}
</script>
<template>
  <BusinessDrawer :open="show" :title="`${t('admin.users.platformQuota.title')} · ${user?.email ?? ''}`" :width="820" :busy="busy" @close="emit('close')">
    <AntAlert v-if="hasActiveSubscription" type="warning" show-icon :message="t('admin.users.platformQuota.subscriptionWarning')" />
    <AntSpin v-if="loading" />
    <AntAlert v-else-if="failed" type="warning" :message="t('admin.users.failedToLoad')"><template #action><AntButton @click="load">{{ t('common.refresh') }}</AntButton></template></AntAlert>
    <AntTable v-else class="user-quota" size="small" row-key="platform" :columns="columns" :data-source="quotas" :pagination="false" :scroll="{x:697}">
      <template #bodyCell="{column, record: row}">
        <div v-if="column.key === 'platform'" class="quota-label"><PlatformBrandIcon :platform="row.platform" />{{ row.platform }}</div>
        <template v-else>
          <div class="quota-input">
            <AntInput type="number" min="0" step="0.01" :aria-label="`${row.platform} · ${column.title}`" :value="row[`${column.key}_limit_usd`] ?? ''" :disabled="busy" :placeholder="t('admin.users.platformQuota.placeholder')" @update:value="v => row[`${column.key}_limit_usd`] = v === '' ? null : Number(v)" />
            <AntButton type="text" size="small" :disabled="busy || !savedConfigured.has(row.platform)" :title="t(savedConfigured.has(row.platform) ? 'admin.users.platformQuota.reset.button' : 'admin.users.platformQuota.reset.unavailable')" @click="askReset(row.platform, column.key as PlatformQuotaWindow)">↻</AntButton>
          </div>
          <small>{{ t('admin.users.platformQuota.columns.usage') }} ${{ row[`${column.key}_usage_usd`].toFixed(2) }}</small>
        </template>
      </template>
    </AntTable>
    <template #footer>
      <AntButton danger type="text" style="margin-inline-end:auto" :disabled="loading || failed || busy" @click="confirmation = {message:t('admin.users.platformQuota.clearAllConfirm')}">{{ t('admin.users.platformQuota.clearAll') }}</AntButton>
      <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" :loading="submitting" :disabled="loading || failed || busy" @click="onSave">{{ t('admin.users.platformQuota.save') }}</AntButton>
    </template>
  </BusinessDrawer>
  <UserConfirm :show="!!confirmation" :title="t('admin.users.platformQuota.title')" :message="confirmation?.message || ''" danger @confirm="confirmAction" @cancel="confirmation = undefined" />
</template>
<style scoped>
.quota-label,.quota-input { display:flex; align-items:center; gap:6px; }
.quota-input .ant-input { min-width:0; }
.user-quota { margin-top:10px; }
small { display:block; margin-top:3px; color:var(--ikun-muted); font-size:13px; font-variant-numeric:tabular-nums; }
</style>
