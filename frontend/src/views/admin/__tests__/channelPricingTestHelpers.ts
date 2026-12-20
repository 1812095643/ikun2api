import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import AntSelect from 'ant-design-vue/es/select'
import ChannelsView from '@/views/admin/ChannelsView.vue'

export function mountChannelPricing() {
  return mount(ChannelsView, {
    global: {
      stubs: {
        AppLayout: defineComponent({ template: '<main><slot /></main>' }),
        BusinessDrawer: defineComponent({
          props: ['open'],
          template: '<section v-if="open"><slot /><slot name="footer" /></section>',
        }),
        PlatformBrandIcon: true,
      },
    },
  })
}

type View = ReturnType<typeof mountChannelPricing>

export async function clickChannelButton(wrapper: View, text: string) {
  const button = wrapper.findAll('button').find(button => button.text() === text)
  if (!button) throw new Error(`Missing channel button: ${text}`)
  await button.trigger('click')
  await flushPromises()
}

export async function chooseChannelTab(wrapper: View, label: string) {
  const tab = wrapper.findAll('[role="tab"]').find(tab => tab.text() === label)
  if (!tab) throw new Error(`Missing channel tab: ${label}`)
  await tab.trigger('click')
  await flushPromises()
}

export function channelSelect(wrapper: View, label: string) {
  const select = wrapper.findAllComponents(AntSelect).find(select => select.attributes('aria-label') === label)
  if (!select) throw new Error(`Missing channel select: ${label}`)
  return select
}

export async function selectChannelGroup(wrapper: View, id: number) {
  channelSelect(wrapper, 'admin.channels.form.groups').vm.$emit('update:value', [id])
  await flushPromises()
}

export async function openChannelFeatures(wrapper: View, platform: string) {
  await chooseChannelTab(wrapper, `admin.groups.platforms.${platform}`)
  const header = wrapper.findAll('.ant-collapse-header').find(row => row.text() === 'admin.channels.workspace.platformFeatures')
  if (!header) throw new Error('Missing channel features panel')
  if (header.attributes('aria-expanded') !== 'true') await header.trigger('click')
  await flushPromises()
}
