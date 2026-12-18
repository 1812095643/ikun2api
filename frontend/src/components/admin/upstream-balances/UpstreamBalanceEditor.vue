<script setup lang="ts">
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntCollapse, { CollapsePanel } from 'ant-design-vue/es/collapse'
import AntInput, { InputPassword } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import BalanceMonitorFields from './BalanceMonitorFields.vue'
import { monitoringError, parseRecipients } from './monitoring'
import type { UpstreamBalance, UpstreamBalanceDraft } from '@/api/upstreamBalances'

const props = defineProps<{ item: UpstreamBalance | null; saving: boolean }>()
const emit = defineEmits<{ close: []; save: [id: string, draft: UpstreamBalanceDraft, query: boolean] }>()
const form = reactive<UpstreamBalanceDraft>({ name: '', config: {
  kind: 'auto', auth_mode: 'auto', new_api_user_id: 0, preferred_account_id: 0,
  monitor_enabled: false, interval_minutes: 30, threshold: 10, recipients: [],
} })
const token = shallowRef('')
const recipients = shallowRef('')
const wallet = shallowRef<string[]>([])
const validation = shallowRef('')
const unknownWallets = computed(() => props.item?.snapshot.readings.filter(r => r.scope === 'wallet' && !r.wallet_user_id && !r.error) || [])
const labels = ref<Record<number, string>>({})
const effectiveThreshold = computed({
  get: () => form.config.thresholds?.[props.item?.snapshot.unit || ''] ?? form.config.threshold,
  set: (value: number) => {
    const unit = props.item?.snapshot.unit
    if (unit && form.config.thresholds?.[unit] != null) form.config.thresholds[unit] = value
    else form.config.threshold = value
  },
})
const keyOptions = computed(() => [
  { value: 0, label: '自动（取同口径最低余额）' },
  ...(props.item?.accounts.map(a => ({ value: a.id, label: `#${a.id} ${a.name}` })) || []),
])
const kinds = [{ value: 'auto', label: '自动识别' }, { value: 'sub2api', label: 'Sub2API' }, { value: 'newapi', label: 'New API' }]
const modes = [{ value: 'auto', label: '自动兼容' }, { value: 'modern', label: '新版（Bearer）' }, { value: 'legacy', label: '旧版（原始令牌）' }]
watch(() => props.item, item => {
  token.value = ''; validation.value = ''
  if (!item) return
  form.name = item.name
  form.config = { ...item.config, recipients: [...item.config.recipients] }
  if (item.config.thresholds) form.config.thresholds = { ...item.config.thresholds }
  labels.value = { ...item.config.wallet_labels }
  form.clear_wallet_token = false
  recipients.value = item.config.recipients.join('\n')
  wallet.value = item.token_configured ? ['wallet'] : []
}, { immediate: true })
function submit(query = false) {
  if (!props.item || props.saving) return
  if (!form.name.trim()) { validation.value = '请填写供应商名称。'; return }
  const config = { ...form.config }
  if (unknownWallets.value.length) {
    const names = { ...config.wallet_labels }
    for (const reading of unknownWallets.value) {
      const name = labels.value[reading.account_ids[0]]?.trim()
      for (const id of reading.account_ids) {
        if (name) names[id] = name
        else delete names[id]
      }
    }
    if (Object.keys(names).length) config.wallet_labels = names
    else delete config.wallet_labels
  }
  if (!Number.isFinite(effectiveThreshold.value)) { validation.value = '请填写有效的余额阈值。'; return }
  const isWallet = config.kind !== 'sub2api'
  if (!isWallet) {
    config.auth_mode = props.item.config.auth_mode
    config.new_api_user_id = props.item.config.new_api_user_id
  }
  config.new_api_user_id ||= 0
  if (config.auth_mode === 'legacy' && !config.new_api_user_id) {
    wallet.value = ['wallet']; validation.value = '旧版 New API 需要填写用户 ID。'; return
  }
  const list = parseRecipients(recipients.value)
  validation.value = list ? monitoringError(config) : '请填写有效的提醒邮箱，最多 10 个。'
  if (!list || validation.value) return
  const draft: UpstreamBalanceDraft = {
    name: form.name.trim(), config: { ...config, recipients: list }, clear_wallet_token: isWallet && form.clear_wallet_token,
  }
  if (isWallet && !form.clear_wallet_token && token.value.trim()) draft.wallet_token = token.value.trim()
  emit('save', props.item.id, draft, query)
}
</script>

