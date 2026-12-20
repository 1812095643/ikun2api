<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { accountsAPI } from '@/api/admin/accounts'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import { CloseOutlined } from '@ant-design/icons-vue'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ modelValue: number[] }>()
const emit = defineEmits<{ 'update:modelValue': [ids: number[]] }>()
const { t } = useI18n()
const loading = shallowRef(false)
const error = shallowRef('')
const items = shallowRef<Array<{ value: string; label: string }>>([])
const names = shallowRef<Record<number, string>>({})
let controller: AbortController | null = null
let revision = 0
let timer: ReturnType<typeof setTimeout> | undefined

const options = computed(() => items.value.filter(item => !props.modelValue.includes(Number(item.value))))
const selected = computed(() => props.modelValue.map(id => ({ id, label: names.value[id] || `#${id}` })))

async function search(query = '') {
  controller?.abort()
  const requestController = new AbortController()
  controller = requestController
  const current = ++revision
  loading.value = true
  error.value = ''
  try {
    const result = await accountsAPI.list(1, 30, { search: query, lite: 'true' }, { signal: requestController.signal })
    if (current !== revision) return
    const labels = { ...names.value }
    items.value = result.items.map(account => {
      const label = `${account.name} · ${account.platform} · #${account.id}`
      labels[account.id] = label
      return { value: String(account.id), label }
    })
    names.value = labels
  } catch (err) {
    if (current === revision && !requestController.signal.aborted) {
      error.value = extractApiErrorMessage(err, t('admin.riskControl.accountAllowlistLoadError'))
    }
  } finally {
    if (current === revision) loading.value = false
  }
}

function add(value: unknown) {
  const id = Number(value)
  if (Number.isSafeInteger(id) && id > 0 && !props.modelValue.includes(id)) {
    emit('update:modelValue', [...props.modelValue, id])
  }
}

watch(() => props.modelValue, async (ids, _previous, onCleanup) => {
  let active = true
  onCleanup(() => { active = false })
  const missing = ids.filter(id => !names.value[id])
  if (!missing.length) return
  // 名称回填限制为四个并发，不保存账号详情与凭据。
  for (let offset = 0; offset < missing.length && active; offset += 4) {
    const batch = missing.slice(offset, offset + 4)
    const results = await Promise.allSettled(batch.map(id => accountsAPI.getById(id)))
    if (!active) return
    const labels = { ...names.value }
    results.forEach((result, index) => {
      const id = batch[index]
      labels[id] = `#${id}`
      if (result.status !== 'fulfilled' || result.value.id !== id) return
      const account = result.value
      labels[id] = `${account.name} · ${account.platform} · #${account.id}`
    })
    names.value = labels
  }
}, { immediate: true })

function scheduleSearch(value: string) {
  clearTimeout(timer)
  revision++
  controller?.abort()
  loading.value = true
  timer = setTimeout(() => void search(value), 220)
}

onBeforeUnmount(() => { clearTimeout(timer); revision++; controller?.abort() })
onMounted(() => { void search() })
</script>

<template>
  <section class="audit-section" data-test="account-audit-allowlist">
    <div class="audit-actions justify-between">
      <h3>{{ t('admin.riskControl.accountAllowlist') }}</h3>
      <AntTag>{{ modelValue.length }}</AntTag>
    </div>
    <AntSelect class="w-full" :options="options" :placeholder="t('admin.riskControl.accountAllowlistSearch')"
      :aria-label="t('admin.riskControl.accountAllowlist')" :loading="loading" show-search :filter-option="false"
      :not-found-content="loading ? t('common.loading') : undefined" @search="scheduleSearch" @select="add" />
    <AntAlert v-if="error" type="warning" show-icon :message="error">
      <template #action><AntButton type="link" size="small" @click="search()">{{ t('common.refresh') }}</AntButton></template>
    </AntAlert>
    <div v-if="selected.length" class="audit-actions">
      <AntTag v-for="account in selected" :key="account.id" class="audit-account-chip">
        <span>{{ account.label }}</span>
        <AntButton type="text" size="small" :data-test="'remove-exempt-' + account.id" :aria-label="t('admin.riskControl.removeExemptAccount', { name: account.label })"
          @click="emit('update:modelValue', modelValue.filter(id => id !== account.id))">
          <template #icon><CloseOutlined aria-hidden="true" /></template>
        </AntButton>
      </AntTag>
    </div>
  </section>
</template>
