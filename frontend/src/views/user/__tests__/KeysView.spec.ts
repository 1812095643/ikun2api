import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'

import type { ApiKey } from '@/types'
import { keysAPI } from '@/api'
import KeysView from '../KeysView.vue'

const {
  listKeys,
  updateKey,
  getPublicSettings,
  getDashboardApiKeysUsage,
  getAvailableGroups,
  getUserGroupRates,
  showError,
  showSuccess,
  copyToClipboard,
  isCurrentStep,
  nextStep,
} = vi.hoisted(() => ({
  listKeys: vi.fn(),
  updateKey: vi.fn(),
  getPublicSettings: vi.fn(),
  getDashboardApiKeysUsage: vi.fn(),
  getAvailableGroups: vi.fn(),
  getUserGroupRates: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  copyToClipboard: vi.fn(),
  isCurrentStep: vi.fn(),
  nextStep: vi.fn(),
}))

const messages: Record<string, string> = {
  'common.actions': 'Actions',
  'common.name': 'Name',
  'common.refresh': 'Refresh',
  'common.status': 'Status',
  'keys.apiKey': 'API Key',
  'keys.allGroups': 'All Groups',
  'keys.allStatus': 'All Status',
  'keys.columnSettings': 'Column Settings',
  'keys.createKey': 'Create API Key',
  'keys.created': 'Created',
  'keys.expiresAt': 'Expires',
  'keys.group': 'Group',
  'keys.id': 'ID',
  'keys.currentConcurrency': 'Current Concurrency',
  'keys.lastUsedAt': 'Last Used',
  'keys.lastUsedIP': 'Last Used IP',
  'keys.rateLimitColumn': 'Rate Limit',
  'keys.searchPlaceholder': 'Search name or key...',
  'keys.status.active': 'Active',
  'keys.status.expired': 'Expired',
  'keys.status.inactive': 'Inactive',
  'keys.status.quota_exhausted': 'Quota exhausted',
  'keys.usage': 'Usage',
}

vi.mock('@/api', () => ({
  keysAPI: {
    list: listKeys,
    create: vi.fn(),
    update: updateKey,
    delete: vi.fn(),
    toggleStatus: vi.fn(),
  },
  authAPI: {
    getPublicSettings,
  },
  usageAPI: {
    getDashboardApiKeysUsage,
  },
  userGroupsAPI: {
    getAvailable: getAvailableGroups,
    getUserGroupRates,
  },
}))

vi.mock('@/api/groups', () => ({ getKeyRecommendations: async () => [] }))
vi.mock('@/api/modelPlaza', () => ({ getWorkspaceModels: async () => ({ groups: [] }) }))
vi.mock('@/api/ccswitch', () => ({ fetchCcSwitchModels: async () => ['gpt-5.4', 'gemini-3.1-pro'] }))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({
    isCurrentStep,
    nextStep,
    setKeyDrawerCloseCallback: vi.fn(),
  }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard,
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      locale: { value: 'zh' },
      t: (key: string) => messages[key] ?? key,
    }),
  }
})

const createApiKey = (): ApiKey => ({
  id: 1,
  user_id: 1,
  key: 'sk-test-key',
  name: 'test-key',
  group_id: null,
  status: 'active',
  ip_whitelist: [],
  ip_blacklist: [],
  last_used_at: null,
  last_used_ip: null,
  quota: 0,
  quota_used: 0,
  expires_at: null,
  created_at: '2026-06-27T00:00:00Z',
  updated_at: '2026-06-27T00:00:00Z',
  current_concurrency: 3,
  rate_limit_5h: 0,
  rate_limit_1d: 0,
  rate_limit_7d: 0,
  usage_5h: 0,
  usage_1d: 0,
  usage_7d: 0,
  window_5h_start: null,
  window_1d_start: null,
  window_7d_start: null,
  reset_5h_at: null,
  reset_1d_at: null,
  reset_7d_at: null,
})

const AppLayoutStub = {
  template: '<div><slot /></div>',
}

const TablePageLayoutStub = {
  template: `
    <div>
      <slot name="filters" />
      <slot name="actions" />
      <slot name="table" />
      <slot name="pagination" />
    </div>
  `,
}

