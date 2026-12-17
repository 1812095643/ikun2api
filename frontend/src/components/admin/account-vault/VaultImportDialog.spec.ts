import { mount,flushPromises } from '@vue/test-utils'
import { beforeEach,describe,it,expect,vi } from 'vitest'
import AntSelect from 'ant-design-vue/es/select'
import VaultImportDialog from './VaultImportDialog.vue'
const mocks=vi.hoisted(()=>({preview:vi.fn(),import:vi.fn(),success:vi.fn()}))
vi.mock('@/api/accountVault',async actual=>({...await actual<typeof import('@/api/accountVault')>(),accountVaultAPI:{preview:mocks.preview,import:mocks.import}}))
vi.mock('@/stores/app',()=>({useAppStore:()=>({showSuccess:mocks.success})}))
function mountDialog(){return mount(VaultImportDialog,{props:{show:true,protect:async<T>(fn:()=>Promise<T>)=>fn()},global:{stubs:{AccountDrawer:{template:'<div><slot/><slot name="footer"/></div>'}}}})}
beforeEach(()=>{vi.clearAllMocks();mocks.preview.mockResolvedValue({rows:[{line:1,entry:{email:'test@example.test',password:' TEST_ONLY '}}]});mocks.import.mockResolvedValue({inserted:1,updated:0,skipped:0})})
describe('资料库识别与加密导入',()=>{
 it('parses and saves with a single submit',async()=>{
  const w=mountDialog();await w.get('textarea').setValue('test@example.test---- TEST_ONLY ')
  await w.get('form').trigger('submit');await flushPromises()
  expect(mocks.preview).toHaveBeenCalledTimes(1);expect(mocks.import).toHaveBeenCalledTimes(1)
  expect(mocks.import.mock.calls[0][1][0].password).toBe(' TEST_ONLY ')
  expect(w.emitted('saved')).toHaveLength(1);expect(w.text()).not.toContain('下一步');w.unmount()
 })
 it('shows parsing errors without writing any rows',async()=>{
  mocks.preview.mockResolvedValue({rows:[{line:3,entry:{},error:'字段不明确'}]})
  const w=mountDialog();await w.get('textarea').setValue('bad input');await w.get('form').trigger('submit');await flushPromises()
  expect(mocks.import).not.toHaveBeenCalled();expect(w.text()).toContain('第 3 行：字段不明确');w.unmount()
 })
 it('retries the exact prepared batch after an interrupted response',async()=>{
  mocks.import.mockRejectedValueOnce(new Error('network disconnected'))
  const w=mountDialog();await w.get('textarea').setValue('test@example.test----pw');await w.get('form').trigger('submit');await flushPromises()
  const first=mocks.import.mock.calls[0]
  await w.get('form').trigger('submit');await flushPromises()
  expect(mocks.preview).toHaveBeenCalledTimes(1);expect(mocks.import.mock.calls[1]).toEqual(first);w.unmount()
 })
 it('粘贴后先识别，确认前不写入，预览不复述密码或密钥',async()=>{
  vi.useFakeTimers()
  const w = mountDialog()
  try {
    mocks.preview.mockResolvedValue({rows:[{line:1, entry:{email:'a@example.test',platform:'openai',password:'TEST_ONLY',mfa_secret:'MFA_SYNTHETIC'}}]})
    await w.get('textarea').setValue('a@example.test----TEST_ONLY----MFA_SYNTHETIC')
    await vi.advanceTimersByTimeAsync(450)
    expect(mocks.preview).toHaveBeenCalledTimes(1)
    expect(mocks.import).not.toHaveBeenCalled()
    expect(w.get('.preview').text()).toContain('2FA 密钥')
    expect(w.get('.preview').text()).not.toContain('TEST_ONLY')
    expect(w.get('.preview').text()).not.toContain('MFA_SYNTHETIC')
    await w.get('form').trigger('submit'); await flushPromises()
    expect(mocks.preview).toHaveBeenCalledTimes(1)
    expect(mocks.import).toHaveBeenCalledTimes(1)
  } finally {w.unmount();vi.useRealTimers()}
 })
 it('修正单条平台后重新查重，默认跳过已有资料', async () => {
   const w = mountDialog()
   mocks.preview.mockResolvedValueOnce({rows:[{line:1,unmapped:true,error:'请选择资料所属平台',entry:{email:'a@example.test'}}]})
   await w.get('textarea').setValue('a@example.test----pw')
   await w.get('form').trigger('submit');await flushPromises()
   expect(mocks.import).not.toHaveBeenCalled()
   mocks.preview.mockResolvedValueOnce({rows:[{line:1,entry:{platform:'gemini',email:'a@example.test',existing_id:'A',expected_version:2}}]})
   w.findAllComponents({name:'VaultPlatformSelect'})[1].vm.$emit('update:value','gemini')
   await w.get('form').trigger('submit');await flushPromises()
   expect(mocks.preview).toHaveBeenLastCalledWith('a@example.test----pw','',{1:'gemini'}, {})
   expect(mocks.import.mock.calls[0][1][0]).toMatchObject({platform:'gemini',existing_id:'A',expected_version:2,action:'skip'})
   w.unmount()
 })
 it('混合格式中只需指定有歧义的那一列，不把未知值复述到预览', async () => {
   const w = mountDialog()
   mocks.preview.mockResolvedValueOnce({rows:[{line:1,unknown_column:3,error:'请选择第 3 列的类型',entry:{platform:'openai',email:'a@example.test'}}]})
   await w.get('textarea').setValue('a@example.test----pw----TEST_ONLY_UNSPECIFIED')
   await w.get('form').trigger('submit'); await flushPromises()
   expect(w.get('.preview').text()).not.toContain('TEST_ONLY_UNSPECIFIED')
   const select = w.get('.fields').getComponent(AntSelect)
   select.vm.$emit('update:value','extra')
   await w.get('form').trigger('submit');await flushPromises()
   expect(mocks.preview.mock.calls.at(-1)?.[3]).toEqual({1:'extra'})
   w.unmount()
 })
})
