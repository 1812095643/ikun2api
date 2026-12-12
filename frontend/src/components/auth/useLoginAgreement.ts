import { computed, ref, shallowRef } from 'vue'
import type { PublicSettings } from '@/types'

const CONSENT_KEY = 'sub2api_login_agreement_consent'

export function useLoginAgreement() {
  const settings = shallowRef<PublicSettings>()
  const accepted = ref(false)
  const visible = ref(false)
  const checkboxHint = ref(0)
  const documents = computed(() => settings.value?.login_agreement_documents?.filter(doc => doc.title?.trim()) ?? [])
  const enabled = computed(() => settings.value?.login_agreement_enabled && documents.value.length > 0)
  const mode = computed(() => settings.value?.login_agreement_mode === 'checkbox' ? 'checkbox' : 'modal')
  const revision = computed(() => settings.value?.login_agreement_revision ||
    `${settings.value?.login_agreement_updated_at || ''}:${documents.value.map(doc => `${doc.id}:${doc.title}`).join('|')}`)

  const agreement = computed(() => enabled.value ? {
    documents: documents.value, mode: mode.value, updatedAt: settings.value?.login_agreement_updated_at,
    accepted: accepted.value, visible: visible.value, checkboxHint: checkboxHint.value
  } : null)

  function applyLoginAgreementSettings(value: PublicSettings) {
    settings.value = value
    accepted.value = false
    if (!enabled.value) return
    try {
      const saved = JSON.parse(localStorage.getItem(CONSENT_KEY) || 'null')
      accepted.value = saved?.revision === revision.value
    } catch {
      // 本地记录不可读时，仍需用户明确确认当前版本。
    }
    visible.value = mode.value === 'modal' && !accepted.value
  }

  function setAgreementAccepted(value: boolean) {
    accepted.value = value
    checkboxHint.value = 0
    visible.value = false
    try {
      if (value) {
        localStorage.setItem(CONSENT_KEY, JSON.stringify({ revision: revision.value, accepted_at: new Date().toISOString() }))
      } else {
        localStorage.removeItem(CONSENT_KEY)
      }
    } catch {
      // 无法写入时仅保留本次面板的确认。
    }
  }

  function requireAgreement() {
    if (!enabled.value || accepted.value) return true
    if (mode.value === 'checkbox') checkboxHint.value++
    else visible.value = true
    return false
  }

  // 在第三方按钮写入授权上下文之前提示，键盘激活与鼠标点击保持一致。
  function guardAlternatives(event: MouseEvent) {
    if (event.target instanceof Element && event.target.closest('button') && !requireAgreement()) {
      event.preventDefault()
      event.stopPropagation()
    }
  }

  return { agreement, applyLoginAgreementSettings, setAgreementAccepted, requireAgreement, guardAlternatives }
}