const DataTableStub = {
  name: 'DataTable',
  props: { columns: Array, data: Array, selectedKeys: Array, selectable: Boolean, loading: Boolean },
  emits: ['sort', 'update:selectedKeys'],
  template: `
    <div>
      <div data-test="columns">{{ columns.map((col) => col.key).join(',') }}</div>
      <div data-test="columns-meta">{{ JSON.stringify(columns.map((col) => ({ key: col.key, sortable: !!col.sortable }))) }}</div>
      <button data-test="sort-current-concurrency" @click="$emit('sort', 'current_concurrency', 'asc')">
        Sort Current Concurrency
      </button>
      <div v-for="row in data" :key="row.id">
        <div
          v-if="columns.some((col) => col.key === 'id')"
          data-test="key-id"
        >
          <slot name="cell-id" :value="row.id" :row="row" />
        </div>
        <slot name="cell-name" :value="row.name" :row="row" />
        <slot name="cell-actions" :row="row" />
        <div data-test="current-concurrency">
          <slot name="cell-current_concurrency" :value="row.current_concurrency" :row="row" />
        </div>
        <div data-test="usage">
          <slot name="cell-usage" :row="row" />
        </div>
        <div
          v-if="columns.some((col) => col.key === 'last_used_ip')"
          data-test="last-used-ip"
        >
          <slot name="cell-last_used_ip" :value="row.last_used_ip" :row="row" />
        </div>
      </div>
      <slot name="empty" />
    </div>
  `,
}

const SelectStub = {
  name: 'ASelect',
  props: ['value', 'options'],
  emits: ['update:value'],
  template: '<select :value="value" @change="$emit(\'update:value\', options.find(o => String(o.value) === $event.target.value)?.value ?? $event.target.value)"><option v-for="o in options" :value="o.value">{{o.label}}</option></select>',
}

const SearchInputStub = {
  name: 'SearchInput',
  props: ['modelValue'],
  emits: ['update:modelValue', 'search'],
  template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
}

const PaginationStub = {
  name: 'APagination',
  props: ['current', 'total', 'pageSize'],
  emits: ['change'],
  template: `
    <div>
      <button data-test="page-size-50" @click="$emit('change', 1, 50)">50</button>
      <button data-test="page-2" @click="$emit('change', 2, pageSize)">Page 2</button>
    </div>
  `,
}

const IconStub = {
  props: ['name'],
  template: '<span data-test="icon">{{ name }}</span>',
}

const mountView = async (withImport = false) => {
  const wrapper = mount(KeysView, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub,
        RouterLink: true,
        TablePageLayout: TablePageLayoutStub,
        DataTable: DataTableStub,
        APagination: PaginationStub,
        ADrawer: {
          name: 'ADrawer', props: { open: Boolean, title: String }, emits: ['close'],
          template: '<div v-if="open" role="dialog"><button data-test="close-dialog" @click="$emit(\'close\')">Close</button><slot /><slot name="footer" /></div>',
        },
        AModal: { name: 'AModal', props: ['open', 'title'], emits: ['ok', 'cancel'], template: '<div v-if="open"><slot /></div>' },
        APopover: { template: '<div><slot /><slot name="content" /></div>' },
        ACheckbox: { props: ['checked'], emits: ['update:checked'], template: '<button role="checkbox" @click="$emit(\'update:checked\', !checked)"><slot /></button>' },
        BaseDialog: {
          props: ['show', 'title'],
          emits: ['close'],
          template: '<div v-if="show" role="dialog"><button data-test="close-dialog" @click="$emit(\'close\')">Close</button><slot /><slot name="footer" /></div>',
        },
        ConfirmDialog: true,
        EmptyState: true,
        ASelect: SelectStub,
        AAutoComplete: { ...SelectStub, name: 'AAutoComplete' },
        SearchInput: SearchInputStub,
        Icon: IconStub,
        UseKeyModal: true,
        KeyAgentGuide: true,
        CcSwitchImportDialog: !withImport,
        MagpieImportDialog: true,
        BulkEditKeysModal: true,
        EndpointPopover: true,
        GroupBadge: true,
        GroupOptionItem: true,
        Teleport: true,
      },
    },
  })
  await flushPromises()
  await nextTick()
  return wrapper
}

const visibleColumnKeys = (wrapper: VueWrapper) =>
  wrapper.get('[data-test="columns"]').text().split(',').filter(Boolean)

const visibleColumnMeta = (wrapper: VueWrapper): Array<{ key: string; sortable: boolean }> =>
  JSON.parse(wrapper.get('[data-test="columns-meta"]').text())

