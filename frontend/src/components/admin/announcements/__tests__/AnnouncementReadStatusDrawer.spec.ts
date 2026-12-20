import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import AnnouncementReadStatusDrawer from '../AnnouncementReadStatusDrawer.vue'

const { getReadStatus } = vi.hoisted(() => ({
  getReadStatus: vi.fn(),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    announcements: {
      getReadStatus,
    },
  },
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key, locale: { value: 'en' },
    }),
  }
})

vi.mock('@/composables/usePersistedPageSize', () => ({
  getPersistedPageSize: () => 20,
}))

const DrawerStub = {
  props: ['open', 'title', 'width'],
  emits: ['close'],
  template: '<div><button @click="$emit(\'close\')">Close</button><slot /></div>',
}

describe('AnnouncementReadStatusDrawer', () => {
  beforeEach(() => {
    getReadStatus.mockReset()
    vi.useFakeTimers()
  })

  afterEach(() => vi.useRealTimers())

  it('closes by aborting active requests and clearing debounced reloads', async () => {
    let activeSignal: AbortSignal | undefined
    getReadStatus.mockImplementation(async (...args: any[]) => {
      activeSignal = args[4]?.signal
      return new Promise(() => {})
    })

    const wrapper = mount(AnnouncementReadStatusDrawer, {
      props: {
        open: false,
        announcementId: 1,
        announcementTitle: 'Maintenance',
      },
      global: {
        stubs: {
          AnnouncementAdminDrawer: DrawerStub,
          ATable: true,
          UsagePagination: true,
        },
      },
    })

    await wrapper.setProps({ open: true })
    await flushPromises()

    expect(getReadStatus).toHaveBeenCalledTimes(1)
    expect(activeSignal?.aborted).toBe(false)

    await wrapper.get('button').trigger('click')
    expect(activeSignal?.aborted).toBe(true)
    expect(wrapper.emitted('close')).toHaveLength(1)

    await wrapper.setProps({ open: false })
    await wrapper.setProps({ open: true })
    expect(getReadStatus).toHaveBeenCalledTimes(2)
    await wrapper.get('input').setValue('alice')
    await wrapper.get('button').trigger('click')
    await vi.advanceTimersByTimeAsync(350)
    await flushPromises()

    expect(getReadStatus).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})