<template>
  <AccountDrawer :show="!!item" title="上游设置" :busy="saving" @close="emit('close')">
    <form v-if="item" id="upstream-balance-form" @submit.prevent="submit()">
      <div>
        <label for="balance-provider-name">供应商名称</label>
        <AntInput id="balance-provider-name" v-model:value="form.name" :maxlength="100" :disabled="saving" />
        <p>{{ item.url }}</p>
      </div>
      <div class="fields">
        <div><label for="balance-provider-kind">站点类型</label>
          <AntSelect id="balance-provider-kind" v-model:value="form.config.kind" :options="kinds" :disabled="saving" />
        </div>
        <div><label for="balance-provider-source">监控 Key</label>
          <AntSelect id="balance-provider-source" v-model:value="form.config.preferred_account_id" show-search option-filter-prop="label"
            :options="keyOptions" :disabled="saving" />
        </div>
      </div>
      <AntCollapse v-if="form.config.kind !== 'sub2api'" v-model:active-key="wallet" expand-icon-position="end" size="small">
        <CollapsePanel key="wallet" :header="`New API 钱包凭据 · ${item.token_configured ? '已配置' : '选填'}`">
          <div class="wallet-fields">
            <div><label for="balance-wallet-token">钱包访问令牌</label>
              <InputPassword id="balance-wallet-token" v-model:value="token" :disabled="saving || form.clear_wallet_token" autocomplete="new-password"
                :placeholder="item.token_configured ? '留空保留现有令牌' : '账号 Key 无法查询钱包时填写'" :maxlength="8192" />
              <AntCheckbox v-if="item.token_configured" v-model:checked="form.clear_wallet_token" :disabled="saving">清除已保存的钱包令牌</AntCheckbox>
            </div>
            <div class="fields">
              <div><label for="balance-wallet-auth">鉴权方式</label><AntSelect id="balance-wallet-auth" v-model:value="form.config.auth_mode" :options="modes" :disabled="saving" /></div>
              <div><label for="balance-wallet-user">上游用户 ID</label><AntInputNumber id="balance-wallet-user" v-model:value="form.config.new_api_user_id" :min="0" :precision="0" :disabled="saving" /></div>
            </div>
          </div>
        </CollapsePanel>
      </AntCollapse>
      <AntCollapse v-if="unknownWallets.length && item.key_count > 1" expand-icon-position="end">
        <CollapsePanel key="owners" header="钱包归属">
          <p>同一钱包填相同名称，留空则分别显示。已确认的钱包按上游用户 ID 归并。</p>
          <div v-for="reading in unknownWallets" :key="reading.account_ids[0]" class="owner-row">
            <label :for="`wallet-label-${reading.account_ids[0]}`">{{ reading.account_names.join('、') }}</label>
            <AntInput :id="`wallet-label-${reading.account_ids[0]}`" v-model:value="labels[reading.account_ids[0]]" :maxlength="40" :disabled="saving" placeholder="钱包名称" allow-clear />
          </div>
        </CollapsePanel>
      </AntCollapse>
      <BalanceMonitorFields v-model:enabled="form.config.monitor_enabled" v-model:interval="form.config.interval_minutes"
        v-model:threshold="effectiveThreshold" v-model:recipients="recipients" :unit="item.snapshot.unit" :disabled="saving" />
      <AntAlert v-if="validation" type="error" :message="validation" show-icon />
    </form>
    <template #footer>
      <AntButton :disabled="saving" @click="emit('close')">取消</AntButton>
      <AntButton html-type="submit" form="upstream-balance-form" :disabled="saving">保存</AntButton>
      <AntButton type="primary" :loading="saving" @click="submit(true)">保存并查询</AntButton>
    </template>
  </AccountDrawer>
</template>

<style scoped>
.owner-row { display: grid; grid-template-columns: 1fr 1fr; align-items: center; gap: 8px; margin-top: 10px; }
form, .wallet-fields { display: grid; gap: 16px; }
.fields { display: grid; grid-template-columns: 2fr 3fr; gap: 12px; }
.fields > div, form > * { min-width: 0; }
label[for] { display: block; margin-block-end: 6px; }
.ant-select, .ant-input-number { width: 100%; }
p { color: var(--ikun-muted); font-size: var(--ikun-text-xs); margin: 5px 0 0; }
.ant-checkbox-wrapper { margin-top: 8px; }
.monitor-fields { padding-top: 16px; border-top: 1px solid var(--ikun-line); }
@media (max-width: 490px) { .fields { grid-template-columns: minmax(0, 1fr); } }
</style>
