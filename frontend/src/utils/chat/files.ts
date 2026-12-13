import type { Attachment } from './thread'
import { newId } from './thread'

const allowedText = /\.(?:txt|md|markdown|csv|json|jsonl|html?|xml|ya?ml|toml|log|js|ts|tsx|jsx|go|rs|java|cpp|h|c|css|vue|py|sh|rb|php|sql|swift|kt|cs|dart|r)$/i
const images = ['image/png', 'image/jpeg', 'image/webp']
export const acceptFiles = '.png,.jpg,.jpeg,.webp,.pdf,.txt,.md,.csv,.json,.js,.jsx,.ts,.tsx,.vue,.css,.py,.go,.rs,.java,.cpp,.c,.h,.sql,.html,.log,.yaml,.xml,.sh,.php,.swift,.kt,.cs,.rb,.dart,.toml,.jsonl,.yml,.markdown'
export async function loadAttachment(file: File): Promise<Attachment> {
  if (file.size > 10 * 1024 ** 2 || !file.size) throw new Error('FILE_SIZE')
  const item: Attachment = { id: newId(), name: file.name, kind: 'text', value: '' }
  if (images.includes(file.type)) {
    const bitmap = await createImageBitmap(file)
    try {
      if (bitmap.width * bitmap.height > 16_000_000) throw new Error('FILE_SIZE')
      const ratio = Math.min(1, 2048 / Math.max(bitmap.width, bitmap.height))
      const canvas = document.createElement('canvas')
      canvas.width = Math.max(1, Math.round(bitmap.width * ratio))
      canvas.height = Math.max(1, Math.round(bitmap.height * ratio))
      const ctx = canvas.getContext('2d')
      if (!ctx) throw new Error('FILE')
      ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
      item.kind = 'image'
      item.value = canvas.toDataURL('image/webp', .92)
    } finally { bitmap.close() }
    return item
  }
  if (!allowedText.test(file.name) && !/\.pdf$/i.test(file.name)) throw new Error('FILE')
  if (/\.pdf$/i.test(file.name)) {
    const [pdf, workerURL] = await Promise.all([import('pdfjs-dist'), import('pdfjs-dist/build/pdf.worker.min.mjs?url')])
    pdf.GlobalWorkerOptions.workerSrc = workerURL.default
    const task = pdf.getDocument({ data: new Uint8Array(await file.arrayBuffer()), useWorkerFetch:false, disableFontFace:true, useSystemFonts:false })
    task.onPassword = () => { void task.destroy() }
    try {
      const doc = await task.promise
      if (doc.numPages > 100) throw new Error('FILE_SIZE')
      for (let i = 1; i <= doc.numPages; i++) {
        const page = await doc.getPage(i)
        const content = await page.getTextContent()
        item.value += content.items.map(v => 'str' in v ? v.str + (v.hasEOL ? '\n' : ' ') : '').join('') + '\n'
        page.cleanup()
        if (item.value.length > 300_000) throw new Error('FILE_SIZE')
      }
      if (!item.value.trim()) throw new Error('EMPTY_FILE')
      return item
    } finally { await task.destroy() }
  }
  const worker = new Worker(new URL('./extract.worker.ts', import.meta.url), { type: 'module' })
  try {
    item.value = await new Promise<string>((resolve, reject) => {
      worker.onmessage = e => e.data.error ? reject(new Error(e.data.error)) : resolve(e.data.text)
      worker.onerror = () => reject(new Error('FILE'))
      worker.postMessage(file)
    })
    return item
  } finally { worker.terminate() }
}
