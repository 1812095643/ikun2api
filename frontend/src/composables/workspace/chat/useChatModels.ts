import { shallowRef, watch } from 'vue'
import { chatCatalog } from '@/api/chat'
import { useAppStore } from '@/stores/app'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

// 模型广场与密钥抽屉共用同一份入口规则，任一开关关闭时取消加载并清空试聊入口。
export function useChatModels(open: () => boolean = () => true) {
  const app = useAppStore()
  const { menuVisible } = useMenuVisibility()
  const models = shallowRef(new Set<string>())
  watch(() => open() && isFeatureFlagEnabled(FeatureFlags.webChat) && menuVisible('/chat'), (visible, _, cleanup) => {
    models.value = new Set()
    if (!visible) return
    const request = new AbortController()
    cleanup(() => request.abort())
    void chatCatalog(request.signal).then(({ offers }) => {
      if (!request.signal.aborted) models.value = new Set(offers.map(o => `${o.group.id}:${o.model.name}`))
    }).catch(error => {
      if (!request.signal.aborted && error?.code === 'CHAT_DISABLED' && app.cachedPublicSettings) {
        app.cachedPublicSettings.web_chat_enabled = false
      }
    })
  }, { immediate: true })
  return models
}
