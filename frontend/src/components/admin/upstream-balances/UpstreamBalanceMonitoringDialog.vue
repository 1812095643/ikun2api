<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSwitch from 'ant-design-vue/es/switch'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import { parseRecipients } from './monitoring'
import { upstreamBalancesAPI, type BalanceMonitoring, type BalanceDefaults } from '@/api/upstreamBalances'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  initial: BalanceDefaults
  scope: { ids: string[]; label: string; units: string[]; defaults: boolean }
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const app = useAppStore()
const isDefault = props.scope.defaults
const form = reactive({ ...props.initial })
const recipients = ref(props.initial.recipients.join('\n'))
const saving = ref(false)
const error = ref('')
const selected = reactive({ enabled: isDefault, interval: isDefault, recipients: isDefault, threshold: isDefault })
const units = [...new Set([...props.scope.units, ...(isDefault ? ['USD', 'CNY', ...Object.keys(form.thresholds || {})] : [])])]
const prices = reactive(units.map(unit => ({ unit, active: isDefault && form.thresholds?.[unit] != null, amount: form.thresholds?.[unit] ?? form.threshold })))
const hasChanges = computed(() => Object.values(selected).some(Boolean) || prices.some(row => row.active))
async function save() {
  if (saving.value || !hasChanges.value) return
  error.value = ''
  const patch: Partial<BalanceMonitoring> = {}
  if (selected.enabled) patch.monitor_enabled = form.monitor_enabled
  if (selected.interval) {
    if (!Number.isInteger(form.interval_minutes) || form.interval_minutes < 5 || form.interval_minutes > 1440) {
      error.value = '请填写 5 至 1440 分钟的检查间隔。'; return
    }
    patch.interval_minutes = form.interval_minutes
  }
  if (selected.recipients) {
    const list = parseRecipients(recipients.value)
    if (!list) { error.value = '请填写有效的提醒邮箱，最多 10 个。'; return }
    patch.recipients = list
  }
  const activePrices = prices.filter(row => row.active)
  const valid = (n: number) => Number.isFinite(n) && n >= 0 && n <= 1e12
  if ((selected.threshold && !valid(form.threshold)) || activePrices.some(row => !valid(row.amount))) {
    error.value = '请填写有效的非负阈值。'; return
  }
  if (selected.threshold) patch.threshold = form.threshold
  if (activePrices.length || isDefault) patch.thresholds = Object.fromEntries(activePrices.map(row => [row.unit, row.amount]))
  saving.value = true
  try {
    if (isDefault) {
      await upstreamBalancesAPI.saveDefaults({ ...form, ...patch })
      app.showSuccess('已保存新上游的默认规则')
    } else {
      const result = await upstreamBalancesAPI.patchMonitoring(patch, props.scope.ids)
      app.showSuccess(result.affected ? `已更新 ${result.affected} 个上游的告警` : '所选上游已使用这套设置')
    }
    emit('saved')
    emit('close')
  } catch (e) { error.value = extractApiErrorMessage(e, '暂时无法保存，请稍后重试。') }
  finally { saving.value = false }
}
</script>

<template>
  <AccountDrawer show :title="isDefault ? '新上游默认规则' : '批量设置余额告警'" :busy="saving" @close="emit('close')">
    <form id="upstream-balance-monitoring" @submit.prevent="save">
      <p v-if="isDefault" class="hint">只对以后新增的上游生效，已有上游保持原设置。</p>
      <div v-else class="scope"><span>{{ scope.label }} · {{ scope.ids.length }} 个上游</span><span class="hint">只修改勾选的字段</span></div>
      <div v-if="isDefault" class="field"><label for="first-query">首次发现时查询余额</label><AntSwitch id="first-query" v-model:checked="form.first_check" :disabled="saving" /></div>
      <div class="field">
        <AntCheckbox v-if="!isDefault" v-model:checked="selected.enabled" :disabled="saving">余额监控</AntCheckbox>
        <label v-else for="default-monitor">自动监控余额</label>
        <AntSwitch id="default-monitor" v-model:checked="form.monitor_enabled" :disabled="!selected.enabled || saving" checked-children="开启" un-checked-children="关闭" />
      </div>
      <div class="field">
        <AntCheckbox v-if="!isDefault" v-model:checked="selected.interval" :disabled="saving">检查间隔</AntCheckbox>
        <label v-else for="default-interval">检查间隔</label>
        <AntInputNumber id="default-interval" v-model:value="form.interval_minutes" :min="5" :max="1440" :precision="0" addon-after="分钟" :disabled="!selected.interval || saving" />
      </div>
      <section>
        <div class="heading">低余额提醒阈值</div>
        <div v-for="price in prices" :key="price.unit" class="field">
          <AntCheckbox v-model:checked="price.active" :disabled="saving">{{ price.unit }}</AntCheckbox>
          <AntInputNumber v-model:value="price.amount" :min="0" :max="1e12" :disabled="!price.active || saving" :aria-label="`${price.unit} 阈值`" />
        </div>
        <div class="field">
          <AntCheckbox v-if="!isDefault" v-model:checked="selected.threshold" :disabled="saving">通用阈值</AntCheckbox>
          <label v-else for="default-threshold">通用阈值</label>
          <AntInputNumber id="default-threshold" v-model:value="form.threshold" :min="0" :max="1e12" :disabled="!selected.threshold || saving" />
        </div>
        <p class="hint">没有单独设置的币种使用通用阈值，按上游返回的单位判断。</p>
      </section>
      <section>
        <AntCheckbox v-if="!isDefault" v-model:checked="selected.recipients" :disabled="saving">替换提醒邮箱</AntCheckbox>
        <label v-else for="default-emails">提醒邮箱</label>
        <AntTextarea id="default-emails" v-model:value="recipients" :rows="3" :disabled="!selected.recipients || saving" placeholder="用逗号或换行分隔，留空仅在列表提醒" />
        <p v-if="!isDefault && selected.recipients && !recipients.trim()" class="warning">保存后将清空所选上游的提醒邮箱。</p>
      </section>
      <AntAlert v-if="error" type="error" :message="error" show-icon />
    </form>
    <template #footer>
      <AntButton :disabled="saving" @click="emit('close')">取消</AntButton>
      <AntButton form="upstream-balance-monitoring" html-type="submit" type="primary" :loading="saving" :disabled="!hasChanges">
        {{ isDefault ? '保存默认规则' : `应用到 ${scope.ids.length} 个上游` }}
      </AntButton>
    </template>
  </AccountDrawer>
</template>

<style scoped>
form { display: grid; gap: 14px; }
.scope, .field { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; min-height: 32px; }
.scope { padding-block-end: 12px; border-bottom: 1px solid var(--ikun-line); }
section { display: grid; gap: 10px; padding-block-start: 14px; border-top: 1px solid var(--ikun-line); }
.heading { font-size: 15px; }
.field :deep(.ant-input-number-group-wrapper), .field > .ant-input-number { width: 150px; }
.hint, .warning { color: var(--ikun-muted); font-size: var(--ikun-text-xs); margin: 0; }
.warning { color: var(--ikun-vendor-warning); }
</style>
