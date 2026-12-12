import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n, loadLocaleMessages } from '@/i18n'
import TeamKeysPanel from '@/components/team/TeamKeysPanel.vue'
import TeamWorkspaceView from '../TeamWorkspaceView.vue'

const api = vi.hoisted(() => ({
  listMyTeams: async () => [],
  getTeamDetail: vi.fn(),
  createTeamAPIKey: vi.fn(),
  updateTeamAPIKey: vi.fn(),
}))

vi.mock('@/api/teams', () => ({ teamsAPI: api }))
vi.mock('@/api/groups', () => ({ userGroupsAPI: { getAvailable: async () => [{ id: 5, name: 'Group' }] } }))
vi.mock('@/api/totp', () => ({ totpAPI: { getStatus: async () => ({ enabled: false }) } }))
vi.mock('@/stores', () => ({ useAuthStore: () => ({ user: { id: 3 } }), useAppStore: () => ({ showSuccess: vi.fn() }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({}) }))
vi.mock('@/composables/useStepUp', () => ({ isStepUpCancelled: () => false }))
vi.mock('vue-router', () => ({ useRoute: () => ({ params: { id: '7' }, query: {} }), useRouter: () => ({}) }))

async function openKeyForm(row?: { ip_whitelist: string[]; ip_blacklist: string[] }) {
  const wrapper = mount(TeamWorkspaceView, {
    global: {
      plugins: [createPinia(), i18n],
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        ADrawer: { template: '<div><slot /><slot name="footer" /></div>' },
        KeyGroupSelect: true,
        RouterLink: true, Icon: true, TeamKeysPanel: true, TeamTabs: true,
      },
    },
  })
  await flushPromises()
  const panel = wrapper.getComponent(TeamKeysPanel)
  expect(panel.props('canCreate')).toBe(true)
  if (row) panel.vm.$emit('edit', { id: 8, name: '1', group_id: 5, ...row })
  else panel.vm.$emit('create')
  await flushPromises()
  if (!row) {
    await wrapper.get('input[type="text"]').setValue('1')
    wrapper.getComponent({ name: 'KeyGroupSelect' }).vm.$emit('change', 5)
    await wrapper.get('input[type="password"]').setValue('example')
  }
  await wrapper.get('.team-form-advanced .ant-collapse-header').trigger('click')
  return wrapper
}

describe('团队成员密钥', () => {
  beforeAll(async () => {
    await loadLocaleMessages('zh')
    i18n.global.locale.value = 'zh'
  })

  beforeEach(() => {
    vi.clearAllMocks()
    api.getTeamDetail.mockResolvedValue({ id: 7, my_role: 'member', status: 'active', allow_member_key_creation: true })
    api.createTeamAPIKey.mockResolvedValue({ key: 'example' })
  })

  it('未开启 IP 限制时，密码自动填充不会把账号带入 IP 名单', async () => {
    const wrapper = await openKeyForm()
    // 模拟密码管理器将用户名填入密码前的高级文本框。
    const fields = wrapper.findAll('.team-form-advanced input[type="text"]')
    await fields[fields.length - 1]?.setValue('member@example.test')
    expect(wrapper.get('.team-form-advanced [role="switch"]').attributes('aria-checked')).toBe('false')
    expect(wrapper.find('.team-form-advanced textarea').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.createTeamAPIKey).toHaveBeenCalledWith(7, expect.objectContaining({
      name: '1', group_id: 5, ip_whitelist: [], ip_blacklist: [], verification: { password: 'example', code: '' },
    }))
  })

  it('主动启用后支持多行和中英文逗号，保留后端对错误网段的校验和提示', async () => {
    const wrapper = await openKeyForm()
    await wrapper.get('[role="switch"]').trigger('click')
    const [allow, deny] = wrapper.findAll('.team-form-advanced textarea')
    await allow.setValue('192.0.2.1， 192.0.2.2,\n2001:db8::/32')
    await deny.setValue('192.0.2.0/99')
    api.createTeamAPIKey.mockRejectedValueOnce({ reason: 'INVALID_IP_PATTERN', message: 'invalid IP or CIDR pattern' })
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('IP 白名单和黑名单')
    await deny.setValue('192.0.2.0/28')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.createTeamAPIKey).toHaveBeenLastCalledWith(7, expect.objectContaining({
      ip_whitelist: ['192.0.2.1', '192.0.2.2', '2001:db8::/32'], ip_blacklist: ['192.0.2.0/28'],
    }))
  })

  it.each([false, true])('编辑密钥保留原有限制，仅主动关闭时清空（关闭：%s）', async disable => {
    const rules = { ip_whitelist: [], ip_blacklist: ['192.0.2.0/24'] }
    const wrapper = await openKeyForm(rules)
    await wrapper.get('input[type="text"]').setValue('2')
    if (disable) await wrapper.get('[role="switch"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.updateTeamAPIKey).toHaveBeenCalledWith(7, 8, expect.objectContaining({
      ...rules, name: '2', ip_blacklist: disable ? [] : rules.ip_blacklist,
    }))
  })
})
