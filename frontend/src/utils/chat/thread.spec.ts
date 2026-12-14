import { describe, expect, it } from 'vitest'
import { readChatStream, type ChatOffer } from '@/api/chat'
import { activate, contextFor, defaults, fork, newThread, pathTo, removeBranch, type Message, type Selection } from './thread'

const selection: Selection = { id:'id', version:'v', name:'model', group:'group', platform:'p', funding:'balance' }
const offer = { model: { metadata: { context_window: 10000 } } } as ChatOffer
const turn = (id:string, parent:string, role:Message['role']): Message => ({ id, parent, role, text:id, files:[], status:'complete', selection, conversationId:'c', createdAt:1 })

describe('本机分支和上下文', () => {
  it('切回答时保留各自的追问，删除一支不影响另一支和副本', () => {
    const thread = newThread('Q',selection,defaults())
    thread.messages = [turn('Q','','user'), turn('A','Q','assistant'), turn('Q2','A','user'), turn('A2','Q2','assistant'), turn('B','Q','assistant')]
    activate(thread,'A2');activate(thread,'B');activate(thread,'A')
    expect(pathTo(thread.messages,thread.info.leaf).map(m=>m.id)).toEqual(['Q','A','Q2','A2'])
    const copy = fork(thread,'A2')
    removeBranch(thread,thread.messages[1])
    expect(thread.info.leaf).toBe('B')
    expect(copy.messages.map(m=>m.text)).toEqual(['Q','A','Q2','A2'])
    expect(copy.messages.every(m=>m.conversationId===copy.info.id)).toBe(true)
  })
  it('保留完整轮次，只有明确续写才附带被中断的答案，历史图片不重发', () => {
    const old = [turn('Q','','user'), turn('A','Q','assistant'), turn('Q2','A','user'), turn('A2','Q2','assistant')]
    old[1].thinking = '仅本地展示'
    old[0].files=[{id:'a',name:'pic',kind:'image',value:'picture'}]
    old[3].status='interrupted'
    const q=turn('Q3','A2','user')
    const context = contextFor(old,q,defaults(),offer,20000)
    expect(context.messages.map(m=>m.text)).toEqual(['Q','A','Q3'])
    expect(JSON.stringify(context.messages)).not.toContain('仅本地展示')
    expect(context.messages[0].images).toBeUndefined()
    q.continued=true
    expect(contextFor(old,q,{rounds:1,system:'s'},offer,20000).messages.map(m=>m.text)).toEqual(['s','Q2','A2','Q3'])
    expect(()=>contextFor(old,q,{rounds:0,system:'',max_output:10000},offer,20000)).toThrow('TOO_LARGE')
  })
})
describe('网页流解析', () => {
  function stream(terminal:string) {
    const raw=`event: meta\r\ndata: {}\r\n\r\nevent: delta\ndata: {"text":"消息"}\n\n${terminal}`
    return new ReadableStream<Uint8Array>({start(c){for(const b of new TextEncoder().encode(raw)) c.enqueue(Uint8Array.of(b));c.close()}})
  }
  it('拆包处理中文并识别长度终态', async () => {
    let text=''
    expect(await readChatStream(stream('event: done\ndata: {"reason":"length"}\n\n'),chunk=>{text+=chunk})).toBe(true)
    expect(text).toBe('消息')
  })
  it('混合思考事件与跨帧标签，保留正文里的标签示例', async () => {
    const frames = [' <thi','nk>摘要','一</th','ink>\n<thinking>摘要二</thinking>正文',' `<think>示例</think>`']
    const data = 'event: meta\ndata: {}\n\nevent: thinking\ndata: {"text":"概览"}\n\n' +
      frames.map(text=>`event: delta\ndata: ${JSON.stringify({text})}\n\n`).join('') + 'event: done\ndata: {}\n\n'
    const source = new ReadableStream<Uint8Array>({start(c){for(const b of new TextEncoder().encode(data)) c.enqueue(Uint8Array.of(b));c.close()}})
    let answer = '', thinking = ''
    await readChatStream(source, text => { answer += text }, text => { thinking += text })
    expect(answer).toBe('正文 `<think>示例</think>`')
    expect(thinking).toBe('概览摘要一摘要二')
  })
  it('未结束的思考不会混入最终回答', async () => {
    const data = 'event: meta\ndata: {}\n\nevent: delta\ndata: {"text":"<think>未完成</th"}\n\n'
    const source = new ReadableStream<Uint8Array>({start(c){c.enqueue(new TextEncoder().encode(data));c.close()}})
    let answer = '', thinking = ''
    await expect(readChatStream(source, text => { answer += text }, text => { thinking += text })).rejects.toThrow('INTERRUPTED')
    expect(answer).toBe('')
    expect(thinking).toBe('未完成')
  })
  it('没有终态的连接不得显示完成', async () => {
    await expect(readChatStream(stream(''),()=>{})).rejects.toThrow('INTERRUPTED')
  })
})
