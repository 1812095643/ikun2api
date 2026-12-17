import { afterEach, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AntSelect from 'ant-design-vue/es/select'
import UsageSelect from '@/components/usage/UsageSelect.vue'
import type { AdminUsageQueryParams } from '@/api/admin/usage'
import UsageCleanupDialog from '../UsageCleanupDialog.vue'

const { createCleanupTask } = vi.hoisted(() => ({ createCleanupTask: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { list: async () => ({ items: [] }) } } }))
vi.mock('@/api/admin/usage', () => ({
  adminUsageAPI: { listCleanupTasks: async () => ({ items: [] }), createCleanupTask }
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
afterEach(() => {
  vi.restoreAllMocks()
  createCleanupTask.mockClear()
})

const stubs = {
  UsageDrawer: { props: ['open'], template: '<section v-if="open"><slot /><slot name="footer" /></section>' },
  UsageDateRange: true,
  UsageSelect: true,
  AModal: {
    props: ['open', 'okText'], emits: ['ok'],
    template: `<section v-if="open" role="dialog"><slot/><button @click="$emit('ok')">{{ okText }}</button></section>`
  }
}

it('shows the active cleanup scope on open, after edits and on confirmation', async () => {
  const options = Intl.DateTimeFormat().resolvedOptions()
  const zone = vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions')
  zone.mockReturnValue({ ...options, timeZone: 'Asia/Tokyo' })
  const wrapper = mount(UsageCleanupDialog, {
    props: {
      show: false, startDate: '2026-09-01', endDate: '2026-09-02',
      filters: { model: 'first-model', user_id: 11, api_key_id: 22, account_id: 33, group_id: 44 }
    },
    global: { stubs }
  })
  await wrapper.setProps({ show: true })
  const model = wrapper.get('[data-testid="usage-filter-field-model"]').getComponent(UsageSelect)
  expect(model.props('modelValue')).toBe('first-model')
  for (const id of ['#11', '#22', '#33', '#44']) expect(wrapper.text()).toContain(id)

  await wrapper.setProps({ modelOptions: ['second-model'] })
  expect(model.props('modelValue')).toBe('first-model')
  expect(model.props('options')).toEqual(expect.arrayContaining([expect.objectContaining({ value: 'first-model' })]))
  model.vm.$emit('update:modelValue', 'second-model')
  await nextTick()
  wrapper.get('[data-testid="usage-filter-field-user_id"]').getComponent(AntSelect).vm.$emit('change', undefined)
  await nextTick()
  expect(wrapper.text()).toContain('Asia/Tokyo')
  zone.mockReturnValue({ ...options, timeZone: 'Europe/Paris' })
  await wrapper.get('.usage-cleanup-actions .ant-btn-primary').trigger('click')
  const confirmation = wrapper.get('[role="dialog"]')
  for (const value of ['2026-09-01', '2026-09-02', 'Asia/Tokyo', 'second-model', '#33', '#44']) {
    expect(confirmation.text()).toContain(value)
  }
  expect(confirmation.text()).not.toMatch(/first-model|#11|#22/)
  await confirmation.findAll('button').find(button => button.text() === 'admin.usage.cleanup.confirmSubmit')!.trigger('click')
  expect(createCleanupTask).toHaveBeenNthCalledWith(1, {
    start_date: '2026-09-01', end_date: '2026-09-02', timezone: 'Asia/Tokyo',
    model: 'second-model', account_id: 33, group_id: 44
  })

  await wrapper.setProps({ show: false })
  await wrapper.setProps({
    show: true, startDate: '2026-08-31', endDate: '2026-09-03',
    filters: { user_id: 55, api_key_id: 66, account_id: 0, model: 'second-model' }
  })
  wrapper.get('[data-testid="usage-filter-field-model"]').getComponent(UsageSelect).vm.$emit('update:modelValue', null)
  await nextTick()
  await wrapper.get('.usage-cleanup-actions .ant-btn-primary').trigger('click')
  const reopened = wrapper.get('[role="dialog"]')
  for (const value of ['2026-08-31', '2026-09-03', 'Europe/Paris', 'admin.usage.allModels', '#55', '#66']) {
    expect(reopened.text()).toContain(value)
  }
  expect(reopened.text()).not.toMatch(/2026-09-0[12]|second-model|#0|#33|#44/)
  await reopened.findAll('button').find(button => button.text() === 'admin.usage.cleanup.confirmSubmit')!.trigger('click')
  expect(createCleanupTask).toHaveBeenCalledTimes(2)
  expect(createCleanupTask).toHaveBeenNthCalledWith(2, {
    start_date: '2026-08-31', end_date: '2026-09-03', timezone: 'Europe/Paris',
    user_id: 55, api_key_id: 66
  })
})

const sync = ' · usage.type: usage.sync'
const stream = ' · usage.type: usage.stream'
const balance = ' · admin.usage.billingType: admin.usage.billingTypeBalance'
const subscription = ' · admin.usage.billingType: admin.usage.billingTypeSubscription'

it.each<[AdminUsageQueryParams, string, boolean?]>([
  [{}, ''],
  [{ request_type: 'sync', billing_type: 0 }, sync + balance, false],
  [{ request_type: 'sync', billing_type: 1 }, sync + subscription, false],
  [{ request_type: 'stream', billing_type: 0 }, stream + balance, true],
  [{ request_type: 'stream', billing_type: 1 }, stream + subscription, true],
  [{ request_type: 'cyber' }, ' · usage.type: usage.cyber'],
  [{ stream: false }, sync],
  [{ stream: true }, stream]
])('previews and submits cleanup filters %j', async (types, suffix, legacyStream) => {
  const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone
  const filters = { model: 'test-model', user_id: 11, group_id: 44, ...types }
  const wrapper = mount(UsageCleanupDialog, {
    props: { show: false, startDate: '2026-09-01', endDate: '2026-09-02', filters },
    global: { stubs }
  })
  await wrapper.setProps({ show: true })
  const scope = `admin.usage.cleanup.range: 2026-09-01 – 2026-09-02 (${timezone})` +
    ' · usage.model: test-model · admin.usage.userFilter #11 · admin.usage.group #44' + suffix
  await wrapper.get('.usage-cleanup-actions .ant-btn-primary').trigger('click')
  const confirmation = wrapper.get('[role="dialog"]')
  expect(confirmation.get('.usage-cleanup-scope').text()).toBe(scope)
  expect(wrapper.get('.usage-cleanup-scope').text()).toBe(scope)
  await confirmation.findAll('button').find(button => button.text() === 'admin.usage.cleanup.confirmSubmit')!.trigger('click')
  expect(createCleanupTask).toHaveBeenLastCalledWith({
    start_date: '2026-09-01', end_date: '2026-09-02', timezone, ...filters,
    ...(legacyStream === undefined ? {} : { stream: legacyStream })
  })
})

it('prevents the web chat filter from silently expanding cleanup to all keys', async () => {
  const wrapper = mount(UsageCleanupDialog, {
    props: { show: true, startDate: '2026-09-01', endDate: '2026-09-02', filters: { api_key_id: -1 } },
    global: { stubs }
  })
  const submit = wrapper.get('.usage-cleanup-actions .ant-btn-primary')
  expect(submit.element.hasAttribute('disabled')).toBe(true)
  expect(wrapper.get('.usage-cleanup-scope').text()).toBe('admin.usage.cleanup.webChatFilter')
  await submit.trigger('click')
  expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  expect(createCleanupTask).not.toHaveBeenCalled()
})
