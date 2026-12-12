import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import AntSelect from 'ant-design-vue/es/select'

import UsageFilters from '../UsageFilters.vue'
import UsageSelect from '@/components/usage/UsageSelect.vue'
import type { AdminUsageQueryParams } from '@/api/admin/usage'

// --- i18n messages (only what UsageFilters needs) ---
const messages: Record<string, string> = {
  'admin.usage.userDeletedBadge': 'deleted',
  'admin.usage.userFilter': 'User',
  'admin.usage.searchUserPlaceholder': 'Search user...',
  'usage.apiKeyFilter': 'API Key',
  'admin.usage.searchApiKeyPlaceholder': 'Search API key...',
  'usage.model': 'Model',
  'admin.usage.allModels': 'All Models',
  'admin.usage.account': 'Account',
  'admin.usage.searchAccountPlaceholder': 'Search account...',
  'usage.type': 'Type',
  'admin.usage.allTypes': 'All Types',
  'usage.ws': 'WS',
  'usage.stream': 'Stream',
  'usage.sync': 'Sync',
  'usage.compactionFilter': 'Request Kind',
  'usage.allCompactionTypes': 'All Requests',
  'usage.compactionOnly': 'Compaction Only',
  'admin.usage.billingType': 'Billing Type',
  'admin.usage.allBillingTypes': 'All Billing Types',
  'admin.usage.billingTypeBalance': 'Balance',
  'admin.usage.billingTypeSubscription': 'Subscription',
  'admin.usage.billingMode': 'Billing Mode',
  'admin.usage.allBillingModes': 'All Billing Modes',
  'admin.usage.billingModeToken': 'Token',
  'admin.usage.billingModePerRequest': 'Per Request',
  'admin.usage.billingModeImage': 'Image',
	'admin.usage.upstreamModelAudit': 'Upstream model audit',
	'admin.usage.allUpstreamModelAudit': 'All response model states',
	'admin.usage.upstreamModelMismatchOnly': 'Mismatched only',
	'admin.usage.upstreamModelMatchedOnly': 'Matched only',
  'admin.usage.group': 'Group',
  'admin.usage.allGroups': 'All Groups',
  'common.refresh': 'Refresh',
  'common.reset': 'Reset',
  'admin.usage.cleanup.button': 'Cleanup',
  'usage.exportExcel': 'Export',
}

// Mock vue-i18n
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => messages[key] ?? key,
    }),
  }
})

// Mock the admin API module — we control searchUsers return value per test
const mockSearchUsers = vi.fn()
const mockSearchApiKeys = vi.fn().mockResolvedValue([])
const mockGroupsList = vi.fn().mockResolvedValue({ items: [] })
const mockGetModelStats = vi.fn().mockResolvedValue({ models: [] })
const mockAccountsList = vi.fn().mockResolvedValue({ items: [] })

vi.mock('@/api/admin', () => ({
  adminAPI: {
    usage: {
      searchUsers: (...args: any[]) => mockSearchUsers(...args),
      searchApiKeys: (...args: any[]) => mockSearchApiKeys(...args),
    },
    groups: { list: (...args: any[]) => mockGroupsList(...args) },
    dashboard: { getModelStats: (...args: any[]) => mockGetModelStats(...args) },
    accounts: { list: (...args: any[]) => mockAccountsList(...args) },
  },
}))


const defaultFilters = () => ({ native_compaction_v2: null, billing_type: null })

function mountFilters(filters = defaultFilters() as AdminUsageQueryParams, modelOptions: string[] = []) {
  return mount(UsageFilters, {
    props: { modelValue: filters, modelOptions },
    global: { stubs: { UsageSelect: true, Teleport: true } },
  })
}

function field(wrapper: ReturnType<typeof mountFilters>, key: string) {
  return wrapper.get(`[data-testid="usage-filter-field-${key}"]`)
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(done => { resolve = done })
  return { promise, resolve }
}

async function searchUser(wrapper: ReturnType<typeof mountFilters>, query: string) {
  userSelect(wrapper).vm.$emit('search', query)
  vi.advanceTimersByTime(300)
  await flushPromises()
}

function userSelect(wrapper: ReturnType<typeof mountFilters>) {
  return field(wrapper, 'user_id').getComponent(AntSelect)
}

