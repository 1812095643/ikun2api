import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent } from 'vue'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import WarmupRuleDialog from '@/components/admin/account-warmup/WarmupRuleDialog.vue'
import { defaultWarmupRule } from '@/api/accountWarmup'

const Drawer = defineComponent({ template: '<section><slot /><slot name="footer" /></section>' })
const props = { show: true, rule: null, initialAccountId: 7, timezone: 'Asia/Shanghai', saving: false, accounts: [{ id: 7, name: '测试 Claude', group_ids: [1], plan: 'pro' }], groups: [{ id: 1, name: 'Claude 分组' }], models: [{ id: 'claude-test', display_name: 'Claude 测试' }] }
function render(rule = props.rule as ReturnType<typeof defaultWarmupRule> | null) {
  return mount(WarmupRuleDialog, { props: { ...props, rule } as any, global: { stubs: { AccountDrawer: Drawer } } })
}
enableAutoUnmount(afterEach)
describe('热身规则抽屉', () => {
  it('从账号入口新建时预选当前账号，保存后仍保持暂停状态', async () => {
    const wrapper = render()
    await wrapper.get('input[placeholder="例如：工作日凌晨热身"]').setValue('  工作日热身  ')
    const select = wrapper.findAllComponents(AntSelect).find(item => item.props('options')?.some((option: any) => option.value === 'claude-test'))!
    select.vm.$emit('update:value', 'claude-test')
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === '保存为暂停规则')!.trigger('click')
    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({ name: '工作日热身', enabled: false, config: { account_ids: [7], model: 'claude-test' } })
  })
  it('编辑规则保留未修改的账号、排除列表和请求保护设置', async () => {
    const rule = defaultWarmupRule('Asia/Shanghai')
    Object.assign(rule, { id: 10, name: '现有规则', enabled: true, version: 3 })
    Object.assign(rule.config, { model: 'claude-test', account_ids: [7], exclude_ids: [9], plans: ['pro'], daily_max: 4, skip_active: false })
    const wrapper = render(rule)
    await wrapper.findAll('button').find(button => button.text() === '保存规则')!.trigger('click')
    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject(rule)
    expect(rule.config.exclude_ids).toEqual([9])
  })
  it('请求次数不是允许的整数时不提交', async () => {
    const rule = defaultWarmupRule('Asia/Shanghai')
    Object.assign(rule, { id: 10, name: '现有规则' })
    rule.config.model = 'claude-test'
    const wrapper = render(rule)
    wrapper.findAllComponents(AntInputNumber).find(item => item.props('max') === 5)!.vm.$emit('update:value', 1.5)
    await flushPromises()
    const button = wrapper.findAll('button').find(item => item.text() === '保存规则')!
    expect(button.attributes('disabled')).toBeDefined()
    await button.trigger('click')
    expect(wrapper.emitted('save')).toBeUndefined()
  })
  it('保存过程中不重复提交或关闭抽屉', async () => {
    const rule = defaultWarmupRule('Asia/Shanghai')
    Object.assign(rule, { id: 10, name: '现有规则' })
    rule.config.model = 'claude-test'
    const wrapper = render(rule)
    await wrapper.setProps({ saving: true })
    await wrapper.findAll('button').find(item => item.text() === '保存规则')!.trigger('click')
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(wrapper.findAll('button').find(item => item.text().replace(/\s/g, '') === '取消')!.attributes('disabled')).toBeDefined()
  })
})
