<script setup lang="ts">
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSwitch from 'ant-design-vue/es/switch'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getAllIncludingInactive } from '@/api/admin/groups'
import type { MonitorRule, NotificationPolicy, NotificationTarget, NotificationChannel } from '@/api/admin/opsMonitor'

const props = defineProps<{ show: boolean; value: NotificationPolicy | null; targets: NotificationTarget[]; channels: NotificationChannel[]; rules: MonitorRule[] }>()
const emit = defineEmits<{ close: []; save: [policy: NotificationPolicy] }>()
const { t } = useI18n()
const form = ref<NotificationPolicy | null>(null), models = shallowRef(''), accounts = shallowRef(''), error = shallowRef('')
const groups = ref<{ id: number; name: string }[]>([])
const platforms = ['anthropic', 'openai', 'gemini', 'antigravity', 'grok']
const destinations = computed(() => props.targets.map(target => ({ ...target, label: `${props.channels.find(c => c.id === target.channel_id)?.name || ''} · ${target.name}` })))
function toggle<T extends string | number>(list: T[], value: T, checked: boolean) { return checked ? [...new Set([...list, value])] : list.filter(item => item !== value) }
watch(() => props.show, show => {
  if (!show) return
  form.value = props.value ? JSON.parse(JSON.stringify(props.value)) : { id: crypto.randomUUID(), name: '', enabled: true, rules: [], platforms: [], group_ids: [], account_ids: [], models: [], severities: ['P0', 'P1'], kinds: ['firing', 'escalated', 'resolved'], target_ids: [], fallback_target_ids: [], repeat_minutes: 0, mention_all: false }
  if (!form.value) return
  for (const key of ['rules', 'platforms', 'group_ids', 'account_ids', 'models', 'severities', 'kinds', 'target_ids', 'fallback_target_ids'] as const) form.value[key] ??= []
  models.value = form.value.models.join(', '); accounts.value = form.value.account_ids.join(', '); error.value = ''
  void getAllIncludingInactive().then(data => { groups.value = data }).catch(() => undefined)
}, { immediate: true })
function save() {
  if (!form.value) return
  const ids = accounts.value.split(/[,，\s]+/).filter(Boolean).map(Number)
  if (ids.some(id => !Number.isSafeInteger(id) || id <= 0)) { error.value = t('admin.ops.enhanced.accountValidation'); return }
  form.value.models = models.value.split(/[,，\s]+/).filter(Boolean); form.value.account_ids = ids
  if (!form.value.name.trim() || !form.value.target_ids.length) { error.value = t('admin.ops.enhanced.policyValidation'); return }
  emit('save', form.value); emit('close')
}
</script>

