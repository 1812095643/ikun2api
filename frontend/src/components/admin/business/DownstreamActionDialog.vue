<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntSelect from 'ant-design-vue/es/select'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import { SearchOutlined } from '@ant-design/icons-vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import BusinessDrawer from './BusinessDrawer.vue'
import BusinessError from './BusinessError.vue'
import DownstreamDiscountTools from './DownstreamDiscountTools.vue'
import { adminAPI } from '@/api/admin'
import { businessAPI, type DownstreamApply, type DownstreamUser } from '@/api/admin/business'
import { positiveDecimal, newBusinessOperationKey } from '@/utils/business'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { AdminGroup } from '@/types'

export type DownstreamAction = 'price' | 'purchase'
interface RateRow {
  group: AdminGroup
  inherited: number | null
  original: string | null
  value: string | null
}
const props = defineProps<{
  mode: DownstreamAction | null
  userIds: number[]
  initialGroup?: number | null
  users?: DownstreamUser[]
  targetEmail?: string
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const app = useAppStore()
const rows = ref<RateRow[]>([])
const selected = ref<number[]>([])
const query = ref('')
const key = ref(newBusinessOperationKey())
const submitting = ref(false)
const rechargeOnly = ref<boolean | undefined>()
const error = ref('')
const loading = ref(false)
let sequence = 0
const targets = computed(() => props.users?.filter(user => props.userIds.includes(user.id)) ?? [])
const batchPolicy = computed(() => props.userIds.length > 1 || !targets.value.length)
const title = computed(() => {
  const action = props.mode === 'price' ? 'pricing' : 'purchasePolicy'
  const email = props.targetEmail || targets.value[0]?.email
  const who = props.userIds.length === 1 && email
    ? email : t('business.selected', { count: props.userIds.length })
  return `${t(`business.${action}`)} · ${who}`
})
const visible = computed(() => rows.value.filter(({ group }) => group.name.toLowerCase().includes(query.value.trim().toLowerCase())))
const selectedVisible = computed(() => visible.value.filter(({ group }) => selected.value.includes(group.id)).length)
const changed = computed(() => rows.value.filter(row => row.value !== row.original))
const invalid = (row: RateRow) => row.value !== row.original && !!row.value && (!positiveDecimal(row.value, 4) || Number(row.value) > 100000)
const valid = computed(() => props.userIds.length > 0 && props.userIds.length <= 200 && !submitting.value && (props.mode === 'purchase' ? rechargeOnly.value != null :
  (!loading.value && !error.value && changed.value.length > 0 && !changed.value.some(invalid))))

function toggleGroup(id: number, checked: boolean) {
  selected.value = checked ? [...selected.value, id] : selected.value.filter(item => item !== id)
}
function toggleVisible() {
  const next = new Set(selected.value)
  const all = selectedVisible.value === visible.value.length
  for (const { group } of visible.value) {
    if (all) next.delete(group.id)
    else next.add(group.id)
  }
  selected.value = [...next]
}
function applyDiscount(target: 'all' | 'selected', percent: number) {
  for (const row of rows.value) {
    if (target === 'selected' && !selected.value.includes(row.group.id)) continue
    row.value = String(Number((row.group.rate_multiplier * percent / 100).toFixed(4)))
  }
}
// 跨页调价仅按完整 ID 集合读取，不用模糊搜索结果补齐，也不把默认价写成专属价。
async function resolvePricingTargets(): Promise<DownstreamUser[]> {
  const ids = props.userIds
  if (targets.value.length === ids.length) return targets.value
  const result = await businessAPI.downstreams({ user_ids: ids.join(',') })
  const found = new Set(result.items.map(user => user.id))
  if (found.size !== ids.length || !ids.every(id => found.has(id))) throw new Error(t('business.selectionChanged'))
  return result.items
}
async function reloadGroups() {
  const current = ++sequence
  loading.value = true
  error.value = ''
  try {
    const [groups, pricingTargets] = await Promise.all([
      adminAPI.groups.getAllIncludingInactive(),
      resolvePricingTargets()
    ])
    if (current !== sequence) return
    const rates = pricingTargets.map(item => new Map(item.group_rates.map(rate => [rate.group_id, rate])))
    rows.value = groups.map(group => {
      const entries = rates.map(map => map.get(group.id))
      const defaults = entries.map(rate => rate?.inherited_rate ?? Number((((rate?.base_rate ?? group.rate_multiplier) * (rate?.discount_percent ?? 100)) / 100).toFixed(8)))
      const inherited = defaults.some(rate => rate !== defaults[0]) ? null : defaults[0] ?? group.rate_multiplier
      // 空串表示沿用默认，null 表示多人价格不同且未编辑。仅提交改动，避免把等级折扣写死为专属价。
      const overrides = entries.map(rate => rate?.manual_override === false ? '' : String(rate?.rate ?? ''))
      const original = overrides.some(value => value !== overrides[0]) ? null : overrides[0]
      return { group, inherited, original, value: original }
    })
    const index = rows.value.findIndex(row => row.group.id === props.initialGroup)
    if (index > 0) rows.value.unshift(...rows.value.splice(index, 1))
  } catch (e) {
    if (current === sequence) error.value = extractApiErrorMessage(e, t('business.loadingFailed'))
  } finally {
    if (current === sequence) loading.value = false
  }
}
watch(() => props.mode, (mode) => {
  sequence++
  if (!mode) return
  rows.value = []
  query.value = ''
  selected.value = props.initialGroup ? [props.initialGroup] : []
  rechargeOnly.value = batchPolicy.value ? undefined : !!targets.value[0]?.downstream_recharge_only
  key.value = newBusinessOperationKey()
  if (mode === 'price') void reloadGroups()
}, { immediate: true })
watch([rechargeOnly, () => JSON.stringify(changed.value.map(row => [row.group.id, row.value])), () => props.userIds.join(',')], () => { key.value = newBusinessOperationKey() })
onBeforeUnmount(() => { sequence++ })
async function submit() {
  if (!valid.value || !props.mode) return
  const request: DownstreamApply = { user_ids: [...props.userIds], operation_key: key.value }
  if (props.mode === 'price') request.group_rates = Object.fromEntries(changed.value.map(({ group, value }) => [group.id, value ? Number(value) : null]))
  if (props.mode === 'purchase') request.downstream_recharge_only = rechargeOnly.value
  submitting.value = true
  try {
    const result = await businessAPI.apply(request)
    app.showSuccess(t('business.applied', { count: result.affected }))
    emit('saved')
    emit('close')
  } catch (e) {
    app.showError(extractApiErrorMessage(e, t('common.error')))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BusinessDrawer :open="!!mode" :title="title" :busy="submitting" :width="mode === 'price' ? 860 : 460" @close="$emit('close')">
    <template v-if="mode === 'price'">
      <BusinessError v-if="error" :message="error" @retry="reloadGroups" />
      <div v-else-if="loading" class="py-10 text-center"><AntSpin /></div>
      <AntEmpty v-else-if="!rows.length" :description="t('business.noPricingGroups')" />
      <template v-else>
        <DownstreamDiscountTools input-id="downstream-quick-discount" :selected-count="selected.length" :disabled="submitting" @apply="applyDiscount" />
        <div class="rate-search">
          <span>{{ t('business.discountBasedOnGroupRate') }}</span>
          <AntInput v-if="rows.length > 6" v-model:value="query" allow-clear :placeholder="t('admin.groups.searchGroups')" :aria-label="t('admin.groups.searchGroups')">
            <template #prefix><SearchOutlined /></template>
          </AntInput>
        </div>
        <div class="rate-table">
          <div class="rate-grid headings">
            <AntCheckbox :checked="!!visible.length && selectedVisible === visible.length" :disabled="!visible.length || submitting"
              :indeterminate="selectedVisible > 0 && selectedVisible < visible.length" :aria-label="t('business.group')" @change="toggleVisible" />
            <span>{{ t('business.group') }}</span>
            <span>{{ t('business.publicRate') }}</span>
            <span>{{ t('business.downstreamDefault') }}</span>
            <span>{{ t('business.customRate') }}</span>
          </div>
          <div v-for="row in visible" :key="row.group.id" class="rate-grid rate-row" :class="{ selected: selected.includes(row.group.id) }">
            <AntCheckbox :checked="selected.includes(row.group.id)" @change="toggleGroup(row.group.id, $event.target.checked)" :aria-label="row.group.name" :disabled="submitting" />
            <div class="group-name">
              <PlatformBrandIcon :platform="row.group.platform" :size="20" /><span>{{ row.group.name }}</span>
            </div>
            <span class="rate-base"><small>{{ t('business.publicRate') }}</small>{{ row.group.rate_multiplier }}×</span>
            <span class="rate-base"><small>{{ t('business.downstreamDefault') }}</small>{{ row.inherited == null ? t('business.mixedRate') : `${row.inherited}×` }}</span>
            <div class="rate-editor">
              <AntInput :id="`downstream-rate-${row.group.id}`" :value="row.value ?? ''" inputmode="decimal" suffix="×"
                :status="invalid(row) ? 'error' : undefined" :disabled="submitting"
                :aria-label="`${row.group.name} ${t('business.customRate')}`" :placeholder="t(row.value == null ? 'business.mixedRate' : 'business.useDefault')"
                @update:value="row.value = $event.trim()" />
              <AntButton v-if="row.value !== ''" type="link" size="small" :disabled="submitting" :title="t('business.clearRate')" @click="row.value = ''">
                {{ t('business.useDefault') }}
              </AntButton>
            </div>
          </div>
          <AntEmpty v-if="!visible.length" class="py-6" />
        </div>
      </template>
    </template>
    <div v-else-if="mode === 'purchase'" class="purchase-policy">
      <span>{{ t(batchPolicy ? 'business.purchasePolicy' : 'business.downstream_recharge_only') }}</span>
      <AntSelect v-if="batchPolicy" :value="rechargeOnly === undefined ? undefined : Number(rechargeOnly)" :placeholder="t('business.choosePolicy')" :disabled="submitting"
        :options="[{ value: 1, label: t('business.enableRechargeOnly') }, { value: 0, label: t('business.allowOnAccount') }]" @change="value => rechargeOnly = value === 1" />
      <AntSwitch v-else v-model:checked="rechargeOnly" :disabled="submitting" :aria-label="t('business.downstream_recharge_only')" />
    </div>
    <template #footer>
      <span v-if="mode === 'price' && changed.some(invalid)" class="validation">{{ t('business.invalidRate') }}</span>
      <span v-else-if="mode === 'price' && changed.length" class="changes">{{ t('business.changedGroups', { count: changed.length }) }}</span>
      <AntButton :disabled="submitting" @click="$emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" :loading="submitting" :disabled="!valid" @click="submit">{{ t('common.confirm') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>

<style scoped>
.purchase-policy, .rate-search, .rate-editor, .group-name, .rate-base { display: flex; align-items: center; gap: 10px; min-width: 0; }
.purchase-policy, .rate-search { justify-content: space-between; }
.rate-search { flex-wrap: wrap; color: var(--ikun-muted); font-size: 13px; margin-bottom: 10px; }
.rate-search .ant-input-affix-wrapper { max-width: 250px; }
.rate-table { border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); overflow: hidden; }
.rate-grid { display: grid; grid-template-columns: 18px minmax(0, 1fr) 94px 116px 210px; align-items: center; gap: 12px; padding: 14px; }
.headings { padding-block: 10px; color: var(--ikun-muted); background: var(--ikun-nav-hover); }
.rate-row { border-top: 1px solid var(--ikun-line); font-variant-numeric: tabular-nums; }
.rate-row.selected { background: color-mix(in srgb, var(--ikun-accent) 6%, transparent); }
.rate-base small { display: none; }
.group-name, .rate-base { overflow-wrap: anywhere; }
.group-name > :first-child { flex: none; }
.rate-editor .ant-input-affix-wrapper { width: 124px; min-width: 0; }
.rate-editor .ant-btn { flex: none; padding-inline: 2px; }
.purchase-policy { flex-wrap: wrap; }
.purchase-policy .ant-select { min-width: min(240px, 100%); }
.changes { margin-inline-end: auto; color: var(--ikun-muted); }
.validation { margin-inline-end: auto; color: #e5484d; }
@media (max-width: 740px) {
  .headings > span:nth-child(n+3) { display: none; }
  .rate-grid { grid-template-columns: 18px 1fr 1fr; gap: 10px; padding: 12px; }
  .group-name, .rate-editor { grid-column: 2 / -1; }
  .rate-base:nth-child(3) { grid-column: 2; }
  .rate-base { display: grid; gap: 2px; }
  .rate-base small { display: block; color: var(--ikun-muted); font-size: 12px; }
}
</style>
