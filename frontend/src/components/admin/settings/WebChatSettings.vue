<template>
  <section class="card" data-testid="web-chat-settings" aria-labelledby="web-chat-title">
    <div class="flex items-center justify-between gap-4 px-6 py-4">
      <div class="min-w-0">
        <h2 id="web-chat-title" class="text-lg font-semibold text-gray-900 dark:text-white">{{ t(label + 'title') }}</h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t(label + (restriction === 'simple' ? 'simple' : 'hint')) }}</p>
      </div>
      <Toggle :model-value="modelValue.enabled" aria-labelledby="web-chat-title" :disabled="restriction === 'simple'"
        @update:model-value="update({ enabled: $event })" />
    </div>
    <div v-if="modelValue.enabled" class="space-y-3 border-t border-gray-100 px-6 py-4 dark:border-dark-700">
      <div class="flex flex-wrap items-center gap-x-5 gap-y-2">
        <span id="web-chat-scope" class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t(label + 'scope') }}</span>
        <RadioGroup :value="modelValue.all_groups" aria-labelledby="web-chat-scope" name="web-chat-scope"
          @update:value="update({ all_groups: $event })">
          <Radio :value="true">{{ t(label + 'all') }}</Radio>
          <Radio :value="false">{{ t(label + 'selected') }}</Radio>
        </RadioGroup>
      </div>
      <p v-if="modelValue.all_groups" class="text-xs text-gray-500 dark:text-gray-400">{{ t(label + 'allHint') }}</p>
      <div v-else class="max-w-2xl space-y-1">
        <AntSelect id="web-chat-groups" class="w-full" mode="multiple" show-search allow-clear option-filter-prop="label"
          :aria-label="t(label + 'selected')" :placeholder="t(label + 'placeholder')" :not-found-content="t(label + 'empty')"
          :value="modelValue.group_ids" :options="options" :max-tag-count="6" :loading="loading" :disabled="failed || loading"
          @update:value="selectGroups" />
        <button v-if="failed" type="button" class="text-sm text-primary-600 dark:text-primary-400" @click="emit('reload')">
          {{ t(label + 'retry') }}
        </button>
        <p v-else-if="!loading && !groups.length" class="text-sm text-gray-500 dark:text-gray-400">{{ t(label + 'empty') }}</p>
      </div>
      <p v-if="restriction === 'subscription_only'" class="text-sm text-amber-700 dark:text-amber-400">{{ t(label + 'noBalance') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Radio, { RadioGroup } from 'ant-design-vue/es/radio'
import AntSelect from 'ant-design-vue/es/select'
import Toggle from '@/components/common/Toggle.vue'
import type { WebChatSettings, SystemSettings } from '@/api/admin/settings'
import type { AdminGroup } from '@/types'

const { t } = useI18n()
const label = 'admin.settings.features.webChat.'
const props = defineProps<{
  modelValue: WebChatSettings
  restriction?: SystemSettings['web_chat_restriction']
  groups: AdminGroup[]
  loading: boolean
  failed: boolean
}>()
const emit = defineEmits<{
  'update:modelValue': [value: WebChatSettings]
  reload: []
}>()
function update(patch: Partial<WebChatSettings>) {
  emit('update:modelValue', { ...props.modelValue, ...patch })
}
function selectGroups(value: unknown) {
  if (Array.isArray(value) && value.every(id => Number.isSafeInteger(id) && id > 0)) {
    update({ group_ids: value })
  }
}
const options = computed(() => {
  const groups = props.groups.map(group => ({ value: group.id, label: `${group.name} · #${group.id}` }))
  if (!props.loading && !props.failed) {
    const available = new Set(groups.map(option => option.value))
    for (const id of props.modelValue.group_ids) {
      if (!available.has(id)) groups.push({ value: id, label: `#${id} · ${t(label + 'unavailable')}` })
    }
  }
  return groups
})
</script>