<template>
  <BusinessDrawer class="ops-drawer" :open="show" :title="t('admin.ops.enhanced.policyConfig')" :width="720" @close="emit('close')">
    <div v-if="form" class="space-y-4">
      <p v-if="error" class="text-sm text-red-600" role="alert">{{ error }}</p>
      <div class="flex items-center gap-3"><AntInput v-model:value="form.name" class="flex-1" :placeholder="t('admin.ops.enhanced.ruleName')" :maxlength="100" /><AntSwitch v-model:checked="form.enabled" /></div>
      <div><label class="ops-input-label">{{ t('admin.ops.enhanced.severity') }}</label><div class="flex flex-wrap gap-4"><AntCheckbox v-for="value in ['P0', 'P1', 'P2', 'P3']" :key="value" :checked="form.severities.includes(value)" @change="form.severities = toggle(form.severities, value, !!$event.target.checked)">{{ value }}</AntCheckbox></div></div>
      <div><label class="ops-input-label">{{ t('admin.ops.enhanced.changes') }}</label><div class="flex flex-wrap gap-4"><AntCheckbox v-for="value in ['firing', 'escalated', 'resolved']" :key="value" :checked="form.kinds.includes(value)" @change="form.kinds = toggle(form.kinds, value, !!$event.target.checked)">{{ t(`admin.ops.enhanced.notificationKinds.${value}`) }}</AntCheckbox></div></div>
      <div><label class="ops-input-label">{{ t('admin.ops.enhanced.targets') }}</label><div class="grid gap-2 sm:grid-cols-2"><AntCheckbox v-for="target in destinations" :key="target.id" :checked="form.target_ids.includes(target.id)" @change="form.target_ids = toggle(form.target_ids, target.id, !!$event.target.checked)"><span class="truncate">{{ target.label }}</span><span v-if="!target.enabled" class="text-xs text-gray-400">{{ t('admin.ops.enhanced.disabled') }}</span></AntCheckbox></div><p v-if="!destinations.length" class="text-xs text-gray-400">{{ t('admin.ops.enhanced.createChannelFirst') }}</p></div>
      <details class="rounded-xl bg-gray-50 p-3 dark:bg-dark-800"><summary class="cursor-pointer text-sm">{{ t('admin.ops.enhanced.filters') }}</summary><div class="mt-3 space-y-4">
        <div><label class="ops-input-label">{{ t('admin.ops.enhanced.platformAll') }}</label><div class="flex flex-wrap gap-3"><AntCheckbox v-for="value in platforms" :key="value" :checked="form.platforms.includes(value)" @change="form.platforms = toggle(form.platforms, value, !!$event.target.checked)">{{ value === 'anthropic' ? 'Claude' : value }}</AntCheckbox></div></div>
        <div><label class="ops-input-label">{{ t('admin.ops.enhanced.groupAll') }}</label><div class="grid max-h-36 gap-2 overflow-y-auto sm:grid-cols-2"><AntCheckbox v-for="group in groups" :key="group.id" :checked="form.group_ids.includes(group.id)" @change="form.group_ids = toggle(form.group_ids, group.id, !!$event.target.checked)">{{ group.name }}</AntCheckbox></div></div>
        <div><label class="ops-input-label">{{ t('admin.ops.enhanced.rulesAll') }}</label><div class="grid max-h-44 gap-2 overflow-y-auto sm:grid-cols-2"><AntCheckbox v-for="rule in rules" :key="rule.id" :checked="form.rules.includes(rule.id)" @change="form.rules = toggle(form.rules, rule.id, !!$event.target.checked)"><span>{{ rule.id }} · {{ t(`admin.ops.enhanced.rules.${rule.id}`) }}</span></AntCheckbox></div></div>
        <div class="grid gap-3 sm:grid-cols-2"><div><label class="ops-input-label">{{ t('admin.ops.enhanced.modelOptional') }}</label><AntInput v-model:value="models" /></div><div><label class="ops-input-label">{{ t('admin.ops.enhanced.accountOptional') }}</label><AntInput v-model:value="accounts" inputmode="numeric" /></div></div>
      </div></details>
      <div><label class="ops-input-label">{{ t('admin.ops.enhanced.fallback') }}</label><div class="flex flex-wrap gap-3"><AntCheckbox v-for="target in destinations.filter(item => !form?.target_ids.includes(item.id))" :key="target.id" :checked="form.fallback_target_ids.includes(target.id)" @change="form.fallback_target_ids = toggle(form.fallback_target_ids, target.id, !!$event.target.checked)">{{ target.label }}</AntCheckbox></div></div>
      <div class="grid gap-3 sm:grid-cols-2"><div><label class="ops-input-label">{{ t('admin.ops.enhanced.repeat') }}</label><AntInputNumber v-model:value="form.repeat_minutes" :min="0" :max="1440" /></div><label class="flex items-center justify-between gap-3 text-sm">{{ t('admin.ops.enhanced.mentionAll') }}<AntSwitch v-model:checked="form.mention_all" /></label></div>
    </div>
    <template #footer><AntButton @click="emit('close')">{{ t('common.cancel') }}</AntButton><AntButton type="primary" @click="save">{{ t('common.confirm') }}</AntButton></template>
  </BusinessDrawer>
</template>
