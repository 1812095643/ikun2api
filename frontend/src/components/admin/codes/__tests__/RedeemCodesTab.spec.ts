import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import AntSelect from 'ant-design-vue/es/select'
import type { RedeemCode } from '@/types'
import RedeemCodesTab from '../RedeemCodesTab.vue'

const { list, batchUpdate, showSuccess } = vi.hoisted(() => ({
  list: vi.fn(),
  batchUpdate: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: { redeem: { list, batchUpdate } },
}))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess }),
}))
vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard: vi.fn() }),
}))
vi.mock('ant-design-vue/es/_util/getScrollBarSize', () => ({
  default: () => 0,
  getTargetScrollBarSize: () => ({ width: 0, height: 0 }),
}))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key, locale: ref('zh-CN') }),
}))

const rows: RedeemCode[] = [
  { id: 1, code: 'TEST-1', type: 'balance', value: 10, status: 'unused', used_by: null, used_at: null, created_at: '2026-01-01T00:00:00Z' },
  { id: 2, code: 'TEST-2', type: 'balance', value: 20, status: 'used', used_by: 5, used_at: '2026-01-01T00:00:00Z', created_at: '2026-01-01T00:00:00Z' },
]

function render() {
  return mount(RedeemCodesTab, {
    attachTo: document.body,
    global: {
      stubs: {
        CodeDrawer: { template: '<div><slot /><slot name="footer" /></div>' },
        UsagePagination: true,
        RedeemGenerateDrawer: true,
        RedeemCleanupDrawer: true,
      },
    },
  })
}

describe('兑换码批量修改', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    localStorage.clear()
    list.mockResolvedValue({ items: rows, page: 1, page_size: 20, total: 2, pages: 1 })
    batchUpdate.mockResolvedValue({ updated: 1 })
  })

  it('只给选中的兑换码提交已勾选字段', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.get('tbody tr.ant-table-row input[type="checkbox"]').setValue(true)
    await wrapper.get('[data-test="batch-update-open"]').trigger('click')
    await wrapper.get('input[data-test="batch-field-status"]').setValue(true)
    wrapper.findAllComponents(AntSelect)
      .find(select => select.attributes()['data-test'] === 'batch-status-select')!.vm.$emit('update:value', 'unused')
    await wrapper.get('input[data-test="batch-field-notes"]').setValue(true)
    await wrapper.get('textarea[data-test="batch-notes-input"]').setValue('maintenance')
    await wrapper.get('[data-test="batch-update-form"]').trigger('submit')
    await flushPromises()

    expect(batchUpdate).toHaveBeenCalledWith([1], { status: 'unused', notes: 'maintenance' })
    expect(showSuccess).toHaveBeenCalledWith('admin.redeem.batchUpdateSuccess')
    wrapper.unmount()
  })

  it('混选已兑换记录时仅允许修改备注', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.get('thead input[type="checkbox"]').setValue(true)
    await wrapper.get('[data-test="batch-update-open"]').trigger('click')
    expect(wrapper.find('[data-test="batch-field-status"]').exists()).toBe(false)
    await wrapper.get('input[data-test="batch-field-notes"]').setValue(true)
    await wrapper.get('textarea[data-test="batch-notes-input"]').setValue('verified')
    await wrapper.get('[data-test="batch-update-form"]').trigger('submit')
    await flushPromises()

    expect(batchUpdate).toHaveBeenCalledWith([1, 2], { notes: 'verified' })
    wrapper.unmount()
  })
})
