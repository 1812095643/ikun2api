import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import UsageFilters from '../UsageFilters.vue'
import UsageCleanupDialog from '../UsageCleanupDialog.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'

const { listCleanupTasks, showError } = vi.hoisted(() => ({ listCleanupTasks: vi.fn(), showError: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { list: vi.fn().mockResolvedValue({ items: [] }) } } }))
vi.mock('@/api/admin/usage', () => ({ adminUsageAPI: { listCleanupTasks, createCleanupTask: vi.fn() } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

enableAutoUnmount(afterEach)
beforeEach(() => { vi.clearAllMocks() })
afterEach(() => { vi.restoreAllMocks() })

const page = (number: number) => ({
  items: [{ id: number, status: 'succeeded', deleted_rows: number, filters: {} }],
  total: 15, page: number, page_size: 5
})
async function openDialog(filters = {}) {
  listCleanupTasks.mockResolvedValue(page(1))
  const wrapper = mount(UsageCleanupDialog, {
    props: { show: false, filters, startDate: '2026-09-01', endDate: '2026-09-02' },
    global: { stubs: {
      UsageDrawer: { props: ['open'], template: '<section v-if="open"><slot /><slot name="footer" /></section>' },
      UsageDateRange: true, UsagePagination: true, UsageSelect: true, AModal: true
    } }
  })
  await wrapper.setProps({ show: true })
  await flushPromises()
  return wrapper
}

it.each(['success', 'failure'])('ignores an older page request that ends with %s', async outcome => {
  const wrapper = await openDialog()
  let resolve!: (value: object) => void
  let reject!: (error: Error) => void
  listCleanupTasks.mockImplementationOnce(() => new Promise((res, rej) => { resolve = res; reject = rej }))
  wrapper.findComponent(UsagePagination).vm.$emit('update:page', 2)
  await flushPromises()
  listCleanupTasks.mockResolvedValueOnce(page(3))
  wrapper.findComponent(UsagePagination).vm.$emit('update:page', 3)
  await flushPromises()
  if (outcome === 'success') resolve(page(2))
  else reject(new Error('old failure'))
  await flushPromises()
  expect(wrapper.findComponent(UsagePagination).props('page')).toBe(3)
  expect(wrapper.text()).toContain('#3')
  expect(showError).not.toHaveBeenCalled()
})

it('ignores a pending result when the dialog closes and reopens', async () => {
  const wrapper = await openDialog()
  let resolve!: (value: object) => void
  listCleanupTasks.mockImplementationOnce(() => new Promise(res => { resolve = res }))
  wrapper.findComponent(UsagePagination).vm.$emit('update:page', 2)
  await flushPromises()
  await wrapper.setProps({ show: false })
  listCleanupTasks.mockResolvedValueOnce(page(1))
  await wrapper.setProps({ show: true })
  await flushPromises()
  resolve(page(2))
  await flushPromises()
  expect(wrapper.findComponent(UsagePagination).props('page')).toBe(1)
  expect(wrapper.text()).toContain('#1')
})

it('keeps list-only filters off the cleanup form', async () => {
  const listOnly = { native_compaction_v2: true, billing_mode: 'image', upstream_model_mismatch: false }
  const list = mount(UsageFilters, { props: { modelValue: listOnly }, global: { stubs: { UsageSelect: true } } })
  const wrapper = await openDialog({ ...listOnly, request_type: 'sync', billing_type: 0 })
  for (const key of Object.keys(listOnly)) {
    const field = `[data-testid="usage-filter-field-${key}"]`
    expect(list.find(field).exists()).toBe(true)
    expect(wrapper.find(field).exists()).toBe(false)
    expect(wrapper.getComponent(UsageFilters).props('modelValue')).not.toHaveProperty(key)
  }
  expect(wrapper.findAll('.usage-filter-label')).toHaveLength(7)
})