const getButtonByText = (wrapper: VueWrapper, text: string) => {
  const button = wrapper.findAll('button').find((item) => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

describe('user KeysView column settings', () => {
  beforeEach(() => {
    localStorage.clear()

    listKeys.mockReset()
    updateKey.mockReset()
    vi.mocked(keysAPI.create).mockReset()
    getPublicSettings.mockReset()
    getDashboardApiKeysUsage.mockReset()
    getAvailableGroups.mockReset()
    getUserGroupRates.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
    copyToClipboard.mockReset()
    isCurrentStep.mockReset()
    nextStep.mockReset()

    listKeys.mockResolvedValue({
      items: [createApiKey()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getPublicSettings.mockResolvedValue({})
    getDashboardApiKeysUsage.mockResolvedValue({ stats: {} })
    getAvailableGroups.mockResolvedValue([])
    getUserGroupRates.mockResolvedValue({})
    isCurrentStep.mockReturnValue(false)
  })

  it.each([
    { platform: 'openai', choice: 'codexHttp', app: 'codex', webSocket: false },
    { platform: 'openai', choice: 'codexWebSocket', app: 'codex', webSocket: true },
    { platform: 'composite', choice: 'claudeCode', app: 'claude', webSocket: undefined },
    { platform: 'composite', choice: 'codexHttp', app: 'codex', webSocket: false },
    { platform: 'composite', choice: 'geminiCli', app: 'gemini', webSocket: undefined },
    { platform: 'antigravity', choice: 'geminiCli', app: 'gemini', webSocket: undefined },
  ])('imports a $platform key to CC Switch after choosing $choice', async ({ platform, choice, app, webSocket }) => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), group_id: 1, group: { id: 1, name: 'Test group', platform } }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView(true)
    const open = vi.spyOn(window, 'open').mockReturnValue(null)

    try {
      const openImport = async () => {
        await wrapper.get('[data-test="use-key"]').trigger('click')
        wrapper.getComponent({ name: 'ASegmented' }).vm.$emit('update:value', 'one-click')
        await flushPromises()
      }
      await openImport()
      expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
      await wrapper.get('[data-test="close-dialog"]').trigger('click')
      await flushPromises()
      expect(open).not.toHaveBeenCalled()
      await openImport()
      const value = choice === 'codexHttp' ? 'codex-http' : choice === 'codexWebSocket' ? 'codex-websocket' : choice === 'claudeCode' ? 'claude' : 'gemini'
      await wrapper.get('#ccs-client').setValue(value)
      await flushPromises()
      await wrapper.get('#ccs-model').setValue(app === 'gemini' ? 'gemini-3.1-pro' : 'gpt-5.4')
      await flushPromises()
      await wrapper.get('[data-test="import"]').trigger('click')
      expect(open).toHaveBeenCalledTimes(1)
      expect(open).toHaveBeenCalledWith(expect.stringMatching(/^ccswitch:\/\/v1\/import\?/), '_self')
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('app')).toBe(app)

      if (webSocket === undefined) {
        expect(params.get('endpoint')).toBe(platform === 'antigravity' ? `${window.location.origin}/antigravity` : window.location.origin)
        expect(params.has('config')).toBe(app === 'claude')
      } else {
        const config = atob(params.get('config') || '')
        const [, provider] = config.split('[model_providers.ikun]\n')
        expect(provider).toContain(`\nsupports_websockets = ${webSocket}\n`)
        expect(provider).toContain(`base_url = "${window.location.origin}/v1"`)
        expect(provider).toContain('experimental_bearer_token = "sk-test-key"')
      }
    } finally {
      open.mockRestore()
      wrapper.unmount()
    }
  })

  it.each([
    { initialStatus: 'quota_exhausted', status: 'active', formStatus: 'active' },
    { initialStatus: 'inactive', status: 'inactive', formStatus: 'inactive' },
    { initialStatus: 'active', status: 'active', formStatus: 'inactive' },
  ] as const)('syncs quota reset from $initialStatus to $status with form status $formStatus', async ({ initialStatus, status, formStatus }) => {
    const key: ApiKey = {
      ...createApiKey(), group_id: 1, quota: 10, quota_used: 10,
      status: initialStatus,
    }
    listKeys.mockResolvedValueOnce({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    updateKey.mockResolvedValue({ ...key, status, quota_used: 0 })
    const wrapper = await mountView()
    await getButtonByText(wrapper, 'common.edit').trigger('click')
    await wrapper.get('[data-tour="key-form-name"]').setValue('Unsaved name')
    const statusSelect = wrapper.findAllComponents({ name: 'ASelect' })
      .find((select) => select.props('options').length === 2 &&
        select.props('options')[0].value === 'active')!
    statusSelect.vm.$emit('update:value', 'inactive')
    await wrapper.get('button[title="keys.resetQuotaUsed"]').trigger('click')
    const confirmation = wrapper.findAllComponents({ name: 'AModal' })
      .find((dialog) => dialog.props('title') === 'keys.resetQuotaTitle')!
    confirmation.vm.$emit('ok')
    await flushPromises()

    expect(updateKey).toHaveBeenNthCalledWith(1, key.id, { reset_quota: true })
    expect(wrapper.findComponent({ name: 'DataTable' }).props('data')[0])
      .toMatchObject({ status, quota_used: 0 })
    expect(statusSelect.props('value')).toBe(formStatus)
    expect((wrapper.get('[data-tour="key-form-name"]').element as HTMLInputElement).value)
      .toBe('Unsaved name')

    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(updateKey).toHaveBeenNthCalledWith(2, key.id, expect.objectContaining({ name: 'Unsaved name', status: formStatus }))
    wrapper.unmount()
  })


  it('保留四个行操作，并在同一抽屉合并接入指南与手动配置', async () => {
    const key = { ...createApiKey(), group_id: 1, group: { id: 1, name: 'Claude', platform: 'anthropic' } }
    listKeys.mockResolvedValue({ items: [key], total: 1, pages: 1 })
    const wrapper = await mountView()
    expect(wrapper.get('.keys-row-actions').findAll('button').map(button => button.text()))
      .toEqual(['common.edit', 'keys.access.action', 'keys.disable', 'common.delete'])
    await wrapper.get('[data-test="use-key"]').trigger('click')
    const guide = () => wrapper.findComponent({ name: 'KeyAgentGuide' })
    const modes = wrapper.findComponent({ name: 'ASegmented' })
    expect(modes.props('options')).toEqual([
      { value: 'manual', label: 'keys.access.guide.title' },
      { value: 'one-click', label: 'keys.access.oneClick' },
    ])
    expect(guide().props('apiKey')).toMatchObject({ id: key.id })
    expect(wrapper.findComponent({ name: 'CcSwitchImportDialog' }).exists()).toBe(false)
    guide().vm.$emit('update:clientId', 'openclaw')
    guide().vm.$emit('import', 'openclaw')
    await nextTick()
    expect(guide().exists()).toBe(false)
    expect(wrapper.findComponent({ name: 'CcSwitchImportDialog' }).props()).toMatchObject({ embedded: true, preferredClient: 'openclaw' })
    modes.vm.$emit('update:value', 'manual')
    await nextTick()
    expect(guide().props('clientId')).toBe('openclaw')
    expect(wrapper.findComponent({ name: 'CcSwitchImportDialog' }).exists()).toBe(false)
    guide().vm.$emit('update:method', 'magpie')
    guide().vm.$emit('magpie')
    await nextTick()
    expect(wrapper.findComponent({ name: 'MagpieImportDialog' }).props('embedded')).toBe(true)
    expect(wrapper.findComponent({ name: 'CcSwitchImportDialog' }).exists()).toBe(false)
    modes.vm.$emit('update:value', 'manual')
    await nextTick()
    expect(guide().props()).toMatchObject({ clientId: 'openclaw', method: 'magpie' })
    wrapper.unmount()
  })


  it('更换旧版停用密钥的分组时保留停用状态', async () => {
    const legacy = { ...createApiKey(), status: 'disabled' } as unknown as ApiKey
    listKeys.mockResolvedValue({ items: [legacy], total: 1, pages: 1 })
    updateKey.mockResolvedValue({ ...legacy, group_id: 42, status: 'inactive' })
    const wrapper = await mountView()
    wrapper.findComponent({ name: 'KeyListTable' }).vm.$emit('changeGroup', legacy, 42)
    await flushPromises()
    expect(updateKey).toHaveBeenCalledWith(legacy.id, { group_id: 42, status: 'inactive' })
    wrapper.unmount()
  })

  it('uses the default API key columns with low-frequency columns hidden', async () => {
    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'key',
      'group',
      'current_concurrency',
      'usage',
      'expires_at',
      'status',
      'created_at',
      'actions',
    ])
    expect(visibleColumnKeys(wrapper)).not.toContain('rate_limit')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_at')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_ip')
    expect(visibleColumnKeys(wrapper)).not.toContain('id')
  })

  it('opens bulk editing with only selected visible keys', async () => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    expect(table.props('selectable')).toBe(true)
    table.vm.$emit('update:selectedKeys', [1, 99])
    await nextTick()
    await wrapper.get('[data-test="bulk-edit-keys"]').trigger('click')
    const modal = wrapper.findComponent({ name: 'BulkEditKeysModal' })
    expect(modal.props('show')).toBe(true)
    expect(modal.props('selectedKeys').map((key: ApiKey) => key.id)).toEqual([1])
    wrapper.unmount()
  })

  it.each(['filter', 'page size', 'sort'])('clears selection on %s changes', async (change) => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    if (change === 'filter') {
      wrapper.findComponent({ name: 'KeyListToolbar' }).vm.$emit('search')
    } else if (change === 'page size') {
      await wrapper.get('[data-test="page-size-50"]').trigger('click')
    } else {
      table.vm.$emit('sort', 'created_at', 'asc')
    }
    await flushPromises()
    expect(table.props('selectedKeys')).toEqual([])
    expect(wrapper.find('[data-test="bulk-edit-keys"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('removes successful keys from the selection and refreshes the table', async () => {
    listKeys.mockResolvedValue({
      items: [createApiKey(), { ...createApiKey(), id: 2, name: 'Second' }],
      total: 2, pages: 1
    })
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1, 2])
    await nextTick()
    await wrapper.get('[data-test="bulk-edit-keys"]').trigger('click')
    wrapper.findComponent({ name: 'BulkEditKeysModal' }).vm.$emit('updated', [1])
    await flushPromises()
    expect(listKeys).toHaveBeenCalledTimes(2)
    expect(table.props('selectedKeys')).toEqual([2])
    wrapper.unmount()
  })

  it('drops keys that are no longer visible after a refresh', async () => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    listKeys.mockResolvedValue({ items: [], total: 0, pages: 0 })
    await wrapper.get('button[title="Refresh"]').trigger('click')
    await flushPromises()
    expect(table.props('selectedKeys')).toEqual([])
    wrapper.unmount()
  })

  it('shows a hidden column when toggled and persists the preference', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'Rate Limit').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('rate_limit')
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['id', 'last_used_at', 'last_used_ip'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('shows the API key ID column when toggled', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'ID').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('id')
    expect(wrapper.get('[data-test="key-id"]').text()).toBe('#1')
    expect(visibleColumnMeta(wrapper).find((column) => column.key === 'id')?.sortable).toBe(true)
  })

  it('shows the last used IP column when toggled', async () => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), last_used_ip: '203.0.113.10' }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'Last Used IP').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('last_used_ip')
    expect(wrapper.get('[data-test="last-used-ip"]').text()).toBe('203.0.113.10')
  })

  it('restores column preferences from localStorage on mount', async () => {
    localStorage.setItem('api-key-hidden-columns', JSON.stringify(['group', 'created_at']))
    localStorage.setItem('api-key-column-settings-version', '1')

    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'key',
      'current_concurrency',
      'usage',
      'rate_limit',
      'expires_at',
      'status',
      'last_used_at',
      'actions',
    ])
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['group', 'created_at', 'last_used_ip', 'id'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('does not include always-visible columns in the toggleable menu', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await nextTick()

    const columnMenuText = wrapper.text()
    expect(columnMenuText).toContain('API Key')
    expect(columnMenuText).toContain('ID')
    expect(columnMenuText).toContain('Current Concurrency')
    expect(columnMenuText).toContain('Rate Limit')
    expect(columnMenuText).toContain('Last Used IP')
    expect(columnMenuText).not.toContain('Name')
    expect(columnMenuText).not.toContain('Actions')
  })

  it('renders the current concurrency value', async () => {
    const wrapper = await mountView()

    expect(wrapper.get('[data-test="current-concurrency"]').text()).toBe('3')
  })

  it('marks current concurrency as sortable', async () => {
    const wrapper = await mountView()

    const currentConcurrencyColumn = visibleColumnMeta(wrapper).find(
      (column) => column.key === 'current_concurrency'
    )
    expect(currentConcurrencyColumn?.sortable).toBe(true)
  })

  it.each([
    { key: 'current_concurrency', order: 'asc' },
    { key: 'group', order: 'asc' },
    { key: 'group', order: 'desc' },
  ] as const)('keeps filters and resets pagination and selection when sorting $key $order', async ({ key, order }) => {
    getAvailableGroups.mockResolvedValue([{ id: 42, name: 'OpenAI' }])
    const wrapper = await mountView()

    await wrapper.get('[data-test="page-size-50"]').trigger('click')
    await flushPromises()

    await wrapper.findComponent({ name: 'KeyListToolbar' }).vm.$emit('update:search', 'target')
    await wrapper.findComponent({ name: 'KeyListToolbar' }).vm.$emit('search')
    await flushPromises()

    const selects = wrapper.findAllComponents({ name: 'ASelect' })
    await selects[0].vm.$emit('update:value', 42)
    await flushPromises()
    await selects[1].vm.$emit('update:value', 'active')
    await flushPromises()

    await wrapper.get('[data-test="page-2"]').trigger('click')
    await flushPromises()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    expect(table.props('selectedKeys')).toEqual([1])
    expect(visibleColumnMeta(wrapper).find((column) => column.key === key)?.sortable).toBe(true)
    listKeys.mockClear()

    table.vm.$emit('sort', key, order)
    await flushPromises()

    expect(table.props('selectedKeys')).toEqual([])
    expect(listKeys).toHaveBeenLastCalledWith(
      1,
      50,
      {
        search: 'target',
        status: 'active',
        group_id: 42,
        sort_by: key,
        sort_order: order,
      },
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
    wrapper.unmount()
  })

  describe('create provider selection', () => {
    const platforms = ['anthropic', 'openai', 'kimi', 'zhipu', 'deepseek', 'minimax', 'gemini', 'grok', 'antigravity', 'composite', 'opencode_go', 'typesafe']
    const availableGroups = platforms.map((platform, index) => ({
      id: index + 1,
      // Deliberately ambiguous names: classification must follow the platform.
      name: `Shared group ${index + 1}`,
      platform,
      description: `线路说明 ${platform}`,
      rate_multiplier: 1,
      subscription_type: 'standard',
    }))
    const optionIds = (wrapper: VueWrapper) => wrapper.findAll('[data-catalog-group]').map(row => Number(row.attributes('data-catalog-group')))
    const chooseProvider = (wrapper: VueWrapper, value: string) => wrapper.get(`[data-vendor="${value}"]`).trigger('click')
    const chooseGroup = (wrapper: VueWrapper, id: number) => wrapper.get(`input[name="key-group"][value="${id}"]`).setValue()
    const openCreate = async () => {
      const wrapper = await mountView()
      await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
      return wrapper
    }

    beforeEach(() => {
      getAvailableGroups.mockResolvedValue(availableGroups)
    })

    it('智能路由通过分组列表追加，排除重复候选并保持替换和排序结果', async () => {
      const wrapper = await openCreate()
      await wrapper.get('[data-testid="key-smart-routing"]').trigger('click')
      const editor = wrapper.findComponent({ name: 'SmartRoutingEditor' })
      const select = (id: number) => editor.findAllComponents({ name: 'KeyGroupSelect' })
        .find(component => component.props('value') === id)!
      for (const id of [2, 1, 2]) {
        await wrapper.get(`[data-catalog-group="${id}"] button`).trigger('click')
      }
      expect(editor.props('modelValue')).toEqual([2, 1])
      expect(select(2).props('groups')).toContainEqual(expect.objectContaining({ id: 2, description: '线路说明 openai' }))
      expect(select(2).props('groups')).not.toContainEqual(expect.objectContaining({ id: 1 }))
      select(2).vm.$emit('change', 1)
      await nextTick()
      expect(editor.props('modelValue')).toEqual([2, 1])

      select(2).vm.$emit('change', 5)
      await nextTick()
      expect(editor.props('modelValue')).toEqual([5, 1])
      await editor.findAll('[data-testid="smart-route-row"]')[1]
        .get('button[aria-label="keys.smartRoutingMoveUp"]').trigger('click')
      expect(editor.props('modelValue')).toEqual([1, 5])
      await editor.findAll('[data-testid="smart-route-row"]')[0]
        .get('button[aria-label="keys.smartRoutingRemove"]').trigger('click')
      expect(editor.props('modelValue')).toEqual([5])
      await chooseProvider(wrapper, 'openai')
      await wrapper.get('[data-catalog-group="2"] button').trigger('click')
      await wrapper.get('[data-testid="key-smart-routing"]').trigger('click')
      expect(wrapper.get('.picker-row.is-selected').attributes('data-catalog-group')).toBe('5')
      wrapper.unmount()
    })

    it('creates an ordered cross-provider route without losing the candidate order', async () => {
      const wrapper = await openCreate()
      await wrapper.get('[data-tour="key-form-name"]').setValue('Universal key')
      await wrapper.get('#key-concurrency').trigger('click')
       await wrapper.get('.keys-concurrency input').setValue('3')
       await wrapper.get('[data-testid="key-smart-routing"]').trigger('click')
      const editor = wrapper.findComponent({ name: 'SmartRoutingEditor' })
      expect(editor.props('groups')).toHaveLength(12)
      editor.vm.$emit('update:modelValue', [2, 1, 5])
      await nextTick()
      vi.mocked(keysAPI.create).mockResolvedValue({ ...createApiKey(), group_id: 2, group_ids: [2, 1, 5] })
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      expect(vi.mocked(keysAPI.create).mock.calls[0][1]).toBe(2)
      expect(vi.mocked(keysAPI.create).mock.calls[0][7]).toMatchObject({ concurrency_limit: 3 })
      expect(vi.mocked(keysAPI.create).mock.calls[0][9]).toEqual([2, 1, 5])
    })

    it('retains existing routes on edits and explicitly converts to a single route', async () => {
      const key = { ...createApiKey(), group_id: 2, group_ids: [2, 1, 5] }
      listKeys.mockResolvedValue({ items: [key], total: 1, page: 1, pages: 1, page_size: 20 })
      updateKey.mockResolvedValue(key)
      const wrapper = await mountView()
      await getButtonByText(wrapper, 'common.edit').trigger('click')
      expect(wrapper.findComponent({ name: 'SmartRoutingEditor' }).props('modelValue')).toEqual([2, 1, 5])
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      expect(updateKey).toHaveBeenCalledWith(key.id, expect.objectContaining({ group_id: 2, group_ids: [2, 1, 5] }))
      await getButtonByText(wrapper, 'common.edit').trigger('click')
      await wrapper.get('[data-testid="key-smart-routing"]').trigger('click')
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      expect(updateKey).toHaveBeenLastCalledWith(key.id, expect.objectContaining({ group_id: 2, group_ids: [2] }))
    })

    it('创建时直接展示全部可用厂商，按平台而非名称分类，保留外层筛选', async () => {
      const wrapper = await openCreate()
      expect(wrapper.find('[data-tour="keys-group-catalog"]').exists()).toBe(false)
      expect(wrapper.findAll('[data-vendor]')).toHaveLength(12)
      expect(optionIds(wrapper)).toHaveLength(12)
      await chooseProvider(wrapper, 'openai')
      expect(optionIds(wrapper)).toEqual([2])
      await chooseProvider(wrapper, 'deepseek')
      expect(optionIds(wrapper)).toEqual([5])
      expect(wrapper.findAllComponents({ name: 'ASelect' })[0].props('options')).toHaveLength(14)
    })

    it('更换厂商后只提交新分组，多个候选时不能沿用旧组', async () => {
      getAvailableGroups.mockResolvedValue([...availableGroups, { ...availableGroups[4], id: 15 }])
      const wrapper = await openCreate()
      await wrapper.get('[data-tour="key-form-name"]').setValue('My key')
      await chooseGroup(wrapper, 1)
      await chooseProvider(wrapper, 'deepseek')
      expect(wrapper.find('.picker-row.is-selected').exists()).toBe(false)
      await wrapper.get('#key-form').trigger('submit')
      expect(keysAPI.create).not.toHaveBeenCalled()
      expect(showError).toHaveBeenCalledWith('keys.groupRequired')

      await chooseGroup(wrapper, 5)
      vi.mocked(keysAPI.create).mockResolvedValue({ ...createApiKey(), group_id: 5 })
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      expect(keysAPI.create).toHaveBeenCalledOnce()
      expect(vi.mocked(keysAPI.create).mock.calls[0].slice(0, 2)).toEqual(['My key', 5])
    })

    it('引导创建成功后直接接入刚保存的密钥，即使它还不在当前列表中', async () => {
      isCurrentStep.mockReturnValue(true)
      const wrapper = await openCreate()
      await wrapper.get('[data-tour="key-form-name"]').setValue('First key')
      await chooseGroup(wrapper, 1)
      vi.mocked(keysAPI.create).mockResolvedValue({ ...createApiKey(), id: 92, name: 'First key', group_id: 1 })
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()

      expect(wrapper.findComponent({ name: 'KeyAccessDrawer' }).props('apiKey')).toMatchObject({
        id: 92, name: 'First key', group: { id: 1 },
      })
      expect(nextStep).toHaveBeenCalledOnce()
    })

    it('只有一个分组时直接选中，不展示不可用厂商', async () => {
      getAvailableGroups.mockResolvedValue([availableGroups[5]])
      const wrapper = await openCreate()
      expect(wrapper.findAll('[data-vendor]')).toHaveLength(1)
      expect(optionIds(wrapper)).toEqual([6])
      expect(wrapper.get('.picker-row.is-selected').attributes('data-catalog-group')).toBe('6')
    })

    it('无可用组时有提示和刷新入口', async () => {
      getAvailableGroups.mockResolvedValue([])
      const wrapper = await openCreate()
      expect(wrapper.get('[data-tour="key-form-group"]').text()).toContain('keys.groupCatalog.none')
      expect(optionIds(wrapper)).toEqual([])
      expect(wrapper.find('.key-tag').exists()).toBe(false)
    })

    it('异步到达的唯一分组也能直接选中', async () => {
      let resolveGroups!: (value: typeof availableGroups) => void
      getAvailableGroups.mockReturnValue(new Promise((resolve) => { resolveGroups = resolve }))
      const wrapper = await openCreate()
      resolveGroups([availableGroups[1]])
      await flushPromises()
      expect(wrapper.get('.picker-row.is-selected').attributes('data-catalog-group')).toBe('2')
    })

    it('重开时清除厂商筛选，编辑时回显已选分组并以新选择作为路由首选', async () => {
      const key = { ...createApiKey(), group_id: 2, group_ids: [2], status: 'inactive', ip_whitelist: ['192.0.2.1'] }
      listKeys.mockResolvedValue({ items: [key], total: 1, page: 1, pages: 1, page_size: 20 })
      const wrapper = await openCreate()
      await chooseProvider(wrapper, 'deepseek')
      expect(wrapper.get('.picker-row.is-selected').attributes('data-catalog-group')).toBe('5')
      await wrapper.get('[data-test="close-dialog"]').trigger('click')
      await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
      expect(optionIds(wrapper)).toHaveLength(12)
      expect(wrapper.find('.picker-row.is-selected').exists()).toBe(false)
      await wrapper.get('[data-test="close-dialog"]').trigger('click')
      await getButtonByText(wrapper, 'common.edit').trigger('click')
      expect(wrapper.findAll('[data-vendor]')).toHaveLength(12)
      expect(optionIds(wrapper)).toHaveLength(12)
      expect(wrapper.get('.picker-row.is-selected').attributes('data-catalog-group')).toBe('2')
      expect(wrapper.get('.group-detail h3').text()).toBe('Shared group 2')
      await chooseGroup(wrapper, 5)
      await wrapper.get('[data-testid="key-smart-routing"]').trigger('click')
      await wrapper.get('[data-catalog-group="1"] button').trigger('click')
      expect(wrapper.get('.keys-editor-selection strong').text()).toBe('Shared group 5 → Shared group 1')
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      expect(updateKey).toHaveBeenCalledWith(key.id, expect.objectContaining({
        group_id: 5, group_ids: [5, 1], status: 'inactive', ip_whitelist: key.ip_whitelist,
      }))
    })
  })

  describe('usage stats loading', () => {
    it('renders the key list without waiting for slow usage stats', async () => {
      let resolveUsage!: (value: { stats: Record<string, unknown> }) => void
      getDashboardApiKeysUsage.mockReturnValue(new Promise((resolve) => { resolveUsage = resolve }))
      const wrapper = await mountView()

      const table = wrapper.findComponent({ name: 'DataTable' })
      expect(table.props('loading')).toBe(false)
      expect(table.props('data')).toHaveLength(1)
      expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(true)

      resolveUsage({
        stats: { 1: { api_key_id: 1, today_actual_cost: 0.5, total_actual_cost: 12.25 } },
      })
      await flushPromises()
      expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(false)
      expect(wrapper.get('[data-test="usage"]').text()).toContain('$12.2500')
    })

    it('stops showing usage placeholders when the usage request fails', async () => {
      const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
      getDashboardApiKeysUsage.mockRejectedValue(new Error('timeout'))
      const wrapper = await mountView()

      expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(false)
      const usage = () => wrapper.get('[data-test="usage"]').text()
      expect(usage()).not.toContain('$')
      expect(usage()).toContain('—')

      getDashboardApiKeysUsage.mockResolvedValueOnce({
        stats: { 1: { api_key_id: 1, today_actual_cost: 0, total_actual_cost: 12 } },
      })
      await wrapper.get('button[title="Refresh"]').trigger('click')
      await flushPromises()
      expect(usage()).toContain('$0.0000')
      expect(usage()).toContain('$12.0000')

      await wrapper.get('button[title="Refresh"]').trigger('click')
      await flushPromises()
      expect(usage()).not.toContain('$')
      consoleError.mockRestore()
    })
  })
})
