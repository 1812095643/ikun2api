import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { openConnectionKey } from '../../utils/connectionScope'
import type { OpsDashboardOverview } from '@/api/admin/ops'
import { flushPromises, mount } from '@vue/test-utils'
import OpsDashboardHeader from '../OpsDashboardHeader.vue'
import OpsRequestDetailsModal from '../OpsRequestDetailsModal.vue'

const { listRequestDetails, viewport } = vi.hoisted(() => ({
  listRequestDetails: vi.fn(),
  viewport: { desktop: true },
}))

vi.mock('@vueuse/core', () => ({ useMediaQuery: () => ref(viewport.desktop) }))
vi.mock('@/api/admin/ops', () => ({ opsAPI: { listRequestDetails } }))
vi.mock('@/api', () => ({ adminAPI: { groups: { getAll: vi.fn().mockResolvedValue([]) } } }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ showError: vi.fn() }),
  useAdminSettingsStore: () => ({ opsRealtimeMonitoringEnabled: false }),
}))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

async function openDetails(sort: 'duration_desc' | 'ttft_desc', options: { openConnection?: (row: any) => void; customRange?: [string, string] } = {}) {
  const wrapper = mount(OpsRequestDetailsModal, {
    props: {
      modelValue: false, timeRange: options.customRange ? 'custom' : '1h', preset: { title: 'Details', sort },
      customStartTime: options.customRange?.[0], customEndTime: options.customRange?.[1],
    },
    global: {
      provide: options.openConnection ? { [openConnectionKey]: options.openConnection } : {},
      stubs: { BusinessDrawer: { template: '<div><slot /></div>' }, UsagePagination: true },
    },
  })
  await wrapper.setProps({ modelValue: true })
  await flushPromises()
  return wrapper
}

describe('Ops request latency details', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    viewport.desktop = true
    listRequestDetails.mockResolvedValue({
      items: [
        { kind: 'success', created_at: '2026-09-10T00:00:00Z', request_id: 'req-1', duration_ms: 12000, first_token_ms: 800 },
        { kind: 'success', created_at: '2026-09-10T00:00:01Z', duration_ms: 9000, first_token_ms: 0 },
        { kind: 'success', created_at: '2026-09-10T00:00:02Z', duration_ms: 5000, first_token_ms: null },
      ],
      total: 3,
    })
  })

  it('opens the TTFT card with first-token sorting and successful requests', async () => {
    const wrapper = mount(OpsDashboardHeader, {
      props: { overview: {} as OpsDashboardOverview, platform: '', groupId: null, timeRange: '1h', loading: false, lastUpdated: null },
    })
    await flushPromises()
    const button = wrapper.findAll('button').find((item) =>
      item.text() === 'admin.ops.requestDetails.details' &&
      item.element.parentElement?.textContent?.includes('TTFT'),
    )
    expect(button).toBeDefined()
    await button!.trigger('click')
    expect(wrapper.emitted('openRequestDetails')).toEqual([[
      { title: 'admin.ops.ttftLabel', kind: 'success', sort: 'ttft_desc' },
    ]])
    wrapper.unmount()
  })

  it.each([true, false])('shows TTFT rather than total duration (desktop: %s)', async (desktop) => {
    viewport.desktop = desktop
    const wrapper = await openDetails('ttft_desc')
    expect(listRequestDetails).toHaveBeenCalledWith(expect.objectContaining({ sort: 'ttft_desc' }))
    expect(wrapper.text()).toContain('admin.ops.ttftLabel')
    expect(wrapper.text()).toContain('800 ms')
    expect(wrapper.text()).toContain('0 ms')
    expect(wrapper.text()).not.toContain('12000 ms')
    expect(wrapper.text()).not.toContain('9000 ms')
    expect(wrapper.text()).not.toContain('5000 ms')
    if (desktop) expect(wrapper.findAll('tbody tr.ant-table-row')[2].findAll('td')[4].text()).toBe('-')
    else expect(wrapper.findAll('[data-field="duration"]')[2].text()).toContain('-')
    wrapper.unmount()
  })

  it('沿用自定义时段，并从请求 ID 将原始记录传给连接诊断', async () => {
    const openConnection = vi.fn()
    const customRange: [string, string] = ['2026-09-09T22:00:00Z', '2026-09-10T01:00:00Z']
    const wrapper = await openDetails('duration_desc', { openConnection, customRange })
    expect(listRequestDetails).toHaveBeenCalledWith(expect.objectContaining({ start_time: customRange[0], end_time: customRange[1] }))
    const id = wrapper.findAll('button').find(button => button.text() === 'req-1')
    await id!.trigger('click')
    expect(openConnection).toHaveBeenCalledWith(expect.objectContaining({ request_id: 'req-1', duration_ms: 12000 }))
    wrapper.unmount()
  })

  it('keeps total duration for duration details', async () => {
    const wrapper = await openDetails('duration_desc')
    expect(listRequestDetails).toHaveBeenCalledWith(expect.objectContaining({ sort: 'duration_desc' }))
    expect(wrapper.text()).toContain('admin.ops.requestDetails.table.duration')
    expect(wrapper.text()).toContain('12000 ms')
    expect(wrapper.text()).not.toContain('800 ms')
    wrapper.unmount()
  })
})
