import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref } from 'vue'
import AnnouncementTimeline from '../AnnouncementTimeline.vue'
import AnnouncementBell from '../AnnouncementBell.vue'
import AnnouncementCenter from '../AnnouncementCenter.vue'
import UserDashboardAnnouncements from '@/components/user/dashboard/UserDashboardAnnouncements.vue'
import { useAnnouncementStore } from '@/stores/announcements'
import type { UserAnnouncement } from '@/types'

vi.mock('vue-i18n', async original => ({ ...(await original<typeof import('vue-i18n')>()), useI18n: () => ({ t: (key: string) => key, locale: ref('zh-CN') }) }))
enableAutoUnmount(afterEach)
afterEach(() => {
  document.body.innerHTML = ''
  sessionStorage.clear()
})
const items: UserAnnouncement[] = [
 { id: 2, title: '模型上新', content: '<script>bad()</script>支持 **新模型** <img src="x" onerror="bad()">', notify_mode: 'silent', created_at: '2026-11-02T12:00:00Z', updated_at: '2026-11-02T12:00:00Z' },
 { id: 1, title: '服务更新', content: '第二条公告', notify_mode: 'silent', read_at: '2026-10-01T12:00:00Z', created_at: '2026-10-01T12:00:00Z', updated_at: '2026-10-01T12:00:00Z' }
]
describe('announcement timeline', () => {
 it('仪表盘最多显示最新六条公告，打开指定正文并同步已读', async () => {
   setActivePinia(createPinia())
   const store = useAnnouncementStore()
   store.announcements = [
     { ...items[1], id: 3, title: '结算通知', starts_at: '2026-11-05T00:00:00Z' },
     { ...items[0], id: 4, title: '维护公告', created_at: '2026-09-10T00:00:00Z' },
     ...structuredClone(items),
   ]
   const fetch = vi.spyOn(store, 'fetchAnnouncements').mockResolvedValue()
   const markRead = vi.spyOn(store, 'markAsRead').mockImplementation(async id => {
     const item = store.announcements.find(item => item.id === id)
     if (item) item.read_at = '2026-11-06T00:00:00Z'
   })
   mount(AnnouncementCenter, { props: { userId: 1, mobile: false }, attachTo: document.body })
   const card = mount(UserDashboardAnnouncements, { attachTo: document.body })
   const entries = card.findAll('.dash-announcement-entry')
   expect(entries.map(entry => entry.attributes('title'))).toEqual(['结算通知', '模型上新', '服务更新', '维护公告'])
   await entries[3].trigger('click')
   await flushPromises()
   expect(document.querySelector('[role="dialog"] h2')?.textContent?.trim()).toBe('维护公告')
   expect(markRead.mock.calls).toEqual([[4]])
   expect(entries[3].find('.is-unread').exists()).toBe(false)
   expect(fetch).not.toHaveBeenCalled()
   document.querySelector<HTMLButtonElement>('[role="dialog"] [data-testid="announcement-popup-dismiss"]')!.click()
   await flushPromises()
   await card.get('.dash-inline-action').trigger('click')
   await flushPromises()
   expect(document.querySelector('.announcement-panel[role="dialog"]')).not.toBeNull()
   expect(document.querySelector('.timeline-entry')).not.toBeNull()
   expect(fetch.mock.calls).toEqual([[true]])

   store.announcements.push(...['历史公告一', '历史公告二', '历史公告三'].map((title, index) => ({
     ...items[1], id: index + 5, title, created_at: `2026-08-0${3 - index}T00:00:00Z`,
   })))
   await flushPromises()
   expect(card.findAll('.dash-announcement-entry').map(entry => entry.attributes('title'))).toEqual([
     '结算通知', '模型上新', '服务更新', '维护公告', '历史公告一', '历史公告二',
   ])
 })
 it('groups entries by month, shows status and never renders preview HTML', async () => {
   const wrapper = mount(AnnouncementTimeline, { props: { items, loading: false, emptyLabel: '暂无公告' } })
   expect(wrapper.findAll('h3')).toHaveLength(2)
   expect(wrapper.findAll('.timeline-unread')).toHaveLength(1)
   expect(wrapper.find('script').exists()).toBe(false)
   expect(wrapper.find('img').exists()).toBe(false)
   await wrapper.get('button').trigger('click')
   expect(wrapper.emitted('open')?.[0][0]).toEqual(items[0])
 })
 it('opens a timeline entry in the reader, saves its read state and retains the drawer', async () => {
   setActivePinia(createPinia())
   const store = useAnnouncementStore()
   store.announcements = structuredClone(items)
   vi.spyOn(store, 'fetchAnnouncements').mockResolvedValue()
   const read = vi.spyOn(store, 'markAsRead').mockImplementation(async id => { store.announcements.find(a => a.id === id)!.read_at = '2026-11-03T00:00:00Z' })
   const center = mount(AnnouncementCenter, { props: { userId: 1, mobile: false }, attachTo: document.body })
   const wrapper = mount(AnnouncementBell, { attachTo: document.body })
   expect(wrapper.get('.announcement-count .ant-badge-count').attributes('title')).toBe('1')
   await wrapper.get('button').trigger('click')
   await flushPromises()
   const entry = document.body.querySelector<HTMLButtonElement>('.timeline-entry')!
   entry.click(); await flushPromises()
   expect(read).toHaveBeenCalledWith(2)
   expect(document.querySelector('.announcement-panel[role="dialog"]')).not.toBeNull()
   expect(document.querySelector('.ikun-announcement-modal[role="dialog"] h2')?.textContent).toBe(items[0].title)
   expect(document.body.querySelector('.markdown-body script')).toBeNull()
   expect(document.body.querySelector('.markdown-body img')?.getAttribute('onerror')).toBeNull()
   const close = document.querySelector<HTMLButtonElement>('.ikun-announcement-modal [data-testid="announcement-popup-dismiss"]')!
   close.click()
   await flushPromises()
   expect(document.body.querySelector('.timeline-entry')?.closest('.is-unread')).toBeNull()
   expect(wrapper.find('.announcement-count').exists()).toBe(false)
   expect(center.find('.announcement-ticker').exists()).toBe(true)
 })
 it('hides the ticker on mobile while keeping announcement access available', async () => {
   setActivePinia(createPinia())
   const store = useAnnouncementStore()
   store.announcements = structuredClone(items)
   vi.spyOn(store, 'fetchAnnouncements').mockResolvedValue()
   const center = mount(AnnouncementCenter, { props: { userId: 1, mobile: true }, attachTo: document.body })
   expect(center.find('.announcement-ticker').exists()).toBe(false)
   window.dispatchEvent(new Event('ikun-open-announcements'))
   await flushPromises()
   expect(document.querySelector('.announcement-panel')).not.toBeNull()
 })
 it('keeps desktop ticker links unread and opens the timeline without opening the reader', async () => {
   setActivePinia(createPinia())
   const store = useAnnouncementStore()
   store.announcements = structuredClone(items)
   const read = vi.spyOn(store, 'markAsRead')
   const center = mount(AnnouncementCenter, { props: { userId: 1, mobile: false }, attachTo: document.body })
   await center.get('.ticker-title').trigger('click')
   await flushPromises()
   expect(document.querySelector('.announcement-panel [data-announcement-id="2"]')).not.toBeNull()
   expect(document.querySelector('.ikun-announcement-modal .markdown-body')).toBeNull()
   expect(read).not.toHaveBeenCalled()
   await center.get('.ticker-dismiss').trigger('click')
   expect(center.find('.announcement-ticker').exists()).toBe(false)
 })
})
