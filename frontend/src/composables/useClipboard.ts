import { ref } from 'vue'
import { useAppStore } from '@/stores/app'
import { i18n } from '@/i18n'

const { t } = i18n.global

/**
 * 检测是否支持 Clipboard API（需要安全上下文：HTTPS/localhost）
 */
function isClipboardSupported(): boolean {
  return !!(navigator.clipboard && window.isSecureContext)
}

/**
 * 降级方案：使用 textarea + execCommand
 * 使用 textarea 而非 input，以正确处理多行文本
 */
function fallbackCopy(text: string): boolean {
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.setAttribute('readonly', 'true')
  textarea.style.cssText = 'position:fixed;left:0;top:0;width:1px;height:1px;opacity:0;pointer-events:none'
  document.body.appendChild(textarea)
  textarea.focus({ preventScroll: true })
  textarea.select()
  textarea.setSelectionRange(0, textarea.value.length)
  try {
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    document.body.removeChild(textarea)
  }
}

async function writeDeferredText(text: Promise<string>): Promise<boolean> {
  if (!isClipboardSupported() || !navigator.clipboard.write || typeof ClipboardItem === 'undefined') return false
  // 在点击回调内发起写入，让浏览器在请求返回后再填充内容。
  const content = text.then(value => {
    if (!value) throw new Error('Empty clipboard text')
    return new Blob([value], { type: 'text/plain' })
  })
  void content.catch(() => {})
  try {
    await navigator.clipboard.write([new ClipboardItem({ 'text/plain': content })])
    return true
  } catch {
    return false
  }
}

export function useClipboard() {
  const appStore = useAppStore()
  const copied = ref(false)

  const copyToClipboard = async (
    text: string | Promise<string>,
    successMessage?: string
  ): Promise<boolean> => {
    let success = typeof text !== 'string' && await writeDeferredText(text)
    if (!success) {
      const value = typeof text === 'string' ? text : await text
      if (!value) return false
      if (isClipboardSupported() && (typeof text === 'string' || navigator.userActivation?.isActive !== false)) {
        try {
          await navigator.clipboard.writeText(value)
          success = true
        } catch {
          success = fallbackCopy(value)
        }
      } else {
        success = fallbackCopy(value)
      }
    }

    if (success) {
      copied.value = true
      appStore.showSuccess(successMessage || t('common.copiedToClipboard'))
      setTimeout(() => {
        copied.value = false
      }, 2000)
    } else {
      appStore.showError(t('common.copyFailed'))
    }

    return success
  }

  return { copied, copyToClipboard }
}
