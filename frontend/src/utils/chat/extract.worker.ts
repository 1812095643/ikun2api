export {}
const maxChars = 300_000
self.onmessage = async ({ data: file }: MessageEvent<File>) => {
  try {
    const text = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer())
    if (text.includes('\0')) throw new Error('FILE')
    if (text.length > maxChars) throw new Error('FILE_SIZE')
    self.postMessage(text.trim() ? { text } : { error: 'EMPTY_FILE' })
  } catch (e) { self.postMessage({ error: e instanceof Error && e.message === 'FILE_SIZE' ? 'FILE_SIZE' : 'FILE' }) }
}
