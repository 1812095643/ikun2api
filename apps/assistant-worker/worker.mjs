import net from 'node:net'
import { once } from 'node:events'
import { lstat, unlink, chmod } from 'node:fs/promises'
import { stream } from '@earendil-works/pi-ai/api/openai-completions'
import { normalizeContext } from '@earendil-works/pi-ai/utils/transcript'

const endpoint = process.platform === 'win32'
  ? '\\\\.\\pipe\\ikun-assistant-' + process.pid
  : process.env.AI_ASSISTANT_SOCKET || '/run/assistant/worker.sock'

async function* frames(socket) {
  let pending = Buffer.alloc(0)
  let total = 0
  for await (const block of socket.iterator({ destroyOnReturn: false })) {
    total += block.length
    if (total > 2 * 1024 * 1024) throw Error()
    pending = Buffer.concat([pending, block])
    for (;;) {
      const end = pending.indexOf(10)
      if (end < 0) break
      if (end > 160 * 1024) throw Error()
      const line = pending.subarray(0, end)
      pending = pending.subarray(end + 1)
      yield JSON.parse(line.toString('utf8'))
    }
    if (pending.length > 160 * 1024) throw Error()
  }
}

function transcript(line, model) {
  const timestamp = Date.now()
  if (line.role === 'user') return { role: 'user', content: line.text, timestamp }
  if (line.role === 'tool') {
    return { role:'toolResult', toolCallId:line.call.id, toolName:line.call.name,
      content:[{type:'text', text:line.text}], isError:false, timestamp }
  }
  if (line.role !== 'assistant') throw Error()
  return { role:'assistant', provider:model.provider, api:model.api, model:model.id,
    content: line.call ? [{type:'toolCall', ...line.call}] : [{type:'text', text:line.text}],
    stopReason: line.call ? 'toolUse' : 'stop', timestamp }
}

async function run(socket, signal) {
  const input = frames(socket)
  const { value: task } = await input.next()
  const send = async frame => {
    if (signal.aborted || !socket.writable) throw Error()
    if (!socket.write(JSON.stringify(frame) + '\n')) await once(socket, 'drain', { signal })
  }
  const model = {
    id:task.model, name:task.model, api:'openai-completions', provider:'ikun',
    baseUrl:'https://coordinator.invalid/v1', reasoning:false, input:['text'],
    contextWindow:task.context_tokens, maxTokens:task.output_tokens,
    cost:{input:0, output:0, cacheRead:0, cacheWrite:0},
    compat:{supportsStore:false, supportsStrictMode:false, supportsFinishReason:true,
      supportsUsageInStreaming:true, maxTokensField:'max_completion_tokens'}
  }
  let started = false
  let completion
  const fetch = async (_, options) => {
    if (started || signal.aborted) throw Error()
    started = true
    await send({ kind:'request', round_token:task.round_token, body:JSON.parse(options.body) })
    return new Response(new ReadableStream({
      start(controller) {
        let closed = false
        let tail = ''
        signal.addEventListener('abort', () => { if (!closed) controller.error(Error()) }, {once:true})
        completion = (async () => {
          for await (const frame of input) {
            if (frame.end === true) {
              if (!/(?:^|\n)data:\s*\[DONE\]\s*$/.test(tail)) throw Error()
              if (!closed) controller.close()
              return true
            }
            if (typeof frame.data !== 'string') throw Error()
            const chunk = Buffer.from(frame.data, 'base64')
            tail = (tail + chunk.toString('latin1')).slice(-256)
            if (!closed) controller.enqueue(chunk)
          }
          throw Error()
        })().catch(() => { if (!closed) controller.error(Error()); return false })
        this.close = () => { closed = true }
      },
      cancel() { this.close() }
    }), { headers: { 'content-type':'text/event-stream' } })
  }
  const events = stream(model, normalizeContext({
    systemPrompt: task.prompt, messages: task.messages.map(line => transcript(line, model)), tools: task.tools
  }), { fetch, signal, apiKey:'ipc', cacheRetention:'none', maxRetries:0, maxTokens:task.output_tokens })
  let size = 0
  let pending = ''
  let flushed = 0
  for await (const event of events) {
    if (event.type === 'error') throw Error()
    if (event.type === 'text_delta') {
      size += Buffer.byteLength(event.delta)
      if (size > 12288) throw Error()
      pending += event.delta
      if (Date.now() - flushed >= 100 || pending.length >= 1024) {
        await send({kind:'delta', text:pending})
        pending = ''
        flushed = Date.now()
      }
    }
    if (event.type !== 'done') continue
    if (!started || !['stop','toolUse'].includes(event.reason)) throw Error()
    if (!await completion) throw Error()
    const calls = event.message.content.filter(part => part.type === 'toolCall')
    if (calls.length > 1 || (event.reason === 'toolUse' && !calls.length)) throw Error()
    if (calls.length) {
      const { name, arguments: args } = calls[0]
      await send({ kind:'call', call:{ name, arguments:args } })
    } else {
      if (pending) await send({kind:'delta', text:pending})
      await send({kind:'done'})
    }
    return
  }
  throw Error()
}

if (process.platform !== 'win32') {
  const old = await lstat(endpoint).catch(e => { if (e.code !== 'ENOENT') throw e })
  if (old?.isSocket()) await unlink(endpoint)
}
let busy = false
const server = net.createServer({allowHalfOpen:true}, socket => {
  if (busy) return socket.destroy()
  busy = true
  const abort = new AbortController()
  const cancel = () => { abort.abort(); socket.destroy() }
  socket.on('error', cancel).on('close', cancel).on('end', cancel)
  socket.setTimeout(95000, cancel)
  const timer = setTimeout(cancel, 95000)
  run(socket, abort.signal).then(() => socket.end(), () => socket.destroy()).finally(() => {
    clearTimeout(timer)
    busy = false
  })
})
server.maxConnections = 2
server.listen(endpoint, async () => {
  if (process.platform !== 'win32') await chmod(endpoint, 0o660)
  process.stdout.write('ready\n')
})
