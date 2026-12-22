import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { useModelSquare } from './useModelSquare'
import type { ModelPlazaResponse } from '@/api/modelPlaza'

const { getWorkspaceModels } = vi.hoisted(() => ({ getWorkspaceModels: vi.fn() }))
vi.mock('@/api/modelPlaza', () => ({ getWorkspaceModels }))
vi.mock('@/stores/navigation', () => ({ useNavigationStore: () => ({ viewed: vi.fn() }) }))

describe('模型广场计费分类', () => {
  it('可按厂商、标签和双语简介查找已关联模型，不改变原有计费筛选', async () => {
    getWorkspaceModels.mockResolvedValue({ groups: [
      { id: 1, platform: 'openai', models: [
        { name: 'org/engine', platform: 'openai', pricing: { billing_mode: 'token' }, metadata: {
          vendor: 'Acme', tags_zh: ['长文处理'], description_en: 'Document analysis', capabilities: ['tools'],
        } },
        { name: 'other', platform: 'openai', pricing: { billing_mode: 'token' } },
      ] },
    ] } as unknown as ModelPlazaResponse)
    let state!: ReturnType<typeof useModelSquare>
    const wrapper = mount({ setup() { state = useModelSquare(); return () => null } })
    await flushPromises()
    for (const keyword of ['acme', '长文', 'DOCUMENT', '工具调用']) {
      state.search.value = keyword
      expect(state.entries.value.map(entry => entry.name)).toEqual(['org/engine'])
    }
    state.billing.value = 'per_request'
    expect(state.entries.value).toEqual([])
    wrapper.unmount()
  })

  it('同一模型的按次和 Token 报价独立聚合，同一种计费保留所有分组', async () => {
    getWorkspaceModels.mockResolvedValue({ groups: [
      { id: 1, platform: 'anthropic', models: [{ name: 'same-model', platform: 'anthropic', pricing: { billing_mode: 'token' } }] },
      { id: 2, platform: 'anthropic', models: [{ name: 'same-model', platform: 'anthropic', pricing: { billing_mode: 'per_request' } }] },
      { id: 3, platform: 'anthropic', models: [{ name: 'same-model', platform: 'anthropic', pricing: { billing_mode: 'token' } }] }
    ] } as unknown as ModelPlazaResponse)
    let state!: ReturnType<typeof useModelSquare>
    const wrapper = mount({ setup() { state = useModelSquare(); return () => null } })
    await flushPromises()
    expect(state.entries.value).toHaveLength(2)
    expect(state.entries.value.find(entry => entry.billingMode === 'token')?.offers.map(offer => offer.group.id)).toEqual([1, 3])
    expect(state.entries.value.find(entry => entry.billingMode === 'per_request')?.offers.map(offer => offer.group.id)).toEqual([2])
    state.billing.value = 'per_request'
    expect(state.entries.value.map(entry => entry.billingMode)).toEqual(['per_request'])
    expect(state.filteredGroups.value.map(group => group.id)).toEqual([2])
    state.billing.value = 'usage'
    expect(state.entries.value.map(entry => entry.billingMode)).toEqual(['token'])
    expect(state.filteredGroups.value.map(group => group.id)).toEqual([1, 3])
    wrapper.unmount()
  })
})
