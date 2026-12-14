<template>
  <div class="proxy-picker">
    <AntSelect :value="modelValue ?? 0" :disabled="disabled" :options="options" show-search :filter-option="filterProxy"
      :virtual="false" :not-found-content="t('common.noOptionsFound')" :aria-label="t('admin.accounts.proxy')"
      @update:value="emit('update:modelValue', Number($event) || null)">
      <template #option="{ proxy, label }">
        <div v-if="proxy" class="proxy-row">
          <span class="proxy-label" :title="label">{{ label }}</span>
          <span v-if="proxy.account_count !== undefined" data-test="proxy-account-count" :title="t('admin.proxies.selectorAccountCountTitle')">
            {{ t('admin.proxies.selectorAccountCount', proxy.account_count) }}
          </span>
          <AntTag v-if="testResults[proxy.id]" :color="testResults[proxy.id].success ? 'success' : 'error'"
            :title="testResults[proxy.id].message">
            {{ testResults[proxy.id].success ? [testResults[proxy.id].country, testResults[proxy.id].city, testResults[proxy.id].latency_ms != null ? `${testResults[proxy.id].latency_ms}ms` : ''].filter(Boolean).join(' ') || t('common.success') : t('admin.proxies.testFailed') }}
          </AntTag>
          <AntButton class="test-btn" size="small" type="text" :loading="testingProxyIds.has(proxy.id)" :disabled="disabled || testingProxyIds.has(proxy.id)"
            :aria-label="t('admin.proxies.testConnection')" :title="t('admin.proxies.testConnection')" @mousedown.prevent.stop @click.stop="handleTestProxy(proxy)">
            <template #icon><PlayCircleOutlined /></template>
          </AntButton>
        </div>
        <span v-else>{{ label }}</span>
      </template>
      <template v-if="proxies.length" #dropdownRender="{ menuNode }">
        <component :is="menuNode" />
        <AntButton class="batch-test-btn" type="link" size="small" block :loading="batchTesting" :disabled="batchTesting || disabled" @mousedown.prevent @click.stop="handleBatchTest">
          {{ t('admin.proxies.batchTest') }}
        </AntButton>
      </template>
    </AntSelect>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed } from 'vue'
import AntSelect from 'ant-design-vue/es/select'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import { PlayCircleOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { Proxy } from '@/types'

const { t } = useI18n()

interface ProxyTestResult {
  success: boolean
  message: string
  latency_ms?: number
  ip_address?: string
  city?: string
  region?: string
  country?: string
}

interface Props {
  modelValue: number | null
  proxies: Proxy[]
  disabled?: boolean
  defaultProxyId?: number | null
}

const props = withDefaults(defineProps<Props>(), {
  disabled: false,
  defaultProxyId: null
})

const emit = defineEmits<{
  'update:modelValue': [value: number | null]
}>()

const testResults = reactive<Record<number, ProxyTestResult>>({})
const testingProxyIds = reactive(new Set<number>())
const batchTesting = ref(false)

const defaultProxy = computed(() => props.proxies.find((proxy) => proxy.id === props.defaultProxyId))
const filterProxy = (input: string, option?: { value?: unknown; label?: unknown }) =>
  option?.value === 0 || String(option?.label || '').toLowerCase().includes(input.trim().toLowerCase())

const options = computed(() => [
  { value: 0, label: defaultProxy.value?.name || t('admin.accounts.noProxy') },
  ...props.proxies.filter(proxy => proxy.id !== props.defaultProxyId).map(proxy => ({
    value: proxy.id, label: `${proxy.name} (${proxy.protocol}://${proxy.host}:${proxy.port})`, proxy
  }))
])

const handleTestProxy = async (proxy: Proxy) => {
  if (testingProxyIds.has(proxy.id)) return

  testingProxyIds.add(proxy.id)
  try {
    const result = await adminAPI.proxies.testProxy(proxy.id)
    testResults[proxy.id] = result
  } catch (error: any) {
    testResults[proxy.id] = {
      success: false,
      message: error.response?.data?.detail || 'Test failed'
    }
  } finally {
    testingProxyIds.delete(proxy.id)
  }
}

const handleBatchTest = async () => {
  if (batchTesting.value || props.proxies.length === 0) return

  batchTesting.value = true

  // Test all proxies in parallel
  const testPromises = props.proxies.map(handleTestProxy)

  await Promise.all(testPromises)
  batchTesting.value = false
}

</script>

<style scoped>
.proxy-picker .ant-select { width: 100%; }
.proxy-row { display: flex; align-items: center; gap: 8px; min-width: 0; }
.proxy-row > span:not(.proxy-label) { font-size: 12px; }
.proxy-label { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