describe('UsageFilters 用户搜索', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    mockSearchUsers.mockReset()
    mockSearchApiKeys.mockResolvedValue([])
  })
  afterEach(() => { vi.useRealTimers() })

  it('先列正常用户，再标记已删除用户，选择后清除旧密钥筛选', async () => {
    mockSearchUsers.mockResolvedValue([
      { id: 2, email: 'gone@test.com', deleted: true },
      { id: 1, email: 'active@test.com', deleted: false },
    ])
    const wrapper = mountFilters({ api_key_id: 4 })
    await searchUser(wrapper, 'test')
    const select = userSelect(wrapper)
    const options = select.props('options') ?? []
    expect(options.map(item => item.label)).toEqual(['active@test.com · #1', 'gone@test.com (deleted) · #2'])
    select.vm.$emit('change', options[0].value, options[0])
    await flushPromises()

    expect(wrapper.emitted('update:modelValue')).toEqual([[expect.objectContaining({ user_id: 1, api_key_id: undefined })]])
    expect(wrapper.emitted('change')).toHaveLength(1)
    wrapper.unmount()
  })

  it('较早的返回不能覆盖最新的搜索结果', async () => {
    type User = { id: number; email: string; deleted: boolean }
    const first = deferred<User[]>()
    const second = deferred<User[]>()
    mockSearchUsers.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)

    const wrapper = mountFilters()
    await searchUser(wrapper, 'a')
    await searchUser(wrapper, 'ab')
    second.resolve([{ id: 2, email: 'ab@test.com', deleted: false }])
    await flushPromises()
    expect(userSelect(wrapper).props('options')?.map(item => item.value)).toEqual([2])
    first.resolve([{ id: 1, email: 'a@test.com', deleted: false }])
    await flushPromises()
    expect(userSelect(wrapper).props('options')?.map(item => item.value)).toEqual([2])
    wrapper.unmount()
  })

  it('清除搜索后不再展示旧请求的候选', async () => {
    const pending = deferred<Array<{ id: number; email: string; deleted: boolean }>>()
    mockSearchUsers.mockReturnValueOnce(pending.promise)
    const wrapper = mountFilters()
    await searchUser(wrapper, 'stale')
    await searchUser(wrapper, '')
    pending.resolve([{ id: 3, email: 'stale@test.com', deleted: false }])
    await flushPromises()
    expect(userSelect(wrapper).props('options')).toEqual([])
    wrapper.unmount()
  })
})

describe('UsageFilters 筛选选项', () => {
  it('直接使用页面提供的模型选项，不重复读取图表接口', async () => {
    mockGetModelStats.mockClear()
    const wrapper = mountFilters(defaultFilters(), ['claude-3', 'gpt-4o'])
    await flushPromises()
    expect(mockGetModelStats).not.toHaveBeenCalled()
    const select = field(wrapper, 'model').getComponent(UsageSelect)
    expect(select.props('options').map(option => option.value)).toEqual([null, 'claude-3', 'gpt-4o'])
    wrapper.unmount()
  })

  it('原生压缩筛选有全部和仅压缩两项，提交值为布尔类型', async () => {
    const wrapper = mountFilters()
    const select = field(wrapper, 'native_compaction_v2').getComponent(UsageSelect)
    expect(select.props('options')).toEqual([
      { value: null, label: 'All Requests' },
      { value: true, label: 'Compaction Only' },
    ])
    select.vm.$emit('update:modelValue', true)
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('update:modelValue')).toEqual([[expect.objectContaining({ native_compaction_v2: true })]])
    expect(wrapper.emitted('change')).toHaveLength(1)
    wrapper.unmount()
  })
})

describe('UsageFilters 显示偏好', () => {
  beforeEach(() => { vi.stubGlobal('localStorage', { getItem: () => null, setItem: vi.fn() }) })
  afterEach(() => { vi.unstubAllGlobals() })

  it('隐藏字段时清理已生效的条件，恢复时再次显示字段', async () => {
    const wrapper = mountFilters({ user_id: 42, api_key_id: 12 })
    await flushPromises()
    const filters = wrapper.vm as unknown as {
      toggleFilter: (key: string) => void
      resetFilterVisibility: () => void
    }
    filters.toggleFilter('user_id')
    const next = wrapper.emitted<[AdminUsageQueryParams]>('update:modelValue')?.[0][0]
    expect(next).toMatchObject({ user_id: undefined, api_key_id: undefined })
    await wrapper.setProps({ modelValue: next })
    expect(wrapper.find('[data-testid="usage-filter-field-user_id"]').exists()).toBe(false)
    expect(field(wrapper, 'model').exists()).toBe(true)
    filters.resetFilterVisibility()
    await wrapper.vm.$nextTick()
    expect(field(wrapper, 'user_id').exists()).toBe(true)
    wrapper.unmount()
  })

  it('深链接带有用户条件时展示对应的筛选框', async () => {
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => key.includes('usage-filter-visibility') ? '["user_id"]' : null,
      setItem: vi.fn(),
    })
    const wrapper = mountFilters({ user_id: 42 })
    await flushPromises()
    expect(field(wrapper, 'user_id').text()).toContain('#42')
    wrapper.unmount()
  })
})
